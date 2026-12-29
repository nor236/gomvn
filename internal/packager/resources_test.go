package packager

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/logging"
)

func TestPrepareResourcesMapsRenamesAndFilters(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "configs", "nested"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "configs", "app.yaml"), []byte("name: ${project.name}\nversion: ${project.version}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "configs", "nested", "skip.txt"), []byte("skip"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "LICENSE"), []byte("license"), 0644); err != nil {
		t.Fatal(err)
	}
	pkg := config.Package{
		Resources: []config.Resource{
			{Source: "configs", Target: "etc/service", Includes: []string{"**/*.yaml"}, Filtering: true},
			{Source: "LICENSE", Target: "LEGAL.txt"},
		},
		Filtering: config.Filtering{Enabled: true, FailOnMissing: true, BeginToken: "${", EndToken: "}"},
	}
	files, cleanup, err := PrepareResources(root, pkg, map[string]string{"project.name": "demo", "project.version": "2.3.4"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if len(files) != 2 {
		t.Fatalf("expected 2 resources, got %d: %#v", len(files), files)
	}
	got := map[string]string{}
	for _, f := range files {
		b, e := os.ReadFile(f.Source)
		if e != nil {
			t.Fatal(e)
		}
		got[f.Name] = string(b)
	}
	if !strings.Contains(got["etc/service/app.yaml"], "name: demo") || !strings.Contains(got["etc/service/app.yaml"], "version: 2.3.4") {
		t.Fatalf("filtering failed: %q", got["etc/service/app.yaml"])
	}
	if got["LEGAL.txt"] != "license" {
		t.Fatalf("file rename failed: %q", got["LEGAL.txt"])
	}
}

func TestPrepareResourcesRejectsUnresolvedVariableAndTraversal(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.yml"), []byte("value: ${missing}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	pkg := config.Package{Filtering: config.Filtering{Enabled: true, FailOnMissing: true}, Resources: []config.Resource{{Source: "app.yml", Target: "config/app.yml", Filtering: true}}}
	if _, cleanup, err := PrepareResources(root, pkg, nil, nil); err == nil {
		cleanup()
		t.Fatal("expected unresolved variable error")
	}
	pkg.Resources[0].Target = "../escape.yml"
	if _, cleanup, err := PrepareResources(root, pkg, nil, nil); err == nil {
		cleanup()
		t.Fatal("expected traversal rejection")
	}
}

func TestPrepareResourcesMissingSourceWarnsAndSkips(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("readme"), 0644); err != nil {
		t.Fatal(err)
	}
	pkg := config.Package{
		MissingResource: "warn",
		Resources: []config.Resource{
			{Source: "missing-dir", Target: "etc/service"},
			{Source: "README.md", Target: "README.md"},
		},
	}
	var buf bytes.Buffer
	log := logging.New(&buf, &buf, "info", "pretty", false)
	files, cleanup, err := PrepareResources(root, pkg, nil, log)
	if err != nil {
		t.Fatalf("missing resource should warn instead of failing: %v", err)
	}
	defer cleanup()
	if len(files) != 1 || files[0].Name != "README.md" {
		t.Fatalf("expected only existing resource, got %#v", files)
	}
	out := buf.String()
	if !strings.Contains(out, "resource source missing") || !strings.Contains(out, "source=missing-dir") {
		t.Fatalf("expected missing resource warning, got %q", out)
	}
}

func TestPrepareResourcesMissingSourceErrorsByDefault(t *testing.T) {
	root := t.TempDir()
	pkg := config.Package{
		Resources: []config.Resource{{Source: "missing-dir", Target: "etc/service"}},
	}
	var buf bytes.Buffer
	log := logging.New(&buf, &buf, "debug", "pretty", false)
	_, cleanup, err := PrepareResources(root, pkg, nil, log)
	if err == nil {
		cleanup()
		t.Fatal("expected missing resource error by default")
	}
	if !strings.Contains(err.Error(), "resource source does not exist: missing-dir") {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(buf.String(), "resource source missing") {
		t.Fatalf("should not warn when configured to error: %q", buf.String())
	}
}
