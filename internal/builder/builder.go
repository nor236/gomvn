package builder

import (
	"context"
	"fmt"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/logging"
	buildvars "github.com/nor236/gomvn/internal/vars"
	"github.com/nor236/gomvn/internal/vcs"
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
	Log     *logging.Logger
	// Vars returns the build-time variable table for a target. When nil,
	// fields containing ${...} placeholders fail with an unresolved variable error.
	Vars func(config.Target) map[string]string
}

type buildSettings struct {
	output  string
	tags    []string
	ldflags []string
}

func (b Builder) expandSettings(t config.Target) (buildSettings, error) {
	var table map[string]string
	if b.Vars != nil {
		table = b.Vars(t)
	}
	output, err := buildvars.Expand(b.Config.Build.Output, table, "build.output")
	if err != nil {
		return buildSettings{}, err
	}
	clean := filepath.Clean(output)
	if filepath.IsAbs(output) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return buildSettings{}, fmt.Errorf("build.output must be a relative path inside the project: %q", output)
	}
	tags, err := buildvars.ExpandSlice(b.Config.Build.Tags, table, "build.tags")
	if err != nil {
		return buildSettings{}, err
	}
	ldflags, err := buildvars.ExpandSlice(b.Config.Build.Ldflags, table, "build.ldflags")
	if err != nil {
		return buildSettings{}, err
	}
	return buildSettings{output: output, tags: tags, ldflags: ldflags}, nil
}

func (b Builder) Build(ctx context.Context, t config.Target) (Result, error) {
	if b.Config.Project.Type == "library" {
		return Result{}, fmt.Errorf("library module %s has no executable artifact", b.Root)
	}
	settings, err := b.expandSettings(t)
	if err != nil {
		return Result{}, err
	}
	name := b.Config.BinaryName()
	outDir := filepath.Join(b.Root, settings.output, t.String())
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return Result{}, err
	}
	out := filepath.Join(outDir, t.BinaryName(name))
	args := []string{"build"}
	if b.Config.Build.Trimpath != nil && *b.Config.Build.Trimpath {
		args = append(args, "-trimpath")
	}
	if len(settings.tags) > 0 {
		args = append(args, "-tags", strings.Join(settings.tags, ","))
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
	ld = append(ld, settings.ldflags...)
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
		if b.Log != nil {
			b.Log.Info("build", "target cached", map[string]interface{}{
				"target": t.String(),
				"output": out,
			})
		}
		return Result{Target: t, Binary: out, Cached: true}, nil
	}
	if b.Log != nil {
		b.Log.Info("build", "compiling target", map[string]interface{}{
			"target": t.String(),
			"output": out,
		})
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = b.Root
	cmd.Env = mergeEnv(os.Environ(), env)
	start := time.Now()
	if b.Verbose && b.Log != nil {
		b.Log.Info("build", "running command", map[string]interface{}{
			"command": "go " + strings.Join(args, " "),
		})
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		elapsed := time.Since(start)
		if b.Log != nil {
			b.Log.Error("build", "target failed", map[string]interface{}{
				"target":   t.String(),
				"duration": elapsed,
				"error":    err.Error(),
			})
		}
		return Result{}, fmt.Errorf("build %s: %w", t.String(), err)
	}
	if b.Config.Cache.Enabled {
		if err := cacheStore(b.Root, out, fp); err != nil {
			if b.Log != nil {
				b.Log.Error("build", "cache store failed", map[string]interface{}{
					"target": t.String(),
					"error":  err.Error(),
				})
			}
			return Result{}, err
		}
	}
	elapsed := time.Since(start)
	if b.Log != nil {
		b.Log.Info("build", "target built", map[string]interface{}{
			"target":   t.String(),
			"output":   out,
			"duration": elapsed,
		})
	}
	return Result{Target: t, Binary: out, Duration: elapsed}, nil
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
