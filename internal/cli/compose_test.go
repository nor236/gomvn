package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestPlanCommandArgsCombinesCommands(t *testing.T) {
	root := NewRoot()
	tests := []struct {
		name string
		args []string
		want [][]string
	}{
		{
			name: "clean package",
			args: []string{"clean", "package"},
			want: [][]string{{"clean"}, {"package"}},
		},
		{
			name: "clean build package skips standalone build",
			args: []string{"clean", "build", "package"},
			want: [][]string{{"clean"}, {"package"}},
		},
		{
			name: "clean package build skips trailing build",
			args: []string{"clean", "package", "build"},
			want: [][]string{{"clean"}, {"package"}},
		},
		{
			name: "global profile flag is replayed to every command",
			args: []string{"--profile", "prod", "clean", "package", "build"},
			want: [][]string{{"--profile", "prod", "clean"}, {"--profile", "prod", "package"}},
		},
		{
			name: "global flag after command is replayed",
			args: []string{"clean", "--profile", "prod", "package"},
			want: [][]string{{"--profile", "prod", "clean"}, {"--profile", "prod", "package"}},
		},
		{
			name: "global flag with equals syntax",
			args: []string{"clean", "--profile=prod", "package"},
			want: [][]string{{"--profile=prod", "clean"}, {"--profile=prod", "package"}},
		},
		{
			name: "global shorthand flag with value",
			args: []string{"clean", "-c", "custom.yml", "package"},
			want: [][]string{{"-c", "custom.yml", "clean"}, {"-c", "custom.yml", "package"}},
		},
		{
			name: "global bool flag",
			args: []string{"clean", "-v", "package"},
			want: [][]string{{"-v", "clean"}, {"-v", "package"}},
		},
		{
			name: "global flag value matching command name is not split",
			args: []string{"--profile", "build", "clean"},
			want: [][]string{{"--profile", "build", "clean"}},
		},
		{
			name: "local flag stays with its command",
			args: []string{"build", "--all", "test"},
			want: [][]string{{"build", "--all"}, {"test"}},
		},
		{
			name: "local flag value matching command name is not split",
			args: []string{"build", "--report", "package"},
			want: [][]string{{"build", "--report", "package"}},
		},
		{
			name: "no package keeps build",
			args: []string{"clean", "build"},
			want: [][]string{{"clean"}, {"build"}},
		},
		{
			name: "package alone drops build before and after",
			args: []string{"build", "package", "build"},
			want: [][]string{{"package"}},
		},
		{
			name: "package flags are preserved",
			args: []string{"clean", "package", "--all-modules"},
			want: [][]string{{"clean"}, {"package", "--all-modules"}},
		},
		{
			name: "double dash stops splitting",
			args: []string{"clean", "--", "package"},
			want: [][]string{{"clean", "--", "package"}},
		},
		{
			name: "non combinable leading command falls back",
			args: []string{"validate", "clean"},
			want: nil,
		},
		{
			name: "help falls back",
			args: []string{"clean", "--help", "package"},
			want: nil,
		},
		{
			name: "unknown flag falls back",
			args: []string{"clean", "--unknown", "package"},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := planCommandArgs(root, tt.args)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("planCommandArgs(%v) = %#v, want %#v", tt.args, got, tt.want)
			}
		})
	}
}

func setupComposeProject(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go toolchain unavailable: %v", err)
	}
	root := t.TempDir()
	files := map[string]string{
		"go.mod":             "module example.com/compose-lifecycle\n\ngo 1.21\n",
		"cmd/app/main.go":    "package main\n\nfunc main() {}\n",
		"tools/hook/main.go": "package main\n\nimport (\n\t\"os\"\n)\n\nfunc main() {\n\tf, err := os.OpenFile(\"hook.log\", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)\n\tif err != nil {\n\t\tos.Exit(1)\n\t}\n\tdefer f.Close()\n\t_, _ = f.WriteString(os.Args[1] + \"\\n\")\n}\n",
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
	hookName := "hook"
	if runtime.GOOS == "windows" {
		hookName += ".exe"
	}
	hookPath := filepath.Join(root, hookName)
	buildHook := exec.Command("go", "build", "-o", hookPath, "./tools/hook")
	buildHook.Dir = root
	if out, err := buildHook.CombinedOutput(); err != nil {
		t.Fatalf("build hook helper: %v\n%s", err, out)
	}
	config := fmt.Sprintf(`version: 1
project:
  name: demo
  type: binary
  main: ./cmd/app
build:
  output: dist/bin
package:
  output: dist
  formats: [zip]
  name_template: "${project.name}_${deploy.channel}"
  variables:
    deploy.channel: dev
profiles:
  prod:
    variables:
      deploy.channel: stable
hooks:
  preBuild:
    - name: pre-build
      command: %s
      args: [preBuild]
  postBuild:
    - name: post-build
      command: %s
      args: [postBuild]
  prePackage:
    - name: pre-package
      command: %s
      args: [prePackage]
  postPackage:
    - name: post-package
      command: %s
      args: [postPackage]
`, strconv.Quote(hookPath), strconv.Quote(hookPath), strconv.Quote(hookPath), strconv.Quote(hookPath))
	if err := os.WriteFile(filepath.Join(root, "gomvn.yml"), []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestExecuteArgsRunsCombinedCommandsInOrder(t *testing.T) {
	root := setupComposeProject(t)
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

	tests := []struct {
		name        string
		args        []string
		wantArchive string
	}{
		{
			name:        "clean build package",
			args:        []string{"clean", "build", "package"},
			wantArchive: "demo_dev.zip",
		},
		{
			name:        "clean package build",
			args:        []string{"clean", "package", "build"},
			wantArchive: "demo_dev.zip",
		},
		{
			name:        "profile clean build package",
			args:        []string{"--profile", "prod", "clean", "build", "package"},
			wantArchive: "demo_stable.zip",
		},
		{
			name:        "profile clean package build",
			args:        []string{"--profile", "prod", "clean", "package", "build"},
			wantArchive: "demo_stable.zip",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profileName, logLevel, logFormat, noColor, verbose = "", "info", "pretty", false, false
			dist := filepath.Join(root, "dist")
			if err := os.RemoveAll(dist); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(dist, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dist, "stale.txt"), []byte("stale"), 0644); err != nil {
				t.Fatal(err)
			}
			_ = os.Remove(filepath.Join(root, "hook.log"))

			var output bytes.Buffer
			if err := executeArgs(tt.args, &output, &output); err != nil {
				t.Fatalf("executeArgs(%v): %v\n%s", tt.args, err, output.String())
			}
			data, err := os.ReadFile(filepath.Join(root, "hook.log"))
			if err != nil {
				t.Fatal(err)
			}
			wantHooks := "preBuild\npostBuild\nprePackage\npostPackage\n"
			if string(data) != wantHooks {
				t.Fatalf("hook order = %q, want %q", data, wantHooks)
			}
			if _, err := os.Stat(filepath.Join(dist, tt.wantArchive)); err != nil {
				t.Fatalf("expected archive %s (clean must run before package): %v\n%s", tt.wantArchive, err, output.String())
			}
			if _, err := os.Stat(filepath.Join(dist, "stale.txt")); !os.IsNotExist(err) {
				t.Fatalf("stale.txt still exists after clean, stat err = %v", err)
			}
			cleanIndex := strings.Index(output.String(), "Clean")
			packageIndex := strings.Index(output.String(), "Package")
			if cleanIndex < 0 || packageIndex < 0 || cleanIndex > packageIndex {
				t.Fatalf("expected Clean before Package in logs, got:\n%s", output.String())
			}
		})
	}
}
