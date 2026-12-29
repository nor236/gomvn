package cli

import (
	"fmt"
	"github.com/nor236/gomvn/internal/buildlog"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/project"
	"github.com/spf13/cobra"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var cfgFile string
var verbose bool
var profileName string

func Execute() {
	if err := NewRoot().Execute(); err != nil {
		buildlog.Error(buildlog.Root, "failed", buildlog.F("error", err))
		os.Exit(1)
	}
}
func NewRoot() *cobra.Command {
	r := &cobra.Command{Use: "gomvn", Short: "Lightweight Go build and release tool", SilenceUsage: true, SilenceErrors: true}
	r.PersistentFlags().StringVarP(&cfgFile, "config", "c", "gomvn.yml", "configuration file")
	r.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	r.PersistentFlags().StringVar(&profileName, "profile", "", "configuration profile (dev/test/prod)")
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
		start := time.Now()
		if _, e := os.Stat("gomvn.yml"); e == nil {
			return fmt.Errorf("gomvn.yml already exists")
		}
		name := filepath.Base(mustWD())
		buildlog.Info(buildlog.Root, "starting init", buildlog.F("project", name))
		content := fmt.Sprintf("version: 1\nproject:\n  name: %s\n  type: binary\n  main: ./cmd/server\nbuild:\n  output: dist/bin\n  cgo: 0\n  parallel: 2\ntest:\n  enabled: true\npackage:\n  output: dist\n  formats: [tar.gz, zip]\n  include: [configs/**, scripts/**, README.md]\nrelease:\n  enabled: true\n  version: auto\n  checksum: sha256\n  manifest: true\nmetadata:\n  package: main\n  version: Version\n  commit: Commit\n  branch: Branch\n  buildTime: BuildTime\n", name)
		if e := os.WriteFile("gomvn.yml", []byte(content), 0644); e != nil {
			return e
		}
		buildlog.Info(buildlog.Root, "init complete",
			buildlog.F("status", "success"),
			buildlog.F("path", "gomvn.yml"),
			buildlog.F("duration", time.Since(start)))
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
		start := time.Now()
		c, root, e := load()
		if e != nil {
			return e
		}
		buildlog.Info(buildlog.Root, "starting validate",
			buildlog.F("project", c.Project.Name),
			buildlog.F("root", root))
		if e = validate(c, root); e != nil {
			return e
		}
		buildlog.Info(buildlog.Root, "validate complete",
			buildlog.F("status", "success"),
			buildlog.F("project", c.Project.Name),
			buildlog.F("main", c.Project.Main),
			buildlog.F("duration", time.Since(start)))
		return nil
	}}
}
func infoCmd() *cobra.Command {
	return &cobra.Command{Use: "info", Short: "Show project and Go environment", RunE: func(cmd *cobra.Command, args []string) error {
		start := time.Now()
		c, root, e := load()
		if e != nil {
			return e
		}
		buildlog.Info(buildlog.Root, "starting info",
			buildlog.F("project", c.Project.Name),
			buildlog.F("root", root))
		buildlog.Info(buildlog.Root, "info complete",
			buildlog.F("status", "success"),
			buildlog.F("project", c.Project.Name),
			buildlog.F("root", root),
			buildlog.F("main", c.Project.Main),
			buildlog.F("duration", time.Since(start)))
		return nil
	}}
}
func cleanCmd() *cobra.Command {
	return &cobra.Command{Use: "clean", Short: "Remove build output", RunE: func(cmd *cobra.Command, args []string) error {
		start := time.Now()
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
		buildlog.Info(buildlog.Root, "starting clean", buildlog.F("target", target))
		if e = os.RemoveAll(target); e != nil {
			return e
		}
		buildlog.Info(buildlog.Root, "clean complete",
			buildlog.F("status", "success"),
			buildlog.F("target", target),
			buildlog.F("duration", time.Since(start)))
		return nil
	}}
}
