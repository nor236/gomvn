package config

import (
	"strings"
	"testing"
)

func TestMissingResourceDefaultAndValidation(t *testing.T) {
	c := Defaults()
	c.ApplyDefaults()
	if c.Package.MissingResource != "error" {
		t.Fatalf("default missingResource = %q, want error", c.Package.MissingResource)
	}
	for _, value := range []string{"warn", "error"} {
		c := Defaults()
		c.Package.MissingResource = value
		if err := c.Validate(); err != nil {
			t.Fatalf("missingResource %q should be valid: %v", value, err)
		}
	}
	c = Defaults()
	c.Package.MissingResource = "ignore"
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "package.missingResource") {
		t.Fatalf("expected validation error for missingResource, got %v", err)
	}
}

func TestFilteringDefaultTokens(t *testing.T) {
	c := Defaults()
	c.ApplyDefaults()
	if c.Package.Filtering.BeginToken != "@{{" || c.Package.Filtering.EndToken != "}}" {
		t.Fatalf("default filtering tokens = %q/%q, want @{{/}}", c.Package.Filtering.BeginToken, c.Package.Filtering.EndToken)
	}
	// Explicit tokens are preserved and empty tokens fall back to defaults.
	c.Package.Filtering.BeginToken = "[["
	c.Package.Filtering.EndToken = "]]"
	c.ApplyDefaults()
	if c.Package.Filtering.BeginToken != "[[" || c.Package.Filtering.EndToken != "]]" {
		t.Fatalf("explicit tokens overwritten: %q/%q", c.Package.Filtering.BeginToken, c.Package.Filtering.EndToken)
	}
}

func TestLoadMissingResourceDefaultsToError(t *testing.T) {
	path := writeProfileConfig(t, `version: 1
package:
  resources:
    - source: configs
      target: etc/service
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Package.MissingResource != "error" {
		t.Fatalf("loaded missingResource = %q, want error", cfg.Package.MissingResource)
	}
}

func TestFormatsForOSOverridesAndFallback(t *testing.T) {
	pkg := Defaults().Package
	pkg.Formats = Formats{
		Default: []string{"tar.gz", "zip"},
		ByOS: map[string][]string{
			"windows": {"zip"},
			"linux":   {"tar.gz"},
		},
	}
	if got := pkg.FormatsForOS("windows"); len(got) != 1 || got[0] != "zip" {
		t.Fatalf("windows formats = %#v, want [zip]", got)
	}
	if got := pkg.FormatsForOS("Windows"); len(got) != 1 || got[0] != "zip" {
		t.Fatalf("OS matching should be case-insensitive, got %#v", got)
	}
	if got := pkg.FormatsForOS("darwin"); len(got) != 2 || got[0] != "tar.gz" || got[1] != "zip" {
		t.Fatalf("darwin should fall back to default formats, got %#v", got)
	}
	pkg.Formats.ByOS = nil
	if got := pkg.FormatsForOS("linux"); len(got) != 2 || got[0] != "tar.gz" {
		t.Fatalf("empty OS mapping should use default formats, got %#v", got)
	}
}

func TestFormatsValidation(t *testing.T) {
	valid := Defaults()
	valid.Package.Formats.ByOS = map[string][]string{"windows": {"zip"}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid per-OS formats rejected: %v", err)
	}

	badFormat := Defaults()
	badFormat.Package.Formats.ByOS = map[string][]string{"windows": {"rar"}}
	if err := badFormat.Validate(); err == nil {
		t.Fatal("expected unsupported format error")
	}

	emptyList := Defaults()
	emptyList.Package.Formats.ByOS = map[string][]string{"windows": {}}
	if err := emptyList.Validate(); err == nil {
		t.Fatal("expected empty format list error")
	}

	duplicateOS := Defaults()
	duplicateOS.Package.Formats.ByOS = map[string][]string{"windows": {"zip"}, "Windows": {"tar.gz"}}
	if err := duplicateOS.Validate(); err == nil {
		t.Fatal("expected duplicate OS key error")
	}

	runOK := Defaults()
	runOK.Package.Formats.ByOS = map[string][]string{"linux": {"tar.gz", "run"}, "windows": {"zip"}}
	if err := runOK.Validate(); err != nil {
		t.Fatalf("run format on linux rejected: %v", err)
	}
	runList := Defaults()
	runList.Package.Formats = Formats{Default: []string{"run"}}
	if err := runList.Validate(); err != nil {
		t.Fatalf("run format list rejected: %v", err)
	}
	runWindows := Defaults()
	runWindows.Package.Formats.ByOS = map[string][]string{"windows": {"run"}}
	if err := runWindows.Validate(); err == nil || !strings.Contains(err.Error(), "run") {
		t.Fatalf("expected run on windows validation error, got %v", err)
	}
}

func TestLoadFormatsListAndMappingFromYAML(t *testing.T) {
	listPath := writeProfileConfig(t, `version: 1
package:
  formats: [tar.gz, zip]
`)
	listCfg, err := Load(listPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := listCfg.Package.FormatsForOS("windows"); len(got) != 2 || got[0] != "tar.gz" || got[1] != "zip" {
		t.Fatalf("list formats = %#v, want [tar.gz zip]", got)
	}

	path := writeProfileConfig(t, `version: 1
package:
  formats:
    windows: [zip]
    linux: [tar.gz, zip]
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Package.FormatsForOS("windows"); len(got) != 1 || got[0] != "zip" {
		t.Fatalf("windows formats = %#v, want [zip]", got)
	}
	if got := cfg.Package.FormatsForOS("linux"); len(got) != 2 || got[1] != "zip" {
		t.Fatalf("linux formats = %#v, want [tar.gz zip]", got)
	}
	if got := cfg.Package.FormatsForOS("darwin"); len(got) != 1 || got[0] != "tar.gz" {
		t.Fatalf("darwin formats = %#v, want default [tar.gz]", got)
	}

	defaultPath := writeProfileConfig(t, `version: 1
package:
  formats:
    default: [zip]
    windows: [zip, tar.gz]
`)
	defaultCfg, err := Load(defaultPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := defaultCfg.Package.FormatsForOS("linux"); len(got) != 1 || got[0] != "zip" {
		t.Fatalf("explicit default formats = %#v, want [zip]", got)
	}
	if got := defaultCfg.Package.FormatsForOS("windows"); len(got) != 2 || got[1] != "tar.gz" {
		t.Fatalf("windows formats = %#v, want [zip tar.gz]", got)
	}
}

func TestLoadFormatsRejectsInvalidYAML(t *testing.T) {
	invalidType := writeProfileConfig(t, `version: 1
package:
  formats: tar.gz
`)
	if _, err := Load(invalidType); err == nil || !strings.Contains(err.Error(), "package.formats") {
		t.Fatalf("expected formats type error, got %v", err)
	}
	duplicate := writeProfileConfig(t, `version: 1
package:
  formats:
    windows: [zip]
    Windows: [tar.gz]
`)
	if _, err := Load(duplicate); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate OS key error, got %v", err)
	}
}

func TestLoadMissingResourceFromYAML(t *testing.T) {
	path := writeProfileConfig(t, `version: 1
package:
  missingResource: warn
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Package.MissingResource != "warn" {
		t.Fatalf("loaded missingResource = %q, want warn", cfg.Package.MissingResource)
	}
}
