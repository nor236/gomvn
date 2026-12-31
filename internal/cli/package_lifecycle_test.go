package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/nor236/gomvn/internal/logging"
)

func TestPackageRunsBuildAndPackageHooksInOrder(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go toolchain unavailable: %v", err)
	}
	root := t.TempDir()
	files := map[string]string{
		"go.mod":             "module example.com/package-lifecycle\n\ngo 1.21\n",
		"cmd/app/main.go":    "package main\n\nfunc main() {}\n",
		"tools/hook/main.go": "package main\n\nimport (\n\t\"os\"\n)\n\nfunc main() {\n\tf, err := os.OpenFile(\"hook.log\", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)\n\tif err != nil {\n\t\tos.Exit(1)\n\t}\n\tdefer f.Close()\n\t_, _ = f.WriteString(os.Args[1] + \"\\n\")\n}\n",
		"gomvn.yml":          "",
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
	cfgFile = filepath.Join(root, "gomvn.yml")
	profileName = ""
	logLevel, logFormat, noColor, verbose = "error", "json", true, false

	log := logging.New(io.Discard, io.Discard, logLevel, logFormat, false)
	if err := runPackage(context.Background(), false, "", false, log, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "hook.log"))
	if err != nil {
		t.Fatal(err)
	}
	want := "preBuild\npostBuild\nprePackage\npostPackage\n"
	if string(data) != want {
		t.Fatalf("hook order = %q, want %q", data, want)
	}
}
