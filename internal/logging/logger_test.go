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

func TestWarnAndErrorColorEntireLine(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	var out bytes.Buffer
	l := New(&out, &out, "info", "pretty", true)
	l.Warn("package", "resource source missing", map[string]interface{}{"source": "configs"})
	warnLine := out.String()
	if !strings.HasPrefix(warnLine, "\x1b[38;5;208m") || !strings.HasSuffix(warnLine, "\x1b[0m\n") {
		t.Fatalf("warning line should be orange as a whole: %q", warnLine)
	}
	if !strings.Contains(warnLine, "resource source missing") {
		t.Fatalf("warning line missing content: %q", warnLine)
	}

	out.Reset()
	l.Error("gomvn", "failed", map[string]interface{}{"error": "boom"})
	errLine := out.String()
	if !strings.HasPrefix(errLine, "\x1b[31m") || !strings.HasSuffix(errLine, "\x1b[0m\n") {
		t.Fatalf("error line should be red as a whole: %q", errLine)
	}
	if !strings.Contains(errLine, "failed") {
		t.Fatalf("error line missing content: %q", errLine)
	}
}
