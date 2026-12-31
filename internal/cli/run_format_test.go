package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/nor236/gomvn/internal/config"
)

func TestPackageFormatsForTargetRunOSCheck(t *testing.T) {
	cfg := config.Defaults()
	cfg.Package.Formats.ByOS = map[string][]string{
		"windows": {"run"},
		"linux":   {"tar.gz", "run"},
	}
	if _, err := packageFormatsForTarget(cfg, config.Target{OS: "windows", Arch: "amd64"}); err == nil {
		t.Fatal("expected run format to be rejected for windows target")
	}
	formats, err := packageFormatsForTarget(cfg, config.Target{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatalf("run format rejected for linux target: %v", err)
	}
	if len(formats) != 2 || formats[1] != "run" {
		t.Fatalf("linux formats = %#v, want [tar.gz run]", formats)
	}
}

func TestPackageRunFormatSelfExtract(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go toolchain unavailable: %v", err)
	}
	root := t.TempDir()
	files := map[string]string{
		"go.mod":           "module example.com/run-format\n\ngo 1.21\n",
		"cmd/app/main.go":  "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"run-app\") }\n",
		"configs/app.conf": "port=8080\n",
		"gomvn.yml": `version: 1
project:
  name: demo
  type: binary
  main: ./cmd/app
build:
  output: dist/bin
  goos: [linux]
  goarch: [amd64]
package:
  output: dist
  formats: [run]
  resources:
    - source: configs/app.conf
      target: etc/app.conf
`,
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	oldCfg, oldProfile, oldLevel, oldFormat, oldNoColor, oldVerbose := cfgFile, profileName, logLevel, logFormat, noColor, verbose
	defer func() {
		cfgFile, profileName, logLevel, logFormat, noColor, verbose = oldCfg, oldProfile, oldLevel, oldFormat, oldNoColor, oldVerbose
	}()
	cfgFile = "gomvn.yml"
	profileName = ""
	logLevel, logFormat, noColor, verbose = "error", "pretty", true, false

	var output bytes.Buffer
	if err := executeArgs([]string{"package"}, &output, &output); err != nil {
		t.Fatalf("package with run format failed: %v\n%s", err, output.String())
	}
	matches, err := filepath.Glob(filepath.Join(root, "dist", "*.run"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one .run artifact, got %v\n%s", matches, output.String())
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	marker := []byte("\n__ARCHIVE_BELOW__\n")
	idx := bytes.Index(data, marker)
	if idx < 0 || !bytes.HasPrefix(data, []byte("#!/usr/bin/env sh\n")) {
		t.Fatalf("artifact %s is not a self-extracting shell script", matches[0])
	}
	if !bytes.Contains(data[:idx], []byte("APP_BINARY='demo'")) {
		t.Fatalf("self-extract header missing embedded binary name:\n%s", data[:idx])
	}
	gz, err := gzip.NewReader(bytes.NewReader(data[idx+len(marker):]))
	if err != nil {
		t.Fatalf("open embedded gzip: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	found := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read embedded tar: %v", err)
		}
		found[h.Name] = true
	}
	if !found["demo"] || !found["etc/app.conf"] {
		t.Fatalf("embedded entries = %v, want demo and etc/app.conf", found)
	}
}
