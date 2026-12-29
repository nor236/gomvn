package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Version  int                `yaml:"version"`
	Project  Project            `yaml:"project"`
	Build    Build              `yaml:"build"`
	Test     Test               `yaml:"test"`
	Package  Package            `yaml:"package"`
	Release  Release            `yaml:"release"`
	Metadata Metadata           `yaml:"metadata"`
	Hooks    Hooks              `yaml:"hooks"`
	Cache    Cache              `yaml:"cache"`
	Profiles map[string]Profile `yaml:"profiles"`
}
type Cache struct {
	Enabled bool `yaml:"enabled"`
}
type Profile struct {
	Build *Build `yaml:"build"`
	Test  *Test  `yaml:"test"`
}

func (c *Config) ApplyProfile(name string) error {
	if name == "" {
		return nil
	}
	p, ok := c.Profiles[name]
	if !ok {
		return fmt.Errorf("unknown profile %q", name)
	}
	if p.Build != nil {
		c.Build = *p.Build
	}
	if p.Test != nil {
		c.Test = *p.Test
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
	Output    string            `yaml:"output"`
	Formats   []string          `yaml:"formats"`
	Include   []string          `yaml:"include"` // legacy root-relative include patterns
	Exclude   []string          `yaml:"exclude"`
	Resources []Resource        `yaml:"resources"`
	Filtering Filtering         `yaml:"filtering"`
	Variables map[string]string `yaml:"variables"`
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
	return Config{Version: 1, Project: Project{Type: "binary", Main: "."}, Build: Build{Output: "dist/bin", CGO: 0, Trimpath: &trim, Parallel: 2}, Test: Test{Enabled: true}, Package: Package{Output: "dist", Formats: []string{"tar.gz"}}, Release: Release{Enabled: true, Version: "auto", Checksum: "sha256", Manifest: true}, Metadata: Metadata{Version: "Version", Commit: "Commit", Branch: "Branch", BuildTime: "BuildTime", Package: "main"}}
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
	for _, f := range c.Package.Formats {
		if f != "zip" && f != "tar.gz" {
			return fmt.Errorf("unsupported package format %q", f)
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
	if len(c.Package.Formats) == 0 {
		c.Package.Formats = d.Package.Formats
	}
	if c.Package.Filtering.BeginToken == "" {
		c.Package.Filtering.BeginToken = "${"
	}
	if c.Package.Filtering.EndToken == "" {
		c.Package.Filtering.EndToken = "}"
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
