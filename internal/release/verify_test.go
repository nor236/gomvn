package release

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyManifest(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "dist")
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(out, "app.tar.gz")
	if err := os.WriteFile(artifact, []byte("artifact"), 0644); err != nil {
		t.Fatal(err)
	}
	hash, err := Hash(artifact)
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{Project: "app", Version: "1.0.0", Artifacts: []Artifact{{Name: "app.tar.gz", SHA256: hash}}}
	if err = Write(root, "dist", m); err != nil {
		t.Fatal(err)
	}
	if err = Verify(root, "dist"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(artifact, []byte("tampered"), 0644); err != nil {
		t.Fatal(err)
	}
	if err = Verify(root, "dist"); err == nil {
		t.Fatal("expected checksum mismatch")
	}
}

func TestVerifyRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "dist")
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	m := Manifest{Artifacts: []Artifact{{Name: "../escape", SHA256: "deadbeef"}}}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(out, "manifest.json"), b, 0644); err != nil {
		t.Fatal(err)
	}
	if err := Verify(root, "dist"); err == nil {
		t.Fatal("expected traversal rejection")
	}
}
