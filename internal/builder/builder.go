package builder

import (
	"context"
	"fmt"
	"github.com/example/gobuild/internal/config"
	"github.com/example/gobuild/internal/vcs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Result struct {
	Cached   bool
	Target   config.Target
	Binary   string
	Duration time.Duration
}
type Builder struct {
	Root    string
	Config  config.Config
	Git     vcs.Info
	Verbose bool
}

func (b Builder) Build(ctx context.Context, t config.Target) (Result, error) {
	if b.Config.Project.Type == "library" {
		return Result{}, fmt.Errorf("library module %s has no executable artifact", b.Root)
	}
	name := b.Config.BinaryName()
	outDir := filepath.Join(b.Root, b.Config.Build.Output, t.String())
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return Result{}, err
	}
	out := filepath.Join(outDir, t.BinaryName(name))
	args := []string{"build"}
	if b.Config.Build.Trimpath != nil && *b.Config.Build.Trimpath {
		args = append(args, "-trimpath")
	}
	if len(b.Config.Build.Tags) > 0 {
		args = append(args, "-tags", strings.Join(b.Config.Build.Tags, ","))
	}
	ld := []string{}
	pkg := b.Config.Metadata.Package
	if pkg == "" {
		pkg = "main"
	}
	values := map[string]string{b.Config.Metadata.Version: b.Git.Version, b.Config.Metadata.Commit: b.Git.Commit, b.Config.Metadata.Branch: b.Git.Branch, b.Config.Metadata.BuildTime: time.Now().UTC().Format(time.RFC3339)}
	for key, val := range values {
		if key != "" {
			ld = append(ld, "-X", pkg+"."+key+"="+val)
		}
	}
	ld = append(ld, b.Config.Build.Ldflags...)
	if len(ld) > 0 {
		args = append(args, "-ldflags", strings.Join(ld, " "))
	}
	args = append(args, "-o", out, b.Config.Project.Main)
	env := map[string]string{"GOOS": t.OS, "GOARCH": t.Arch, "CGO_ENABLED": fmt.Sprintf("%d", b.Config.Build.CGO)}
	fp, fpErr := fingerprint(b.Root, args, env)
	if fpErr != nil {
		return Result{}, fpErr
	}
	if b.Config.Cache.Enabled && cacheHit(b.Root, out, fp) {
		return Result{Target: t, Binary: out, Cached: true}, nil
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = b.Root
	cmd.Env = mergeEnv(os.Environ(), env)
	start := time.Now()
	if b.Verbose {
		fmt.Printf("+ go %s\n", strings.Join(args, " "))
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return Result{}, fmt.Errorf("build %s: %w", t.String(), err)
	}
	if b.Config.Cache.Enabled {
		if err := cacheStore(b.Root, out, fp); err != nil {
			return Result{}, err
		}
	}
	return Result{Target: t, Binary: out, Duration: time.Since(start)}, nil
}

// mergeEnv replaces existing keys instead of appending duplicate environment entries.
func mergeEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	seen := make(map[string]bool, len(overrides))
	for _, item := range base {
		key, _, ok := strings.Cut(item, "=")
		if ok {
			if _, replace := overrides[key]; replace {
				if !seen[key] {
					out = append(out, key+"="+overrides[key])
					seen[key] = true
				}
				continue
			}
		}
		out = append(out, item)
	}
	for key, value := range overrides {
		if !seen[key] {
			out = append(out, key+"="+value)
		}
	}
	return out
}
