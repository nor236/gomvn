package builder

import (
	"strings"
	"testing"

	"github.com/nor236/gomvn/internal/config"
)

func TestExpandSettingsWithVars(t *testing.T) {
	cfg := config.Config{
		Build: config.Build{
			Output:  "dist/${profile.name}/${build.goos}_${build.goarch}",
			Tags:    []string{"tag_${profile.name}", "static"},
			Ldflags: []string{"-X main.Profile=${profile.name}"},
		},
	}
	b := Builder{
		Config: cfg,
		Vars: func(target config.Target) map[string]string {
			return map[string]string{
				"profile.name": "dev",
				"build.goos":   target.OS,
				"build.goarch": target.Arch,
			}
		},
	}
	settings, err := b.expandSettings(config.Target{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	if settings.output != "dist/dev/linux_amd64" {
		t.Fatalf("output = %q", settings.output)
	}
	if len(settings.tags) != 2 || settings.tags[0] != "tag_dev" || settings.tags[1] != "static" {
		t.Fatalf("tags = %#v", settings.tags)
	}
	if len(settings.ldflags) != 1 || settings.ldflags[0] != "-X main.Profile=dev" {
		t.Fatalf("ldflags = %#v", settings.ldflags)
	}
}

func TestExpandSettingsRejectsUnresolvedAndEscape(t *testing.T) {
	target := config.Target{OS: "linux", Arch: "amd64"}
	if _, err := (Builder{Config: config.Config{Build: config.Build{Output: "dist/${profile.name}"}}}).expandSettings(target); err == nil || !strings.Contains(err.Error(), `build.output: unresolved variable "profile.name"`) {
		t.Fatalf("expected unresolved output error, got %v", err)
	}
	b := Builder{
		Config: config.Config{Build: config.Build{Output: "${out}"}},
		Vars: func(config.Target) map[string]string {
			return map[string]string{"out": "../outside"}
		},
	}
	if _, err := b.expandSettings(target); err == nil || !strings.Contains(err.Error(), "build.output") {
		t.Fatalf("expected unsafe output error, got %v", err)
	}
	b = Builder{
		Config: config.Config{Build: config.Build{Output: "dist", Tags: []string{"${missing}"}}},
		Vars: func(config.Target) map[string]string {
			return map[string]string{}
		},
	}
	if _, err := b.expandSettings(target); err == nil || !strings.Contains(err.Error(), "build.tags[0]") {
		t.Fatalf("expected unresolved tag error, got %v", err)
	}
}
