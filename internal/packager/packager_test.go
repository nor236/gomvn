package packager

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCreateZipAndRejectTraversal(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "app")
	if err := os.WriteFile(bin, []byte("binary"), 0755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out.zip")
	if err := Create(nil, bin, dest, "zip"); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != "app" {
		t.Fatalf("unexpected archive: %#v", z.File)
	}
	if err := Create([]File{{Source: bin, Name: "../escape"}}, bin, filepath.Join(dir, "bad.zip"), "zip"); err == nil {
		t.Fatal("expected traversal path rejection")
	}
}

func TestCreateRunSelfExtract(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "app")
	binBody := "#!/bin/sh\necho \"hello $1\"\n"
	if err := os.WriteFile(bin, []byte(binBody), 0755); err != nil {
		t.Fatal(err)
	}
	resource := filepath.Join(dir, "app.conf")
	if err := os.WriteFile(resource, []byte("port=8080\n"), 0644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out.run")
	if err := Create([]File{{Source: resource, Name: "etc/app.conf"}}, bin, dest, "run"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("#!/usr/bin/env sh\n")) {
		t.Fatalf("run archive does not start with a shell header: %q", data[:min(len(data), 32)])
	}
	marker := []byte("\n" + runArchiveMarker + "\n")
	idx := bytes.Index(data, marker)
	if idx < 0 {
		t.Fatal("run archive marker not found")
	}
	header := data[:idx]
	if !bytes.Contains(header, []byte("APP_BINARY='app'")) {
		t.Fatalf("run header does not embed the binary name:\n%s", header)
	}
	if bytes.Contains(header, []byte("\r")) {
		t.Fatal("run header must use LF line endings")
	}
	archiveData := data[idx+len(marker):]
	gz, err := gzip.NewReader(bytes.NewReader(archiveData))
	if err != nil {
		t.Fatalf("open embedded gzip: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	entries := map[string]string{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read embedded tar: %v", err)
		}
		content, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		entries[h.Name] = string(content)
	}
	if entries["app"] != binBody {
		t.Fatalf("embedded binary = %q, want %q", entries["app"], binBody)
	}
	if entries["etc/app.conf"] != "port=8080\n" {
		t.Fatalf("embedded resource = %q", entries["etc/app.conf"])
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(dest)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm()&0111 == 0 {
			t.Fatalf("run archive is not executable: %v", st.Mode())
		}
		if _, err := exec.LookPath("sh"); err == nil {
			for _, tool := range []string{"awk", "tail", "tar", "mktemp", "chmod"} {
				if _, err := exec.LookPath(tool); err != nil {
					t.Skipf("self-extract runtime tool %q unavailable: %v", tool, err)
				}
			}
			out, err := exec.Command(dest, "world").CombinedOutput()
			if err != nil {
				t.Fatalf("self-extract run failed: %v\n%s", err, out)
			}
			if string(out) != "hello world\n" {
				t.Fatalf("self-extract output = %q, want %q", out, "hello world\n")
			}
		}
	}
	if !strings.HasPrefix(RunScript("a'b"), "#!/usr/bin/env sh\n") {
		t.Fatal("RunScript missing shebang")
	}
	if !strings.Contains(RunScript("a'b"), "APP_BINARY='a'\\''b'") {
		t.Fatal("RunScript did not quote single quotes in binary name")
	}
}
