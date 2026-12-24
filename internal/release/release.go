package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type Artifact struct {
	Name   string `json:"name"`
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
