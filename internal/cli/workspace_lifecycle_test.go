package cli

import (
	"testing"

	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/project"
)

func TestModuleSlugUsesModulePath(t *testing.T) {
	got := moduleSlug(project.Module{Path: "example.com/acme/api", Dir: "/workspace/api"})
	if len(got) < len("example.com-acme-api-") || got[:len("example.com-acme-api-")] != "example.com-acme-api-" {
		t.Fatalf("unexpected slug: %q", got)
	}
}

func TestModuleSlugFallsBackToDirectory(t *testing.T) {
	got := moduleSlug(project.Module{Dir: "/workspace/worker"})
	if len(got) < len("worker-") || got[:len("worker-")] != "worker-" {
		t.Fatalf("unexpected slug: %q", got)
	}
}

func TestPackageVariablesProfileName(t *testing.T) {
	target := config.Target{OS: "linux", Arch: "amd64"}
	if got := packageVariables(config.Defaults(), "demo", "prod", "1.0.0", "abc", "main", target)["profile.name"]; got != "prod" {
		t.Fatalf("profile.name = %q, want prod", got)
	}
	if got := packageVariables(config.Defaults(), "demo", "", "1.0.0", "abc", "main", target)["profile.name"]; got != "default" {
		t.Fatalf("profile.name = %q, want default", got)
	}
}
