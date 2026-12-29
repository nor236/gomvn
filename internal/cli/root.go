package cli

import (
	"fmt"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/logging"
	"github.com/nor236/gomvn/internal/project"
	"github.com/spf13/cobra"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

var cfgFile string
var verbose bool
var profileName string
var logLevel string
var logFormat string
var noColor bool

func Execute() {
	if err := NewRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
func NewRoot() *cobra.Command {
	r := &cobra.Command{Use: "gomvn", Short: "Lightweight Go build and release tool", SilenceUsage: true}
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
		if _, e := os.Stat("gomvn.yml"); e == nil {
			return fmt.Errorf("gomvn.yml already exists")
		}
		name := filepath.Base(mustWD())
		content := fmt.Sprintf("version: 1\nproject:\n  name: %s\n  type: binary\n  main: ./cmd/server\nbuild:\n  output: dist/bin\n  cgo: 0\n  parallel: 2\ntest:\n  enabled: true\npackage:\n  output: dist\n  formats: [tar.gz, zip]\n  include: [configs/**, scripts/**, README.md]\nrelease:\n  enabled: true\n  version: auto\n  checksum: sha256\n  manifest: true\nmetadata:\n  package: main\n  version: Version\n  commit: Commit\n  branch: Branch\n  buildTime: BuildTime\n", name)
		return os.WriteFile("gomvn.yml", []byte(content), 0644)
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
		c, root, e := load()
		if e != nil {
			return e
		}
		if e = validate(c, root); e != nil {
			return e
		}
		fmt.Printf("Project %s: configuration OK\n", c.Project.Name)
		return nil
	}}
}
func infoCmd() *cobra.Command {
	return &cobra.Command{Use: "info", Short: "Show project and Go environment", RunE: func(cmd *cobra.Command, args []string) error {
		c, root, e := load()
		if e != nil {
			return e
		}
		fmt.Printf("Project: %s\nRoot: %s\nMain: %s\n", c.Project.Name, root, c.Project.Main)
		return nil
	}}
}
func cleanCmd() *cobra.Command {
	return &cobra.Command{Use: "clean", Short: "Remove build output", RunE: func(cmd *cobra.Command, args []string) error {
		c, root, e := load()
		if e != nil {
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
		return os.RemoveAll(target)
	}}
}

func commandLogger(cmdOut, cmdErr io.Writer) *logging.Logger {
	color := false
	if !noColor {
		if info, err := os.Stdout.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
			color = true
		}
	}
	return logging.New(cmdOut, cmdErr, logLevel, logFormat, color)
}
