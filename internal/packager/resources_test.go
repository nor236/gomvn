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

func TestPrepareResourcesExpandsKnownVariablesWithoutFiltering(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	content := "name: @{{project.name}}\nversion: @{{project.version}}\nprofile: @{{profile.name}}\ntarget: @{{build.goos}}/@{{build.goarch}}\ncustom: @{{custom.value}}\nruntime: @{{DB_HOST}}\nlegacy: ${project.name}\n"
	if err := os.WriteFile(filepath.Join(root, "configs", "app.yaml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	binary := append([]byte{0x00, 0x01, 0x02}, []byte("@{{project.name}}")...)
	if err := os.WriteFile(filepath.Join(root, "configs", "blob.bin"), binary, 0644); err != nil {
		t.Fatal(err)
	}
	pkg := config.Package{
		Resources: []config.Resource{
			{Source: "configs", Target: "etc/service"},
		},
	}
	vars := map[string]string{
		"project.name":    "demo",
		"project.version": "2.3.4",
		"profile.name":    "dev",
		"build.goos":      "linux",
		"build.goarch":    "amd64",
		"custom.value":    "custom",
	}
	files, cleanup, err := PrepareResources(root, pkg, vars, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	got := map[string][]byte{}
	for _, f := range files {
		b, e := os.ReadFile(f.Source)
		if e != nil {
			t.Fatal(e)
		}
		got[f.Name] = b
	}
	want := "name: demo\nversion: 2.3.4\nprofile: dev\ntarget: linux/amd64\ncustom: custom\nruntime: @{{DB_HOST}}\nlegacy: ${project.name}\n"
	if string(got["etc/service/app.yaml"]) != want {
		t.Fatalf("built-in expansion failed:\n got %q\nwant %q", got["etc/service/app.yaml"], want)
	}
	if !bytes.Equal(got["etc/service/blob.bin"], binary) {
		t.Fatalf("binary resource must not be modified: %q", got["etc/service/blob.bin"])
	}
}

func TestPrepareResourcesResolvesNestedVariables(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	// Filtering enabled with custom tokens: {{@BUILD_PROFILE@}} must resolve to
	// the final value of @BUILD_PROFILE@ ("${profile.name}" -> "dev").
	if err := os.WriteFile(filepath.Join(root, "configs", "filtered.yaml"), []byte("app:\n  profiles.active : \"{{@BUILD_PROFILE@}}\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// Without filtering, known variables (including nested custom ones) are
	// still expanded using the configured delimiters.
	if err := os.WriteFile(filepath.Join(root, "configs", "default.yaml"), []byte("profile={{@BUILD_PROFILE@}}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	pkg := config.Package{
		Filtering: config.Filtering{Enabled: false, BeginToken: "{{", EndToken: "}}"},
		Resources: []config.Resource{
			{Source: "configs/filtered.yaml", Target: "etc/app/filtered.yaml", Filtering: true},
			{Source: "configs/default.yaml", Target: "etc/app/default.yaml"},
		},
	}
	vars := map[string]string{
		"profile.name":    "dev",
		"@BUILD_PROFILE@": "${profile.name}",
	}
	files, cleanup, err := PrepareResources(root, pkg, vars, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	got := map[string]string{}
	for _, f := range files {
		b, e := os.ReadFile(f.Source)
		if e != nil {
			t.Fatal(e)
		}
		got[f.Name] = string(b)
	}
	if want := "app:\n  profiles.active : \"dev\"\n"; got["etc/app/filtered.yaml"] != want {
		t.Fatalf("filtered resource = %q, want %q", got["etc/app/filtered.yaml"], want)
	}
	if want := "profile=dev\n"; got["etc/app/default.yaml"] != want {
		t.Fatalf("default resource = %q, want %q", got["etc/app/default.yaml"], want)
	}
}

func TestPrepareResourcesExpandsVariablesInRuleFields(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "cmd", "configs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"boot.yaml", "app.ini", "app-dev.ini", "app-prod.ini"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	pkg := config.Package{
		Resources: []config.Resource{{
			Source:   "cmd/configs",
			Target:   "configs-${profile.name}",
			Includes: []string{"boot.yaml", "app.ini", "app-${profile.name}.ini"},
		}},
	}
	files, cleanup, err := PrepareResources(root, pkg, map[string]string{"profile.name": "dev"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if len(files) != 3 {
		t.Fatalf("expected 3 resources, got %d: %#v", len(files), files)
	}
	got := map[string]bool{}
	for _, f := range files {
		got[f.Name] = true
	}
	for _, want := range []string{"configs-dev/boot.yaml", "configs-dev/app.ini", "configs-dev/app-dev.ini"} {
		if !got[want] {
			t.Fatalf("missing %q in %#v", want, files)
		}
	}
	if got["configs-dev/app-prod.ini"] {
		t.Fatalf("unexpected app-prod.ini in %#v", files)
	}
}

func TestPrepareResourcesRejectsUnresolvedVariableInPattern(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "configs"), 0755); err != nil {
		t.Fatal(err)
	}
	pkg := config.Package{
		Resources: []config.Resource{{
			Source:   "configs",
			Target:   "configs",
			Includes: []string{"app-${missing}.ini"},
		}},
	}
	_, cleanup, err := PrepareResources(root, pkg, map[string]string{"profile.name": "dev"}, nil)
	if err == nil {
		cleanup()
		t.Fatal("expected unresolved variable error")
	}
	if !strings.Contains(err.Error(), `unresolved variable "missing"`) || !strings.Contains(err.Error(), "package.resources[0].includes[0]") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPrepareResourcesRejectsUnresolvedVariableAndTraversal(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "app.yml"), []byte("value: @{{missing}}\n"), 0644); err != nil {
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
