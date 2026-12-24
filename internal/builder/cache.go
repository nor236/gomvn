package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type cacheRecord struct {
	Fingerprint string `json:"fingerprint"`
	Output      string `json:"output"`
}

// fingerprint hashes source/config inputs and the effective Go toolchain/target settings.
func fingerprint(root string, args []string, env map[string]string) (string, error) {
	h := sha256.New()
	files := []string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			n := d.Name()
			if p != root && (n == ".git" || n == ".gobuild" || n == "dist" || n == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			if strings.HasSuffix(rel, ".go") || rel == "go.mod" || rel == "go.sum" || rel == "go.work" || rel == "go.work.sum" || strings.HasSuffix(rel, ".c") || strings.HasSuffix(rel, ".h") {
				files = append(files, rel)
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	for _, f := range files {
		b, e := os.ReadFile(filepath.Join(root, f))
		if e != nil {
			return "", e
		}
		fmt.Fprintf(h, "%s\x00", f)
		h.Write(b)
	}
	gv := "unknown"
	if b, e := exec.Command("go", "version").Output(); e == nil {
		gv = strings.TrimSpace(string(b))
	}
	normalized := strings.Join(args, "\x00")
	normalized = regexp.MustCompile(`BuildTime=[^\s\x00]+`).ReplaceAllString(normalized, "BuildTime=<BUILD_TIME>")
	fmt.Fprintf(h, "\x00%s\x00%s", gv, normalized)
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(h, "\x00%s=%s", k, env[k])
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func cachePaths(root, output string) (string, string) {
	dir := filepath.Join(root, ".gobuild", "cache")
	sum := sha256.Sum256([]byte(output))
	return filepath.Join(dir, hex.EncodeToString(sum[:8])+".json"), dir
}
func cacheHit(root, output, fp string) bool {
	p, _ := cachePaths(root, output)
	b, e := os.ReadFile(p)
	if e != nil {
		return false
	}
	var r cacheRecord
	return json.Unmarshal(b, &r) == nil && r.Fingerprint == fp && r.Output == output && fileExists(output)
}
func cacheStore(root, output, fp string) error {
	p, dir := cachePaths(root, output)
	if e := os.MkdirAll(dir, 0755); e != nil {
		return e
	}
	b, e := json.Marshal(cacheRecord{fp, output})
	if e != nil {
		return e
	}
	tmp := p + ".tmp"
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, p)
}
func fileExists(p string) bool { s, e := os.Stat(p); return e == nil && s.Mode().IsRegular() }
