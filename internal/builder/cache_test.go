package builder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFingerprintChangesWithSource(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "main.go")
	if e := os.WriteFile(p, []byte("package main\n"), 0644); e != nil {
		t.Fatal(e)
	}
	a, e := fingerprint(d, []string{"build"}, map[string]string{"GOOS": "linux"})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(p, []byte("package main\n// changed\n"), 0644); e != nil {
		t.Fatal(e)
	}
	b, e := fingerprint(d, []string{"build"}, map[string]string{"GOOS": "linux"})
	if e != nil {
		t.Fatal(e)
	}
	if a == b {
		t.Fatal("fingerprint did not change")
	}
}
func TestCacheRecord(t *testing.T) {
	d := t.TempDir()
	out := filepath.Join(d, "app")
	if e := os.WriteFile(out, []byte("binary"), 0755); e != nil {
		t.Fatal(e)
	}
	if e := cacheStore(d, out, "abc"); e != nil {
		t.Fatal(e)
	}
	if !cacheHit(d, out, "abc") {
		t.Fatal("expected cache hit")
	}
	if cacheHit(d, out, "def") {
		t.Fatal("unexpected cache hit")
	}
}
