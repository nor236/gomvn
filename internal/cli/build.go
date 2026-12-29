package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/nor236/gomvn/internal/builder"
	"github.com/nor236/gomvn/internal/buildlog"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/hooks"
	"github.com/nor236/gomvn/internal/lifecycle"
	"github.com/nor236/gomvn/internal/packager"
	"github.com/nor236/gomvn/internal/project"
	"github.com/nor236/gomvn/internal/vcs"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func buildCmd() *cobra.Command {
	var all, allModules bool
	var targetOS, targetArch, version, reportPath string
	c := &cobra.Command{Use: "build", Short: "Build the Go project", RunE: func(cmd *cobra.Command, args []string) error {
		start := time.Now()
		cfg, root, e := load()
		if e != nil {
			return e
		}
		if cfg.Project.Name == "" {
			cfg.Project.Name = project.DetectName(root)
		}
		if !allModules {
			if e = project.Validate(root, cfg.Project.Main); e != nil {
				return fmt.Errorf("project validation: %w", e)
			}
		}
		targets := cfg.ResolveTargets()
		if all && len(cfg.Build.GOOS) == 0 && len(cfg.Build.GOARCH) == 0 {
			targets = []config.Target{{OS: "linux", Arch: "amd64"}, {OS: "linux", Arch: "arm64"}, {OS: "windows", Arch: "amd64"}, {OS: "windows", Arch: "arm64"}, {OS: "darwin", Arch: "amd64"}, {OS: "darwin", Arch: "arm64"}}
		}
		if targetOS != "" || targetArch != "" {
			if targetOS == "" || targetArch == "" {
				return fmt.Errorf("--os and --arch must be used together")
			}
			targets = []config.Target{{OS: targetOS, Arch: targetArch}}
		}
		git := vcs.Detect(root, version, false)
		mode := "single"
		if allModules {
			mode = "workspace"
		}
		buildlog.Info(buildlog.Root, "starting build",
			buildlog.F("project", cfg.Project.Name),
			buildlog.F("root", root),
			buildlog.F("mode", mode),
			buildlog.F("targets", len(targets)))
		buildlog.Info(buildlog.Stage, "running pre-build hooks")
		if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PreBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		if allModules {
			modules, err := project.Modules(root)
			if err != nil {
				return err
			}
			buildlog.Info(buildlog.Stage, "workspace modules", buildlog.F("modules", len(modules)))
			var failures []string
			for _, module := range modules {
				moduleType, typeErr := project.DetectType(module.Dir, cfg.Project.Main)
				if typeErr != nil {
					return typeErr
				}
				if moduleType == "library" {
					buildlog.Info(buildlog.Stage, "skipping module",
						buildlog.F("module", moduleName(module)),
						buildlog.F("reason", "library"))
					continue
				}
				buildlog.Info(buildlog.Stage, "building module",
					buildlog.F("module", moduleName(module)),
					buildlog.F("targets", len(targets)))
				moduleCfg := cfg
				moduleCfg.Project.Name = moduleSlug(module)
				if moduleCfg.Project.Main == "" {
					moduleCfg.Project.Main = "."
				}
				b := builder.Builder{Root: module.Dir, Config: moduleCfg, Git: vcs.Detect(module.Dir, version, false), Verbose: verbose}
				for _, target := range targets {
					if _, err := b.Build(cmd.Context(), target); err != nil {
						failures = append(failures, moduleName(module)+"/"+target.String()+": "+err.Error())
						break
					}
				}
			}
			if len(failures) > 0 {
				return fmt.Errorf("workspace build failures: %s", strings.Join(failures, "; "))
			}
			buildlog.Info(buildlog.Stage, "running post-build hooks")
			if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PostBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
				return e
			}
			buildlog.Info(buildlog.Root, "build complete",
				buildlog.F("status", "success"),
				buildlog.F("modules", len(modules)),
				buildlog.F("duration", time.Since(start)))
			return nil
		}
		b := builder.Builder{Root: root, Config: cfg, Git: git, Verbose: verbose}
		results, runErr := lifecycle.RunTargets(cmd.Context(), targets, cfg.Build.Parallel, func(ctx context.Context, target config.Target) (string, error) {
			result, err := b.Build(ctx, target)
			return result.Binary, err
		})
		if runErr == nil {
			buildlog.Info(buildlog.Stage, "running post-build hooks")
			if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PostBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
				return e
			}
		}
		if reportPath != "" {
			if err := writeBuildReport(root, reportPath, results); err != nil {
				return err
			}
			buildlog.Info(buildlog.Stage, "build report written", buildlog.F("path", reportPath))
		}
		if runErr != nil {
			return runErr
		}
		buildlog.Info(buildlog.Root, "build complete",
			buildlog.F("status", "success"),
			buildlog.F("targets", len(targets)),
			buildlog.F("duration", time.Since(start)))
		return nil
	}}
	c.Flags().BoolVar(&all, "all", false, "build common OS/architecture matrix")
	c.Flags().BoolVar(&allModules, "all-modules", false, "build every main module in go.work")
	c.Flags().StringVar(&targetOS, "os", "", "target operating system")
	c.Flags().StringVar(&targetArch, "arch", "", "target architecture")
	c.Flags().StringVar(&version, "version", "", "version override")
	c.Flags().StringVar(&reportPath, "report", "", "write JSON build report to file")
	return c
}
func testCmd() *cobra.Command {
	var race, coverage, allModules bool
	c := &cobra.Command{Use: "test", Short: "Run Go tests", RunE: func(cmd *cobra.Command, args []string) error {
		start := time.Now()
		cfg, root, e := load()
		if e != nil {
			return e
		}
		if !cfg.Test.Enabled && !cmd.Flags().Changed("force") {
			return fmt.Errorf("tests disabled in configuration")
		}
		if race {
			cfg.Test.Race = true
		}
		if coverage {
			cfg.Test.Coverage = true
		}
		modules := []project.Module{{Path: ".", Dir: root, Main: true}}
		if allModules {
			modules, e = project.Modules(root)
			if e != nil {
				return e
			}
		}
		buildlog.Info(buildlog.Root, "starting test",
			buildlog.F("project", cfg.Project.Name),
			buildlog.F("root", root),
			buildlog.F("modules", len(modules)),
			buildlog.F("race", cfg.Test.Race),
			buildlog.F("coverage", cfg.Test.Coverage))
		if e = testWorkspace(cmd.Context(), modules, cfg, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		buildlog.Info(buildlog.Root, "test complete",
			buildlog.F("status", "success"),
			buildlog.F("modules", len(modules)),
			buildlog.F("duration", time.Since(start)))
		return nil
	}}
	c.Flags().BoolVar(&race, "race", false, "enable race detector")
	c.Flags().BoolVar(&coverage, "coverage", false, "collect coverage")
	c.Flags().BoolVar(&allModules, "all-modules", false, "test every main module in go.work")
	c.Flags().Bool("force", false, "run even when tests are disabled")
	return c
}
func packageCmd() *cobra.Command {
	var allModules bool
	c := &cobra.Command{Use: "package", Short: "Build and package configured targets", RunE: func(cmd *cobra.Command, args []string) error { return runPackage(cmd.Context(), false, "", allModules) }}
	c.Flags().BoolVar(&allModules, "all-modules", false, "package every main module in go.work")
	return c
}
func runPackage(ctx context.Context, snapshot bool, override string, allModules bool) error {
	start := time.Now()
	cfg, root, e := load()
	if e != nil {
		return e
	}
	if cfg.Project.Name == "" {
		cfg.Project.Name = project.DetectName(root)
	}
	if !allModules {
		if e = project.Validate(root, cfg.Project.Main); e != nil {
			return e
		}
	}
	git := vcs.Detect(root, override, snapshot)
	targets := cfg.ResolveTargets()
	if len(cfg.Build.GOOS) == 0 && len(cfg.Build.GOARCH) == 0 {
		targets = []config.Target{{OS: mustOS(), Arch: mustArch()}}
	}
	mode := "single"
	if allModules {
		mode = "workspace"
	}
	buildlog.Info(buildlog.Root, "starting package",
		buildlog.F("project", cfg.Project.Name),
		buildlog.F("root", root),
		buildlog.F("version", git.Version),
		buildlog.F("mode", mode),
		buildlog.F("targets", len(targets)),
		buildlog.F("formats", len(cfg.Package.Formats)))
	buildlog.Info(buildlog.Stage, "running pre-package hooks")
	if _, e = hooks.Run(ctx, root, cfg.Hooks.PrePackage, os.Stdout, os.Stderr); e != nil {
		return e
	}
	if allModules {
		modules, err := project.Modules(root)
		if err != nil {
			return err
		}
		buildlog.Info(buildlog.Stage, "workspace modules", buildlog.F("modules", len(modules)))
		built, err := buildWorkspace(ctx, cfg, modules, targets, git.Version, snapshot)
		if err != nil {
			return err
		}
		paths, err := packageWorkspace(root, cfg, modules, built, git.Version)
		if err != nil {
			return err
		}
		buildlog.Info(buildlog.Stage, "running post-package hooks")
		if _, err = hooks.Run(ctx, root, cfg.Hooks.PostPackage, os.Stdout, os.Stderr); err != nil {
			return err
		}
		buildlog.Info(buildlog.Root, "package complete",
			buildlog.F("status", "success"),
			buildlog.F("modules", len(modules)),
			buildlog.F("artifacts", len(paths)),
			buildlog.F("duration", time.Since(start)))
		return nil
	}
	b := builder.Builder{Root: root, Config: cfg, Git: git, Verbose: verbose}
	files, e := packagerFiles(root, cfg)
	if e != nil {
		return e
	}
	artifacts := 0
	for _, t := range targets {
		r, e := b.Build(ctx, t)
		if e != nil {
			return e
		}
		for _, f := range cfg.Package.Formats {
			ext := f
			name := fmt.Sprintf("%s_%s_%s.%s", cfg.Project.Name, git.Version, t.String(), ext)
			dest := filepath.Join(root, cfg.Package.Output, name)
			if e = packagerCreate(files, r.Binary, dest, f); e != nil {
				buildlog.Error(buildlog.Stage, "archive failed",
					buildlog.F("target", t.String()),
					buildlog.F("format", f),
					buildlog.F("path", dest),
					buildlog.F("error", e))
				return e
			}
			artifacts++
			buildlog.Info(buildlog.Stage, "created archive",
				buildlog.F("project", cfg.Project.Name),
				buildlog.F("target", t.String()),
				buildlog.F("format", f),
				buildlog.F("path", dest))
		}
	}
	buildlog.Info(buildlog.Stage, "running post-package hooks")
	if _, e = hooks.Run(ctx, root, cfg.Hooks.PostPackage, os.Stdout, os.Stderr); e != nil {
		return e
	}
	buildlog.Info(buildlog.Root, "package complete",
		buildlog.F("status", "success"),
		buildlog.F("targets", len(targets)),
		buildlog.F("artifacts", artifacts),
		buildlog.F("duration", time.Since(start)))
	return nil
}
func mustOS() string   { return runtime.GOOS }
func mustArch() string { return runtime.GOARCH }
func packagerFiles(root string, c config.Config) ([]packager.File, error) {
	return packager.Collect(root, c.Package.Include, c.Package.Exclude)
}
func packagerCreate(files []packager.File, binary, dest, format string) error {
	return packager.Create(files, binary, dest, format)
}

func writeBuildReport(root, path string, results []lifecycle.TargetResult) error {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(struct {
		Results []lifecycle.TargetResult `json:"results"`
	}{results}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}
