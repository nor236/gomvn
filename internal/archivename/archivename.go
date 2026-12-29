package archivename

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"text/template"
)

// Data is the template context available in package.name_template.
type Data struct {
	ProjectName string            // configured project name
	Module      string            // module slug in workspace mode; project name in single-module mode
	ModuleSlug  string            // alias of Module
	ModulePath  string            // Go module path (or workspace module path)
	Version     string            // build/release version
	Os          string            // target GOOS (GoReleaser-style field name)
	OS          string            // alias of Os
	Arch        string            // target GOARCH
	Format      string            // archive format, e.g. tar.gz or zip
	Commit      string            // short Git commit hash
	Branch      string            // Git branch
	GoVersion   string            // Go runtime version used by gomvn
	BuildTime   string            // packaging time in UTC RFC3339 format
	Profile     string            // active --profile name, or "default" when none is selected
	Vars        map[string]string // all build-time variables (built-in + configured variables)
}

// Namer renders and validates archive file names from a name_template.
// A Namer tracks rendered names and rejects duplicates within one packaging run.
type Namer struct {
	tmpl string
	seen map[string]struct{}
}

func New(nameTemplate string) *Namer {
	return &Namer{tmpl: nameTemplate, seen: map[string]struct{}{}}
}

// ValidateTemplate parses and executes the template with sample data so both
// syntax errors and unknown field references are reported during config load.
func ValidateTemplate(text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	t, err := parseTemplate(text)
	if err != nil {
		return err
	}
	sample := Data{
		ProjectName: "project",
		Module:      "module",
		ModuleSlug:  "module",
		ModulePath:  "example.com/module",
		Version:     "1.0.0",
		Os:          "linux",
		OS:          "linux",
		Arch:        "amd64",
		Format:      "tar.gz",
		Commit:      "abcdef123456",
		Branch:      "main",
		GoVersion:   "go1.22.0",
		BuildTime:   "2026-01-01T00:00:00Z",
		Profile:     "default",
		Vars: map[string]string{
			"project.name":    "project",
			"project.version": "1.0.0",
			"module.name":     "module",
			"git.commit":      "abcdef123456",
			"git.branch":      "main",
			"build.goos":      "linux",
			"build.goarch":    "amd64",
			"go.version":      "go1.22.0",
			"build.time":      "2026-01-01T00:00:00Z",
			"profile.name":    "default",
		},
	}
	var b bytes.Buffer
	if err := t.Execute(&b, sample); err != nil {
		return err
	}
	return nil
}

// Render produces the final archive file name. When nameTemplate is empty,
// fallbackBase is used. The format extension is appended automatically unless
// the rendered name already ends with it.
func (n *Namer) Render(data Data, fallbackBase string) (string, error) {
	base := fallbackBase
	if strings.TrimSpace(n.tmpl) != "" {
		t, err := parseTemplate(n.tmpl)
		if err != nil {
			return "", fmt.Errorf("package.name_template: %w", err)
		}
		var b bytes.Buffer
		if err := t.Execute(&b, data); err != nil {
			return "", fmt.Errorf("package.name_template: %w", err)
		}
		base = strings.TrimSpace(b.String())
		base, err = replacePlaceholders(base, data.Vars)
		if err != nil {
			return "", fmt.Errorf("package.name_template: %w", err)
		}
	}
	if base == "" {
		return "", errors.New("invalid archive name: package.name_template rendered an empty name")
	}
	if strings.HasSuffix(base, ".") {
		return "", fmt.Errorf("invalid archive name %q: must not end with a dot", base)
	}
	ext := "." + data.Format
	name := base
	if !strings.HasSuffix(name, ext) {
		name += ext
	}
	if err := validate(name); err != nil {
		return "", fmt.Errorf("invalid archive name %q: %w", name, err)
	}
	key := strings.ToLower(name)
	if _, exists := n.seen[key]; exists {
		return "", fmt.Errorf("duplicate archive name %q: package.name_template must produce a unique name for each module, target and format", name)
	}
	n.seen[key] = struct{}{}
	return name, nil
}

var funcMap = template.FuncMap{
	"replace": func(old, new, s string) string { return strings.ReplaceAll(s, old, new) },
	"lower":   strings.ToLower,
	"upper":   strings.ToUpper,
	"trim":    strings.TrimSpace,
}

// replacePlaceholders expands ${name} references using all build-time variables.
// Unlike filtering, an unresolved variable is always an error in a name template.
func replacePlaceholders(input string, vars map[string]string) (string, error) {
	var out strings.Builder
	for {
		start := strings.Index(input, "${")
		if start < 0 {
			out.WriteString(input)
			return out.String(), nil
		}
		out.WriteString(input[:start])
		rest := input[start+2:]
		stop := strings.Index(rest, "}")
		if stop < 0 {
			out.WriteString(input[start:])
			return out.String(), nil
		}
		key := rest[:stop]
		value, ok := vars[key]
		if !ok {
			return "", fmt.Errorf("unresolved variable %q", key)
		}
		out.WriteString(value)
		input = rest[stop+1:]
	}
}

func parseTemplate(text string) (*template.Template, error) {
	return template.New("package.name_template").Funcs(funcMap).Parse(text)
}

func validate(name string) error {
	if name == "." || name == ".." {
		return errors.New("must be a file name")
	}
	if strings.ContainsAny(name, `/\`) {
		return errors.New("must not contain path separators")
	}
	if strings.ContainsAny(name, `<>:"|?*`) {
		return errors.New(`must not contain < > : " | ? *`)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return errors.New("must not contain control characters")
		}
	}
	return nil
}
