package cli

import (
	"strings"
	"testing"

	"github.com/nor236/gomvn/internal/config"
)

func TestExpandBaseConfigExpandsPaths(t *testing.T) {
	cfg := config.Defaults()
	cfg.Project.Name = "demo"
	cfg.Project.Main = "./cmd/${profile.name}"
	cfg.Package.Output = "dist/${profile.name}/${project.version}"
	if err := expandBaseConfig(&cfg, "dev", "1.2.3", "abc", "main"); err != nil {
		t.Fatal(err)
	}
	if cfg.Project.Main != "./cmd/dev" {
		t.Fatalf("project.main = %q", cfg.Project.Main)
	}
	if cfg.Package.Output != "dist/dev/1.2.3" {
		t.Fatalf("package.output = %q", cfg.Package.Output)
	}
}

func TestExpandBaseConfigRejectsUnresolvedAndEscape(t *testing.T) {
	cfg := config.Defaults()
	cfg.Project.Name = "demo"
	cfg.Package.Output = "dist/${missing}"
	err := expandBaseConfig(&cfg, "dev", "1.2.3", "abc", "main")
	if err == nil || !strings.Contains(err.Error(), `package.output: unresolved variable "missing"`) {
		t.Fatalf("expected unresolved variable error, got %v", err)
	}
	cfg = config.Defaults()
	cfg.Project.Name = "demo"
	cfg.Package.Output = "${out}"
	cfg.Package.Variables = map[string]string{"out": "../escape"}
	err = expandBaseConfig(&cfg, "dev", "1.2.3", "abc", "main")
	if err == nil || !strings.Contains(err.Error(), "package.output") {
		t.Fatalf("expected unsafe output error, got %v", err)
	}
	cfg = config.Defaults()
	cfg.Project.Name = "demo"
	cfg.Project.Main = "./cmd/${out}"
	cfg.Package.Variables = map[string]string{"out": "../../escape"}
	err = expandBaseConfig(&cfg, "dev", "1.2.3", "abc", "main")
	if err == nil || !strings.Contains(err.Error(), "project.main") {
		t.Fatalf("expected unsafe main error, got %v", err)
	}
}

func TestPackageVariablesResolveNestedValues(t *testing.T) {
	cfg := config.Defaults()
	cfg.Package.Variables = map[string]string{
		"@BUILD_PROFILE@": "${profile.name}",
		"nested":          "${@BUILD_PROFILE@}-${project.name}",
	}
	vars := packageVariables(cfg, "demo", "dev", "1.0.0", "abc", "main", config.Target{OS: "linux", Arch: "amd64"})
	if vars["@BUILD_PROFILE@"] != "dev" {
		t.Fatalf("@BUILD_PROFILE@ = %q, want dev", vars["@BUILD_PROFILE@"])
	}
	if vars["nested"] != "dev-demo" {
		t.Fatalf("nested = %q, want dev-demo", vars["nested"])
	}
}

func TestBaseAndTargetVariables(t *testing.T) {
	cfg := config.Defaults()
	base := basePackageVariables(cfg, "demo", "dev", "1.0.0", "abc", "main")
	if _, ok := base["build.goos"]; ok {
		t.Fatalf("base variables must not contain build.goos: %#v", base)
	}
	if _, ok := base["build.goarch"]; ok {
		t.Fatalf("base variables must not contain build.goarch: %#v", base)
	}
	target := packageVariables(cfg, "demo", "dev", "1.0.0", "abc", "main", config.Target{OS: "linux", Arch: "amd64"})
	if target["build.goos"] != "linux" || target["build.goarch"] != "amd64" {
		t.Fatalf("target variables = %#v", target)
	}
	cfg.Package.Variables = map[string]string{"build.goos": "custom"}
	target = packageVariables(cfg, "demo", "dev", "1.0.0", "abc", "main", config.Target{OS: "linux", Arch: "amd64"})
	if target["build.goos"] != "custom" || target["build.goarch"] != "amd64" {
		t.Fatalf("custom variable should override target variable: %#v", target)
	}
}
