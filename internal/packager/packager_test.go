package packager

import (
	"archive/zip"
	"os"
	"path/filepath"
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
