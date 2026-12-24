package hooks

import (
	"bytes"
	"context"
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
