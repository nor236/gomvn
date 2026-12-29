package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeProfileConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gomvn.yml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestApplyProfileMergesVariables(t *testing.T) {
	path := writeProfileConfig(t, `version: 1
package:
  variables:
    base.only: base
    override: base
    env: base
profiles:
  variables:
    common.only: common
    override: common
    env: common
  dev:
    variables:
      env: dev
      service.port: "8080"
    build:
      output: dist/bin-dev
      goos: [linux]
      goarch: [amd64]
      cgo: 0
      parallel: 2
    test:
      enabled: true
      race: true
      coverage: false
  prod:
    variables:
      env: prod
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ApplyProfile("dev"); err != nil {
		t.Fatal(err)
	}
	wantDev := map[string]string{
		"base.only":    "base",
		"common.only":  "common",
		"override":     "common",
		"env":          "dev",
		"service.port": "8080",
	}
	for k, want := range wantDev {
		if got := cfg.Package.Variables[k]; got != want {
			t.Fatalf("dev variable %q = %q, want %q", k, got, want)
		}
	}
	if len(cfg.Package.Variables) != len(wantDev) {
		t.Fatalf("unexpected dev variables: %#v", cfg.Package.Variables)
	}
	if cfg.Build.Output != "dist/bin-dev" || !cfg.Test.Race {
		t.Fatalf("profile build/test not applied: %#v %#v", cfg.Build, cfg.Test)
	}

	noProfile, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := noProfile.ApplyProfile(""); err != nil {
		t.Fatal(err)
	}
	if noProfile.Package.Variables["common.only"] != "common" || noProfile.Package.Variables["env"] != "common" {
		t.Fatalf("common variables not applied without profile: %#v", noProfile.Package.Variables)
	}
	if _, ok := noProfile.Package.Variables["service.port"]; ok {
		t.Fatalf("profile-only variable leaked into default config: %#v", noProfile.Package.Variables)
	}

	if err := cfg.ApplyProfile("missing"); err == nil {
		t.Fatal("expected unknown profile error")
	}
}

func TestApplyProfileOverridesNameTemplate(t *testing.T) {
	path := writeProfileConfig(t, `version: 1
package:
  name_template: "{{ .ProjectName }}_{{ .Version }}"
profiles:
  variables:
    deploy.channel: stable
  prod:
    package:
      name_template: "${project.name}_${deploy.channel}_${build.goos}_${build.goarch}"
    variables:
      deploy.channel: stable
  reset:
    package:
      name_template: ""
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ApplyProfile("prod"); err != nil {
		t.Fatal(err)
	}
	if cfg.Package.NameTemplate != "${project.name}_${deploy.channel}_${build.goos}_${build.goarch}" {
		t.Fatalf("profile name_template not applied: %q", cfg.Package.NameTemplate)
	}
	if cfg.Package.Variables["deploy.channel"] != "stable" {
		t.Fatalf("profile variables not merged: %#v", cfg.Package.Variables)
	}

	noProfile, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := noProfile.ApplyProfile(""); err != nil {
		t.Fatal(err)
	}
	if noProfile.Package.NameTemplate != "{{ .ProjectName }}_{{ .Version }}" {
		t.Fatalf("profile name_template leaked without profile: %q", noProfile.Package.NameTemplate)
	}

	reset, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := reset.ApplyProfile("reset"); err != nil {
		t.Fatal(err)
	}
	if reset.Package.NameTemplate != "" {
		t.Fatalf("empty profile name_template should reset to default naming: %q", reset.Package.NameTemplate)
	}
}

func TestApplyProfileRejectsInvalidNameTemplate(t *testing.T) {
	path := writeProfileConfig(t, `version: 1
profiles:
  bad:
    package:
      name_template: "{{ .UnknownField }}"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ApplyProfile("bad"); err == nil {
		t.Fatal("expected invalid name_template error")
	}
}

func TestApplyProfileLegacyAndEmptyProfile(t *testing.T) {
	path := writeProfileConfig(t, `version: 1
profiles:
  variables:
    shared: "yes"
  empty:
  legacy:
    test:
      enabled: false
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ApplyProfile("empty"); err != nil {
		t.Fatal(err)
	}
	if cfg.Package.Variables["shared"] != "yes" {
		t.Fatalf("common variable not applied: %#v", cfg.Package.Variables)
	}

	cfg, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.ApplyProfile("legacy"); err != nil {
		t.Fatal(err)
	}
	if cfg.Test.Enabled {
		t.Fatal("legacy profile test override not applied")
	}
}
