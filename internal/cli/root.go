package cli

import (
	"fmt"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/logging"
	"github.com/nor236/gomvn/internal/project"
	"github.com/nor236/gomvn/internal/vcs"
	"github.com/spf13/cobra"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var cfgFile string
var verbose bool
var profileName string
var logLevel string
var logFormat string
var noColor bool

func Execute() {
	if err := executeArgs(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		logging.New(os.Stderr, os.Stderr, logLevel, logFormat, colorEnabled(os.Stderr)).Error("gomvn", "failed", map[string]interface{}{"error": err.Error()})
		os.Exit(1)
	}
}
func NewRoot() *cobra.Command {
	r := &cobra.Command{
		Use:           "gomvn",
		Short:         "Lightweight Go build and release tool",
		Long:          "Lightweight Go build and release tool.\n\nLifecycle commands (clean, build, test, package, release, verify) can be combined and run in order, for example: gomvn clean package. When package is present, a standalone build command is skipped because package already includes the build lifecycle.",
		Example:       "  gomvn clean package\n  gomvn --profile prod clean package build",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	r.PersistentFlags().StringVarP(&cfgFile, "config", "c", "gomvn.yml", "configuration file")
	r.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	r.PersistentFlags().StringVar(&profileName, "profile", "", "configuration profile (dev/test/prod)")
	r.PersistentFlags().StringVar(&logLevel, "log-level", "info", "log level (debug/info/warn/error)")
	r.PersistentFlags().StringVar(&logFormat, "log-format", "pretty", "log format (pretty/json)")
	r.PersistentFlags().BoolVar(&noColor, "no-color", false, "disable colored log output")
	r.AddCommand(initCmd(), validateCmd(), infoCmd(), buildCmd(), testCmd(), packageCmd(), releaseCmd(), verifyCmd(), modulesCmd(), depsCmd(), cleanCmd())
	return r
}
func load() (config.Config, string, error) {
	root, e := os.Getwd()
	if e != nil {
		return config.Config{}, "", e
	}
	path := cfgFile
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	c := config.Defaults()
	if _, e = os.Stat(path); e == nil {
		c, e = config.Load(path)
		if e != nil {
			return c, root, e
		}
	} else if !os.IsNotExist(e) {
		return c, root, e
	}
	c.ApplyDefaults()
	if e = c.ApplyProfile(profileName); e != nil {
		return c, root, e
	}
	if c.Project.Name == "" {
		c.Project.Name = project.DetectName(root)
	}
	return c, root, c.Validate()
}
func initCmd() *cobra.Command {
	return &cobra.Command{Use: "init", Short: "Create a starter gomvn.yml", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Init")
		start := time.Now()
		name := filepath.Base(mustWD())
		log.Info("init", "starting", map[string]interface{}{"project": name})
		if _, e := os.Stat("gomvn.yml"); e == nil {
			return fmt.Errorf("gomvn.yml already exists")
		}
		content := fmt.Sprintf(`version: 1
project:
  name: %s
  type: binary
  main: ./cmd/server
build:
  output: dist/bin
  goos: [linux, windows, darwin]
  goarch: [amd64, arm64]
  cgo: 0
  parallel: 2
test:
  enabled: true
package:
  output: dist
  formats:
    windows: [zip]
    linux: [tar.gz, zip]
  name_template: "{{ .ProjectName }}_{{ .Os }}_{{ .Arch }}"
  resources:
    - source: configs
      target: etc/server
      includes: ["**/*.yaml", "**/*.yml"]
      excludes: ["local.*"]
      filtering: true
    - source: scripts/start.sh
      target: bin/server-start
      filtering: false
    - source: LICENSE
      target: LEGAL.txt
release:
  enabled: true
  version: auto
  checksum: sha256
  manifest: true
metadata:
  package: main
  version: Version
  commit: Commit
  branch: Branch
  buildTime: BuildTime

`, name)
		if e := os.WriteFile("gomvn.yml", []byte(content), 0644); e != nil {
			return e
		}
		log.Info("init", "complete", map[string]interface{}{"status": "success", "path": "gomvn.yml", "duration": time.Since(start)})
		return nil
	}}
}
func mustWD() string { s, _ := os.Getwd(); return s }
func validate(c config.Config, root string) error {
	if err := project.Validate(root, c.Project.Main); err != nil {
		return fmt.Errorf("project validation: %w", err)
	}
	if _, err := exec.LookPath("go"); err != nil {
		return fmt.Errorf("go toolchain not found: %w", err)
	}
	return nil
}
func validateCmd() *cobra.Command {
	return &cobra.Command{Use: "validate", Short: "Validate project and configuration", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Validate")
		start := time.Now()
		c, root, e := load()
		if e != nil {
			return e
		}
		git := vcs.Detect(root, "", false)
		if e = expandBaseConfig(&c, activeProfileName(), git.Version, git.Commit, git.Branch); e != nil {
			return e
		}
		log.Info("validate", "starting", map[string]interface{}{"project": c.Project.Name, "root": root})
		if e = validate(c, root); e != nil {
			return e
		}
		log.Info("validate", "complete", map[string]interface{}{
			"status":   "success",
			"project":  c.Project.Name,
			"main":     c.Project.Main,
			"duration": time.Since(start),
		})
		return nil
	}}
}
func infoCmd() *cobra.Command {
	return &cobra.Command{Use: "info", Short: "Show project and Go environment", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Info")
		start := time.Now()
		c, root, e := load()
		if e != nil {
			return e
		}
		git := vcs.Detect(root, "", false)
		if e = expandBaseConfig(&c, activeProfileName(), git.Version, git.Commit, git.Branch); e != nil {
			return e
		}
		log.Info("info", "starting", map[string]interface{}{"root": root})
		log.Info("info", "complete", map[string]interface{}{
			"status":   "success",
			"project":  c.Project.Name,
			"root":     root,
			"main":     c.Project.Main,
			"duration": time.Since(start),
		})
		return nil
	}}
}
func cleanCmd() *cobra.Command {
	return &cobra.Command{Use: "clean", Short: "Remove build output", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Clean")
		start := time.Now()
		c, root, e := load()
		if e != nil {
			return e
		}
		git := vcs.Detect(root, "", false)
		if e = expandBaseConfig(&c, activeProfileName(), git.Version, git.Commit, git.Branch); e != nil {
			return e
		}
		target := filepath.Clean(filepath.Join(root, c.Package.Output))
		rel, err := filepath.Rel(root, target)
		if err != nil {
			return err
		}
		if rel == "." || rel == ".." || filepath.IsAbs(rel) || len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator) {
			return fmt.Errorf("refusing to clean unsafe output path %q", target)
		}
		log.Info("clean", "starting", map[string]interface{}{"target": target})
		if e = os.RemoveAll(target); e != nil {
			return e
		}
		log.Info("clean", "complete", map[string]interface{}{"status": "success", "target": target, "duration": time.Since(start)})
		return nil
	}}
}

func commandLogger(cmdErr io.Writer) *logging.Logger {
	return logging.New(cmdErr, cmdErr, logLevel, logFormat, colorEnabled(cmdErr))
}

func colorEnabled(w io.Writer) bool {
	if noColor {
		return false
	}
	f, ok := w.(*os.File)
	if !ok || f == nil {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
