package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nor236/gomvn/internal/archivename"
	buildvars "github.com/nor236/gomvn/internal/vars"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Version  int      `yaml:"version"`
	Project  Project  `yaml:"project"`
	Build    Build    `yaml:"build"`
	Test     Test     `yaml:"test"`
	Package  Package  `yaml:"package"`
	Release  Release  `yaml:"release"`
	Metadata Metadata `yaml:"metadata"`
	Hooks    Hooks    `yaml:"hooks"`
	Cache    Cache    `yaml:"cache"`
	Profiles Profiles `yaml:"profiles"`
}
type Cache struct {
	Enabled bool `yaml:"enabled"`
}
type Profile struct {
	Build     *Build            `yaml:"build"`
	Test      *Test             `yaml:"test"`
	Variables map[string]string `yaml:"variables"`
	Package   *ProfilePackage   `yaml:"package"`
}

// ProfilePackage holds package settings that a profile may override.
type ProfilePackage struct {
	NameTemplate *string `yaml:"name_template"`
}

// Profiles holds variables shared by all profiles and the named profiles themselves.
// The reserved "variables" key under profiles configures variables for every run.
type Profiles struct {
	Variables map[string]string
	Items     map[string]Profile
}

func (p *Profiles) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return errors.New("profiles must be a mapping")
	}
	p.Variables = nil
	p.Items = map[string]Profile{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode, valueNode := node.Content[i], node.Content[i+1]
		var name string
		if err := keyNode.Decode(&name); err != nil {
			return err
		}
		if name == "variables" {
			var vars map[string]string
			if err := valueNode.Decode(&vars); err != nil {
				return fmt.Errorf("profiles.variables: %w", err)
			}
			p.Variables = vars
			continue
		}
		var profile Profile
		if err := valueNode.Decode(&profile); err != nil {
			return fmt.Errorf("profiles.%s: %w", name, err)
		}
		p.Items[name] = profile
	}
	return nil
}

func mergeVariables(dst, src map[string]string) map[string]string {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[string]string, len(src))
	}
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func (c *Config) ApplyProfile(name string) error {
	var p Profile
	if name != "" {
		var ok bool
		p, ok = c.Profiles.Items[name]
		if !ok {
			return fmt.Errorf("unknown profile %q", name)
		}
	}
	// Precedence: package.variables < profiles.variables < profiles.<name>.variables.
	c.Package.Variables = mergeVariables(c.Package.Variables, c.Profiles.Variables)
	if name == "" {
		return nil
	}
	c.Package.Variables = mergeVariables(c.Package.Variables, p.Variables)
	if p.Build != nil {
		c.Build = *p.Build
	}
	if p.Test != nil {
		c.Test = *p.Test
	}
	if p.Package != nil && p.Package.NameTemplate != nil {
		c.Package.NameTemplate = *p.Package.NameTemplate
	}
	c.ApplyDefaults()
	return c.Validate()
}

type Project struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`
	Main string `yaml:"main"`
}
type Build struct {
	Output   string   `yaml:"output"`
	GOOS     []string `yaml:"goos"`
	GOARCH   []string `yaml:"goarch"`
	CGO      int      `yaml:"cgo"`
	Tags     []string `yaml:"tags"`
	Ldflags  []string `yaml:"ldflags"`
	Trimpath *bool    `yaml:"trimpath"`
	Parallel int      `yaml:"parallel"`
}
type Test struct {
	Enabled  bool `yaml:"enabled"`
	Race     bool `yaml:"race"`
	Coverage bool `yaml:"coverage"`
}
type Package struct {
	Output          string            `yaml:"output"`
	Formats         Formats           `yaml:"formats"`
	NameTemplate    string            `yaml:"name_template"`
	MissingResource string            `yaml:"missingResource"` // error (default) or warn
	Include         []string          `yaml:"include"`         // legacy root-relative include patterns
	Exclude         []string          `yaml:"exclude"`
	Resources       []Resource        `yaml:"resources"`
	Filtering       Filtering         `yaml:"filtering"`
	Variables       map[string]string `yaml:"variables"`
}

// Formats configures archive formats either as a list for all OSes
// or as a mapping from GOOS to format lists with an optional "default" entry.
type Formats struct {
	Default []string
	ByOS    map[string][]string
}

func (f *Formats) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return nil
	}
	switch node.Kind {
	case yaml.SequenceNode:
		var list []string
		if err := node.Decode(&list); err != nil {
			return fmt.Errorf("package.formats: %w", err)
		}
		f.Default = list
		f.ByOS = nil
		return nil
	case yaml.MappingNode:
		byOS := map[string][]string{}
		defaultList := f.Default
		seen := map[string]string{}
		for i := 0; i+1 < len(node.Content); i += 2 {
			keyNode, valueNode := node.Content[i], node.Content[i+1]
			var name string
			if err := keyNode.Decode(&name); err != nil {
				return err
			}
			key := strings.ToLower(strings.TrimSpace(name))
			if key == "" {
				return errors.New("package.formats OS name cannot be empty")
			}
			if prev, ok := seen[key]; ok {
				return fmt.Errorf("package.formats has duplicate OS keys %q and %q", prev, name)
			}
			seen[key] = name
			var list []string
			if err := valueNode.Decode(&list); err != nil {
				return fmt.Errorf("package.formats.%s: %w", name, err)
			}
			if key == "default" {
				defaultList = list
				continue
			}
			byOS[name] = list
		}
		f.Default = defaultList
		f.ByOS = byOS
		return nil
	default:
		return errors.New("package.formats must be a list or a mapping")
	}
}

// ForOS returns the archive formats configured for the target OS.
// A matching entry in ByOS overrides Default; other OSes use Default.
func (f Formats) ForOS(goos string) []string {
	for osName, formats := range f.ByOS {
		if strings.EqualFold(strings.TrimSpace(osName), strings.TrimSpace(goos)) && len(formats) > 0 {
			return formats
		}
	}
	return f.Default
}

// FormatsForOS returns the archive formats configured for the target OS.
func (p Package) FormatsForOS(goos string) []string {
	return p.Formats.ForOS(goos)
}

// Resource maps a source file/directory into the package staging tree.
// For a file, target is the destination filename; for a directory, target is
// the destination directory and relative paths are preserved.
type Resource struct {
	Source    string   `yaml:"source"`
	Target    string   `yaml:"target"`
	Includes  []string `yaml:"includes"`
	Excludes  []string `yaml:"excludes"`
	Filtering bool     `yaml:"filtering"`
}

type Filtering struct {
	Enabled       bool   `yaml:"enabled"`
	FailOnMissing bool   `yaml:"failOnMissing"`
	BeginToken    string `yaml:"beginToken"`
	EndToken      string `yaml:"endToken"`
}
type Release struct {
	Enabled  bool   `yaml:"enabled"`
	Version  string `yaml:"version"`
	Checksum string `yaml:"checksum"`
	Manifest bool   `yaml:"manifest"`
}
type Metadata struct {
	Version   string `yaml:"version"`
	Commit    string `yaml:"commit"`
	Branch    string `yaml:"branch"`
	BuildTime string `yaml:"buildTime"`
	Package   string `yaml:"package"`
}

type Hooks struct {
	PreBuild    []Hook `yaml:"preBuild"`
	PostBuild   []Hook `yaml:"postBuild"`
	PrePackage  []Hook `yaml:"prePackage"`
	PostPackage []Hook `yaml:"postPackage"`
	PreRelease  []Hook `yaml:"preRelease"`
	PostRelease []Hook `yaml:"postRelease"`
}
type Hook struct {
	Name    string            `yaml:"name"`
	Command string            `yaml:"command"`
	Args    []string          `yaml:"args"`
	Dir     string            `yaml:"dir"`
	Env     map[string]string `yaml:"env"`
	Timeout string            `yaml:"timeout"`
}

func Defaults() Config {
	trim := true
	return Config{Version: 1, Project: Project{Type: "binary", Main: "."}, Build: Build{Output: "dist/bin", CGO: 0, Trimpath: &trim, Parallel: 2}, Test: Test{Enabled: true}, Package: Package{Output: "dist", Formats: Formats{Default: []string{"tar.gz"}}, MissingResource: "error"}, Release: Release{Enabled: true, Version: "auto", Checksum: "sha256", Manifest: true}, Metadata: Metadata{Version: "Version", Commit: "Commit", Branch: "Branch", BuildTime: "BuildTime", Package: "main"}}
}
func Load(path string) (Config, error) {
	c := Defaults()
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err = yaml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("parse %s: %w", path, err)
	}
	if c.Version == 0 {
		c.Version = 1
	}
	return c, c.Validate()
}

// SupportedPackageFormat reports whether format is a supported package format.
func SupportedPackageFormat(format string) bool {
	return format == "zip" || format == "tar.gz" || format == "run"
}

// RunFormatSupportedOS reports whether the self-extracting "run" package is
// supported for the given GOOS. It requires a POSIX shell and tar.
func RunFormatSupportedOS(osName string) bool {
	switch strings.ToLower(strings.TrimSpace(osName)) {
	case "linux", "darwin", "freebsd", "openbsd", "netbsd", "dragonfly", "solaris", "aix":
		return true
	}
	return false
}

func (c Config) Validate() error {
	if c.Project.Type != "" && c.Project.Type != "binary" && c.Project.Type != "library" {
		return fmt.Errorf("project.type must be binary or library")
	}
	if c.Build.CGO != 0 && c.Build.CGO != 1 {
		return errors.New("build.cgo must be 0 or 1")
	}
	for i, r := range c.Package.Resources {
		if strings.TrimSpace(r.Source) == "" || strings.TrimSpace(r.Target) == "" {
			return fmt.Errorf("package.resources[%d] requires source and target", i)
		}
		for field, value := range map[string]string{"source": r.Source, "target": r.Target} {
			clean := filepath.Clean(value)
			if filepath.IsAbs(value) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
				return fmt.Errorf("package.resources[%d].%s must stay inside project/package", i, field)
			}
		}
	}
	if c.Package.Filtering.BeginToken != "" && c.Package.Filtering.EndToken != "" && c.Package.Filtering.BeginToken == c.Package.Filtering.EndToken {
		return errors.New("package.filtering beginToken and endToken must differ")
	}
	if c.Package.MissingResource != "" && c.Package.MissingResource != "warn" && c.Package.MissingResource != "error" {
		return errors.New("package.missingResource must be warn or error")
	}
	if err := archivename.ValidateTemplate(c.Package.NameTemplate); err != nil {
		return fmt.Errorf("package.name_template: %w", err)
	}
	for _, f := range c.Package.Formats.Default {
		if !SupportedPackageFormat(f) {
			return fmt.Errorf("unsupported package format %q", f)
		}
	}
	seenOS := map[string]string{}
	for osName, formats := range c.Package.Formats.ByOS {
		key := strings.ToLower(strings.TrimSpace(osName))
		if key == "" {
			return errors.New("package.formats OS name cannot be empty")
		}
		if prev, ok := seenOS[key]; ok {
			return fmt.Errorf("package.formats has duplicate OS keys %q and %q", prev, osName)
		}
		seenOS[key] = osName
		if len(formats) == 0 {
			return fmt.Errorf("package.formats.%s cannot be empty", osName)
		}
		for _, f := range formats {
			if !SupportedPackageFormat(f) {
				return fmt.Errorf("unsupported package format %q", f)
			}
			if f == "run" && !RunFormatSupportedOS(osName) {
				return fmt.Errorf("package.formats.%s: format \"run\" is only supported on Unix-like targets", osName)
			}
		}
	}
	if c.Build.Parallel < 0 {
		return errors.New("build.parallel cannot be negative")
	}
	for field, value := range map[string]string{"build.output": c.Build.Output, "package.output": c.Package.Output} {
		if value == "" {
			continue
		}
		clean := filepath.Clean(value)
		if filepath.IsAbs(value) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%s must be a relative path inside the project", field)
		}
	}
	return nil
}
func (c *Config) ApplyDefaults() {
	d := Defaults()
	if c.Project.Main == "" {
		c.Project.Main = d.Project.Main
	}
	if c.Build.Output == "" {
		c.Build.Output = d.Build.Output
	}
	if c.Build.Parallel == 0 {
		c.Build.Parallel = d.Build.Parallel
	}
	if c.Package.Output == "" {
		c.Package.Output = d.Package.Output
	}
	if len(c.Package.Formats.Default) == 0 {
		c.Package.Formats.Default = d.Package.Formats.Default
	}
	if c.Package.MissingResource == "" {
		c.Package.MissingResource = d.Package.MissingResource
	}
	if c.Package.Filtering.BeginToken == "" {
		c.Package.Filtering.BeginToken = buildvars.DefaultBeginToken
	}
	if c.Package.Filtering.EndToken == "" {
		c.Package.Filtering.EndToken = buildvars.DefaultEndToken
	}
	if c.Metadata.Version == "" {
		c.Metadata.Version = d.Metadata.Version
	}
	if c.Metadata.Commit == "" {
		c.Metadata.Commit = d.Metadata.Commit
	}
	if c.Metadata.Branch == "" {
		c.Metadata.Branch = d.Metadata.Branch
	}
	if c.Metadata.BuildTime == "" {
		c.Metadata.BuildTime = d.Metadata.BuildTime
	}
	if c.Metadata.Package == "" {
		c.Metadata.Package = d.Metadata.Package
	}
	if c.Release.Checksum == "" {
		c.Release.Checksum = d.Release.Checksum
	}
}
func (c Config) ResolveTargets() []Target {
	osList, archList := c.Build.GOOS, c.Build.GOARCH
	if len(osList) == 0 {
		osList = []string{runtimeGOOS()}
	}
	if len(archList) == 0 {
		archList = []string{runtimeGOARCH()}
	}
	var out []Target
	for _, o := range osList {
		for _, a := range archList {
			out = append(out, Target{OS: o, Arch: a})
		}
	}
	return out
}

type Target struct {
	OS   string
	Arch string
}

func (t Target) String() string { return t.OS + "_" + t.Arch }
func (t Target) BinaryName(name string) string {
	if t.OS == "windows" {
		return name + ".exe"
	}
	return name
}
func (c Config) BinaryName() string {
	n := strings.TrimSpace(c.Project.Name)
	if n == "" {
		n = "app"
	}
	return filepath.Base(n)
}
