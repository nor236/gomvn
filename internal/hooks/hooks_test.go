package hooks

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/gobuild/internal/config"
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
