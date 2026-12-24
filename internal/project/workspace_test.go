package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestModulesDiscoversWorkspaceMainModules(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain unavailable")
	}
	root := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		content := "module example.com/" + name + "\n\ngo 1.22\n"
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "work", "init", "./alpha", "./beta")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go work init: %v: %s", err, out)
	}
	got, err := Modules(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 modules, got %#v", got)
	}
	if got[0].Path != "example.com/alpha" || got[1].Path != "example.com/beta" {
		t.Fatalf("unexpected modules: %#v", got)
	}
}
