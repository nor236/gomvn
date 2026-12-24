package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/example/gobuild/internal/config"
)

func TestRunTargetsPreservesOrder(t *testing.T) {
	targets := []config.Target{{OS: "linux", Arch: "amd64"}, {OS: "windows", Arch: "amd64"}}
	got, err := RunTargets(context.Background(), targets, 2, func(_ context.Context, target config.Target) (string, error) { return target.String(), nil })
	if err != nil {
		t.Fatal(err)
	}
	for i := range targets {
		if got[i].Target != targets[i] {
			t.Fatalf("result order changed: %#v", got)
		}
	}
}

func TestRunTargetsReportsFailure(t *testing.T) {
	targets := []config.Target{{OS: "linux", Arch: "amd64"}}
	got, err := RunTargets(context.Background(), targets, 1, func(context.Context, config.Target) (string, error) { return "", errors.New("compiler failed") })
	if err == nil || got[0].Status != "failed" {
		t.Fatalf("expected failed result, got %#v, %v", got, err)
	}
}
