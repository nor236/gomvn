package logging

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPrettyLogContainsEventAndFields(t *testing.T) {
	var out bytes.Buffer
	l := New(&out, &out, "debug", "pretty", false)
	l.Info("build", "target built", map[string]interface{}{"target": "linux_amd64"})
	if !strings.Contains(out.String(), "build") || !strings.Contains(out.String(), "target=linux_amd64") {
		t.Fatalf("unexpected log: %s", out.String())
	}
}

func TestJSONLogIsNDJSON(t *testing.T) {
	var out bytes.Buffer
	l := New(&out, &out, "info", "json", false)
	l.Info("package", "artifact created", map[string]interface{}{"format": "zip"})
	var event Event
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &event); err != nil {
		t.Fatal(err)
	}
	if event.Event != "package" || event.Fields["format"] != "zip" {
		t.Fatalf("unexpected event: %#v", event)
	}
}

func TestLevelFiltering(t *testing.T) {
	var out bytes.Buffer
	l := New(&out, &out, "warn", "pretty", false)
	l.Info("build", "hidden", nil)
	l.Warn("build", "visible", nil)
	if strings.Contains(out.String(), "hidden") || !strings.Contains(out.String(), "visible") {
		t.Fatalf("unexpected log: %s", out.String())
	}
}
