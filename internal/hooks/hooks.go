// Package hooks executes explicitly configured lifecycle commands.
package hooks

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/nor236/gomvn/internal/buildlog"
	"github.com/nor236/gomvn/internal/config"
)

type Result struct {
	Name     string        `json:"name"`
	Command  string        `json:"command"`
	Duration time.Duration `json:"duration"`
	Status   string        `json:"status"`
	Error    string        `json:"error,omitempty"`
}

// Run executes hooks sequentially. Commands are executed directly (without a
// shell), so arguments are not interpolated and shell metacharacters are inert.
func Run(ctx context.Context, root string, list []config.Hook, stdout, stderr interface{ Write([]byte) (int, error) }) ([]Result, error) {
	results := make([]Result, 0, len(list))
	for i, h := range list {
		if strings.TrimSpace(h.Command) == "" {
			return results, fmt.Errorf("hook[%d]: command is required", i)
		}
		dir := root
		if h.Dir != "" {
			if filepath.IsAbs(h.Dir) {
				return results, fmt.Errorf("hook %q: dir must be relative", h.Name)
			}
			rootAbs, err := filepath.Abs(root)
			if err != nil {
				return results, err
			}
			dir = filepath.Join(rootAbs, filepath.Clean(h.Dir))
			rel, err := filepath.Rel(rootAbs, dir)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return results, fmt.Errorf("hook %q: dir escapes project root", h.Name)
			}
			// Resolve symlinks on both sides to prevent a lexically-contained path
			// from escaping through a symlink in the project tree.
			rootReal, err := filepath.EvalSymlinks(rootAbs)
			if err != nil {
				return results, fmt.Errorf("hook %q: resolve project root: %w", h.Name, err)
			}
			dirReal, err := filepath.EvalSymlinks(dir)
			if err != nil {
				return results, fmt.Errorf("hook %q: resolve working directory: %w", h.Name, err)
			}
			realRel, err := filepath.Rel(rootReal, dirReal)
			if err != nil || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
				return results, fmt.Errorf("hook %q: dir escapes project root through symlink", h.Name)
			}
		}
		hctx := ctx
		cancel := func() {}
		if h.Timeout != "" {
			d, err := time.ParseDuration(h.Timeout)
			if err != nil || d <= 0 {
				return results, fmt.Errorf("hook %q: invalid timeout %q", h.Name, h.Timeout)
			}
			hctx, cancel = context.WithTimeout(ctx, d)
		}
		name := h.Name
		if name == "" {
			name = fmt.Sprintf("hook-%d", i+1)
		}
		command := strings.TrimSpace(h.Command + " " + strings.Join(h.Args, " "))
		fields := []buildlog.Field{
			buildlog.F("name", name),
			buildlog.F("command", command),
		}
		if h.Dir != "" {
			fields = append(fields, buildlog.F("dir", h.Dir))
		}
		buildlog.Info(buildlog.Stage, "running hook", fields...)
		start := time.Now()
		cmd := exec.CommandContext(hctx, h.Command, h.Args...)
		cmd.Dir = dir
		cmd.Env = mergeEnv(os.Environ(), h.Env)
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		err := cmd.Run()
		cancel()
		duration := time.Since(start)
		if err != nil {
			buildlog.Error(buildlog.Detail, "hook failed",
				buildlog.F("name", name),
				buildlog.F("duration", duration),
				buildlog.F("error", err))
		} else {
			buildlog.Info(buildlog.Detail, "hook finished",
				buildlog.F("name", name),
				buildlog.F("duration", duration))
		}
		r := Result{Name: name, Command: h.Command, Duration: duration, Status: "success"}
		if err != nil {
			r.Status = "failed"
			r.Error = err.Error()
			results = append(results, r)
			return results, fmt.Errorf("hook %s failed: %w", name, err)
		}
		results = append(results, r)
	}
	return results, nil
}
func mergeEnv(base []string, values map[string]string) []string {
	out := make([]string, 0, len(base)+len(values))
	seen := map[string]bool{}
	for _, v := range base {
		k, _, ok := strings.Cut(v, "=")
		if ok {
			if x, yes := values[k]; yes {
				if !seen[k] {
					out = append(out, k+"="+x)
					seen[k] = true
				}
				continue
			}
		}
		out = append(out, v)
	}
	for k, v := range values {
		if !seen[k] {
			out = append(out, k+"="+v)
		}
	}
	return out
}
