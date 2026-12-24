package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Artifact struct {
	Name   string `json:"name"`
	Module string `json:"module,omitempty"`
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Format string `json:"format"`
	SHA256 string `json:"sha256"`
}
type Manifest struct {
	Project   string     `json:"project"`
	Version   string     `json:"version"`
	Commit    string     `json:"commit"`
	Branch    string     `json:"branch"`
	BuildTime string     `json:"buildTime"`
	GoVersion string     `json:"goVersion"`
	Artifacts []Artifact `json:"artifacts"`
}

func Hash(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func Write(root, output string, m Manifest) error {
	dir := filepath.Join(root, output)
	if e := os.MkdirAll(dir, 0755); e != nil {
		return e
	}
	var lines string
	for _, a := range m.Artifacts {
		lines += fmt.Sprintf("%s  %s\n", a.SHA256, a.Name)
	}
	if e := os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(lines), 0644); e != nil {
		return e
	}
	m.BuildTime = time.Now().UTC().Format(time.RFC3339)
	b, e := json.MarshalIndent(m, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), append(b, '\n'), 0644)
}

// Verify checks every artifact listed in a manifest against its SHA256 digest.
func Verify(root, output string) error {
	path := filepath.Join(root, output, "manifest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var m Manifest
	if err = json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}
	if len(m.Artifacts) == 0 {
		return fmt.Errorf("manifest contains no artifacts")
	}
	for _, a := range m.Artifacts {
		clean := filepath.Clean(a.Name)
		if filepath.IsAbs(a.Name) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("unsafe artifact path %q", a.Name)
		}
		actual, e := Hash(filepath.Join(root, output, clean))
		if e != nil {
			return fmt.Errorf("artifact %s: %w", a.Name, e)
		}
		if !strings.EqualFold(actual, a.SHA256) {
			return fmt.Errorf("artifact %s checksum mismatch: expected %s, got %s", a.Name, a.SHA256, actual)
		}
	}
	return nil
}
