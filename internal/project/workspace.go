package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Module describes a Go module participating in the current workspace.
type Module struct {
	Path string `json:"path"`
	Dir  string `json:"dir"`
	Main bool   `json:"main"`
}

// Modules returns workspace main modules (or the current module when no go.work exists).
func Modules(root string) ([]Module, error) {
	cmd := exec.Command("go", "list", "-m", "-json", "all")
	cmd.Dir = root
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list modules: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	dec := json.NewDecoder(&out)
	var modules []Module
	for {
		var item struct {
			Path string `json:"Path"`
			Dir  string `json:"Dir"`
			Main bool   `json:"Main"`
		}
		if err := dec.Decode(&item); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if item.Main && item.Dir != "" {
			abs, err := filepath.Abs(item.Dir)
			if err != nil {
				return nil, err
			}
			modules = append(modules, Module{Path: item.Path, Dir: abs, Main: true})
		}
	}
	if len(modules) == 0 {
		return nil, fmt.Errorf("no main modules found; check go.mod/go.work")
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Dir < modules[j].Dir })
	return modules, nil
}

// DetectType classifies a module entry package as binary or library using go list.
func DetectType(dir, main string) (string, error) {
	if main == "" {
		main = "."
	}
	cmd := exec.Command("go", "list", "-f", "{{.Name}}", main)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("detect module type in %s: %w", dir, err)
	}
	if strings.TrimSpace(string(out)) == "main" {
		return "binary", nil
	}
	return "library", nil
}
