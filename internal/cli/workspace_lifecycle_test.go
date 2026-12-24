package cli

import (
	"testing"

	"github.com/example/gobuild/internal/project"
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
