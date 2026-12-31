package hooks

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nor236/gomvn/internal/config"
)

func TestRunHook(t *testing.T) {
	var out, errOut bytes.Buffer
	got, err := Run(context.Background(), ".", []config.Hook{{Name: "echo", Command: "go", Args: []string{"version"}}}, &out, &errOut)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Status != "success" {
		t.Fatalf("unexpected result: %#v", got)
	}
}
func TestRejectHookDirectoryEscape(t *testing.T) {
	_, err := Run(context.Background(), ".", []config.Hook{{Command: "go", Dir: "../"}}, nil, nil)
	if err == nil {
		t.Fatal("expected unsafe directory error")
	}
}

func TestExpandHookFields(t *testing.T) {
	h := config.Hook{
		Name:    "prepare",
		Command: "cmd-${profile.name}",
		Args:    []string{"--env=${profile.name}", "plain"},
		Dir:     "scripts/${profile.name}",
		Env:     map[string]string{"PROFILE": "${profile.name}"},
	}
	got, err := expandHook(0, h, map[string]string{"profile.name": "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Command != "cmd-dev" || got.Dir != "scripts/dev" || got.Args[0] != "--env=dev" || got.Args[1] != "plain" || got.Env["PROFILE"] != "dev" {
		t.Fatalf("unexpected expanded hook: %#v", got)
	}
	if h.Command != "cmd-${profile.name}" || h.Args[0] != "--env=${profile.name}" || h.Dir != "scripts/${profile.name}" || h.Env["PROFILE"] != "${profile.name}" {
		t.Fatalf("original hook was mutated: %#v", h)
	}
	_, err = expandHook(0, config.Hook{Name: "bad", Command: "echo", Args: []string{"${missing}"}}, nil)
	if err == nil || !strings.Contains(err.Error(), `hook "bad".args[0]`) || !strings.Contains(err.Error(), `unresolved variable "missing"`) {
		t.Fatalf("expected unresolved args error, got %v", err)
	}
}

func TestRunLoggedWithVars(t *testing.T) {
	var out, errOut bytes.Buffer
	list := []config.Hook{{
		Name:    "env",
		Command: "go",
		Args:    []string{"env", "GOOS"},
		Env:     map[string]string{"GOOS": "${profile.name}"},
	}}
	got, err := RunLoggedWithVars(context.Background(), ".", list, map[string]string{"profile.name": "plan9"}, &out, &errOut, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Status != "success" {
		t.Fatalf("unexpected result: %#v", got)
	}
	if strings.TrimSpace(out.String()) != "plan9" {
		t.Fatalf("expanded env was not applied: %q", out.String())
	}
}

func TestRunRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	_, err := Run(context.Background(), root, []config.Hook{{Name: "escape", Command: "go", Args: []string{"version"}, Dir: "linked"}}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink escape rejection, got %v", err)
	}
}
