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

	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/logging"
	buildvars "github.com/nor236/gomvn/internal/vars"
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
	return RunLogged(ctx, root, list, stdout, stderr, nil)
}

// RunLogged executes hooks sequentially and records structured lifecycle logs.
func RunLogged(ctx context.Context, root string, list []config.Hook, stdout, stderr interface{ Write([]byte) (int, error) }, log *logging.Logger) ([]Result, error) {
	return RunLoggedWithVars(ctx, root, list, nil, stdout, stderr, log)
}

// RunLoggedWithVars expands build-time ${...} variables in hook command, args,
// dir and env before executing hooks sequentially with structured logs.
func RunLoggedWithVars(ctx context.Context, root string, list []config.Hook, variables map[string]string, stdout, stderr interface{ Write([]byte) (int, error) }, log *logging.Logger) ([]Result, error) {
	results := make([]Result, 0, len(list))
	for i, raw := range list {
		h, err := expandHook(i, raw, variables)
		if err != nil {
			return results, err
		}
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
		start := time.Now()
		name := h.Name
		if name == "" {
			name = fmt.Sprintf("hook-%d", i+1)
		}
		commandLine := h.Command
		if len(h.Args) > 0 {
			commandLine += " " + strings.Join(h.Args, " ")
		}
		if log != nil {
			log.Info("hook", "running", map[string]interface{}{
				"name":    name,
				"command": commandLine,
			})
		}
		cmd := exec.CommandContext(hctx, h.Command, h.Args...)
		cmd.Dir = dir
		cmd.Env = mergeEnv(os.Environ(), h.Env)
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		err = cmd.Run()
		cancel()
		r := Result{Name: name, Command: h.Command, Duration: time.Since(start), Status: "success"}
		if err != nil {
			r.Status = "failed"
			r.Error = err.Error()
			if log != nil {
				log.Error("hook", "failed", map[string]interface{}{
					"name":     name,
					"duration": r.Duration,
					"error":    err.Error(),
				})
			}
			results = append(results, r)
			return results, fmt.Errorf("hook %s failed: %w", name, err)
		}
		if log != nil {
			log.Info("hook", "completed", map[string]interface{}{
				"name":     name,
				"duration": r.Duration,
			})
		}
		results = append(results, r)
	}
	return results, nil
}
func expandHook(index int, h config.Hook, table map[string]string) (config.Hook, error) {
	field := fmt.Sprintf("hook[%d]", index)
	if h.Name != "" {
		field = fmt.Sprintf("hook %q", h.Name)
	}
	command, err := buildvars.Expand(h.Command, table, field+".command")
	if err != nil {
		return h, err
	}
	args, err := buildvars.ExpandSlice(h.Args, table, field+".args")
	if err != nil {
		return h, err
	}
	dir, err := buildvars.Expand(h.Dir, table, field+".dir")
	if err != nil {
		return h, err
	}
	env, err := buildvars.ExpandMapValues(h.Env, table, field+".env")
	if err != nil {
		return h, err
	}
	h.Command = command
	h.Args = args
	h.Dir = dir
	h.Env = env
	return h, nil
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
