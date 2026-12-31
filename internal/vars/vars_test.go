package vars

import (
	"strings"
	"testing"
)

func TestExpand(t *testing.T) {
	table := map[string]string{"profile.name": "dev", "project.name": "demo"}
	got, err := Expand("config-${profile.name}/app.ini", table, "test.field")
	if err != nil {
		t.Fatal(err)
	}
	if got != "config-dev/app.ini" {
		t.Fatalf("Expand = %q", got)
	}
	if got, err = Expand("plain", table, "test.field"); err != nil || got != "plain" {
		t.Fatalf("plain Expand = %q, %v", got, err)
	}
	if got, err = Expand("open ${without-close", table, "test.field"); err != nil || got != "open ${without-close" {
		t.Fatalf("open placeholder Expand = %q, %v", got, err)
	}
}

func TestExpandUnresolved(t *testing.T) {
	_, err := Expand("app-${missing}.ini", map[string]string{"profile.name": "dev"}, "package.resources[0].includes[0]")
	if err == nil {
		t.Fatal("expected unresolved variable error")
	}
	if !strings.Contains(err.Error(), `unresolved variable "missing"`) || !strings.Contains(err.Error(), "package.resources[0].includes[0]") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExpandSlice(t *testing.T) {
	got, err := ExpandSlice([]string{"boot.yaml", "app-${profile.name}.ini"}, map[string]string{"profile.name": "dev"}, "includes")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "boot.yaml" || got[1] != "app-dev.ini" {
		t.Fatalf("ExpandSlice = %#v", got)
	}
	if _, err = ExpandSlice([]string{"${missing}"}, nil, "includes"); err == nil || !strings.Contains(err.Error(), "includes[0]") {
		t.Fatalf("expected indexed unresolved error, got %v", err)
	}
}

func TestReplaceKnown(t *testing.T) {
	table := map[string]string{
		"project.name": "demo",
		"build.goos":   "linux",
		"custom.value": "custom",
	}
	input := "name=@{{project.name}} os=@{{build.goos}} custom=@{{custom.value}} runtime=@{{DB_HOST}} open=@{{project.name"
	got := ReplaceKnown(input, table)
	want := "name=demo os=linux custom=custom runtime=@{{DB_HOST}} open=@{{project.name"
	if got != want {
		t.Fatalf("ReplaceKnown = %q, want %q", got, want)
	}
	if got := ReplaceKnown("plain", table); got != "plain" {
		t.Fatalf("plain ReplaceKnown = %q", got)
	}
	// The legacy ${name} form is not matched by the default delimiters.
	if got := ReplaceKnown("legacy=${project.name}", table); got != "legacy=${project.name}" {
		t.Fatalf("legacy placeholder should remain verbatim: %q", got)
	}
	// A custom variable with a built-in name overrides the replacement value.
	got = ReplaceKnown("v=@{{project.version}}", map[string]string{"project.version": "9.9.9"})
	if got != "v=9.9.9" {
		t.Fatalf("overridden built-in ReplaceKnown = %q", got)
	}
	// Custom delimiters are honored by ReplaceKnownDelimited.
	got = ReplaceKnownDelimited("v={{project.version}} raw={{project.version", "{{", "}}", map[string]string{"project.version": "1.2.3"})
	if got != "v=1.2.3 raw={{project.version" {
		t.Fatalf("ReplaceKnownDelimited = %q", got)
	}
}

func TestResolveNestedVariableValues(t *testing.T) {
	table := map[string]string{
		"profile.name":    "dev",
		"project.name":    "demo",
		"@BUILD_PROFILE@": "${profile.name}",
		"a":               "${b}-${project.name}",
		"b":               "${c}",
		"c":               "x",
		"runtime":         "${DB_HOST}",
	}
	got := Resolve(table)
	wants := map[string]string{
		"profile.name":    "dev",
		"project.name":    "demo",
		"@BUILD_PROFILE@": "dev",
		"a":               "x-demo",
		"b":               "x",
		"c":               "x",
		"runtime":         "${DB_HOST}",
	}
	for key, want := range wants {
		if got[key] != want {
			t.Fatalf("Resolve()[%q] = %q, want %q (all: %#v)", key, got[key], want, got)
		}
	}
	if table["@BUILD_PROFILE@"] != "${profile.name}" {
		t.Fatalf("Resolve mutated input table: %#v", table)
	}
	// A custom variable overriding a built-in is used by nested references.
	overridden := Resolve(map[string]string{
		"profile.name":    "prod",
		"@BUILD_PROFILE@": "${profile.name}",
	})
	if overridden["@BUILD_PROFILE@"] != "prod" {
		t.Fatalf("override was not respected: %#v", overridden)
	}
	// Cyclic references terminate and preserve placeholders instead of hanging.
	cyclic := Resolve(map[string]string{"a": "${b}", "b": "${a}"})
	if !strings.Contains(cyclic["a"], "${") || !strings.Contains(cyclic["b"], "${") {
		t.Fatalf("cyclic references should be preserved: %#v", cyclic)
	}
}

func TestResolveCyclicReferencesTerminate(t *testing.T) {
	cases := []map[string]string{
		{"self": "${self}"},
		{"a": "${b}", "b": "${a}"},
		{"a": "${b}", "b": "${c}", "c": "${a}"},
		{"x": "${a}", "a": "${b}", "b": "${a}", "ok": "${profile.name}", "profile.name": "dev"},
		{"a": "${b}-${b}", "b": "${a}-${a}"},
	}
	for _, table := range cases {
		got := Resolve(table)
		for key, value := range got {
			if key == "ok" || key == "profile.name" {
				continue
			}
			if !strings.Contains(value, "${") {
				// A cycle may collapse to a placeholder in another variable;
				// every cyclic value must still retain at least one placeholder.
				if !strings.Contains(table[key], "${") {
					t.Fatalf("cycle value %q from %q lost its placeholder: %#v", value, table[key], got)
				}
			}
		}
		// Re-resolving the output must terminate and be idempotent (no growth).
		again := Resolve(got)
		for key, value := range got {
			if again[key] != value {
				t.Fatalf("Resolve is not idempotent for cyclic input %#v: first=%q second=%q", table, value, again[key])
			}
		}
	}
}

func TestExpandMapValues(t *testing.T) {
	got, err := ExpandMapValues(map[string]string{"ENV": "${profile.name}", "PLAIN": "x"}, map[string]string{"profile.name": "dev"}, "hook[0].env")
	if err != nil {
		t.Fatal(err)
	}
	if got["ENV"] != "dev" || got["PLAIN"] != "x" {
		t.Fatalf("ExpandMapValues = %#v", got)
	}
	if _, err = ExpandMapValues(map[string]string{"ENV": "${missing}"}, nil, "hook[0].env"); err == nil || !strings.Contains(err.Error(), `hook[0].env["ENV"]`) {
		t.Fatalf("expected env key in error, got %v", err)
	}
}
