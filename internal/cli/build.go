package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/nor236/gomvn/internal/builder"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/hooks"
	"github.com/nor236/gomvn/internal/lifecycle"
	"github.com/nor236/gomvn/internal/packager"
	"github.com/nor236/gomvn/internal/project"
	"github.com/nor236/gomvn/internal/vcs"
	"github.com/spf13/cobra"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func buildCmd() *cobra.Command {
	var all, allModules bool
	var targetOS, targetArch, version, reportPath string
	c := &cobra.Command{Use: "build", Short: "Build the Go project", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.OutOrStdout(), cmd.ErrOrStderr())
		log.Section("Build")
		cfg, root, e := load()
		if e != nil {
			log.Error("config", e.Error(), nil)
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
		log.Info("build", "starting build", map[string]interface{}{"project": cfg.Project.Name, "profile": profileName, "targets": len(targets)})
		if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PreBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		if allModules {
			modules, err := project.Modules(root)
			if err != nil {
				return err
			}
			var failures []string
			for _, module := range modules {
				moduleType, typeErr := project.DetectType(module.Dir, cfg.Project.Main)
				if typeErr != nil {
					return typeErr
				}
				if moduleType == "library" {
					log.Warn("module", "skipping library module", map[string]interface{}{"module": module.Path})
					continue
				}
				moduleCfg := cfg
				moduleCfg.Project.Name = moduleSlug(module)
				if moduleCfg.Project.Main == "" {
					moduleCfg.Project.Main = "."
				}
				b := builder.Builder{Root: module.Dir, Config: moduleCfg, Git: vcs.Detect(module.Dir, version, false), Verbose: verbose}
				for _, target := range targets {
					result, err := b.Build(cmd.Context(), target)
					if err != nil {
						failures = append(failures, module.Path+"/"+target.String()+": "+err.Error())
						break
					}
					log.Info("build", "module target built", map[string]interface{}{"module": module.Path, "target": target.String(), "output": result.Binary, "cached": result.Cached, "duration": result.Duration.Round(time.Millisecond).String()})
				}
			}
			if len(failures) > 0 {
				return fmt.Errorf("workspace build failures: %s", strings.Join(failures, "; "))
			}
			_, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PostBuild, cmd.OutOrStdout(), cmd.ErrOrStderr())
			if e != nil {
				log.Error("build", "post-build hook failed", map[string]interface{}{"error": e.Error()})
				return e
			}
			log.Info("success", "workspace build completed", map[string]interface{}{"modules": len(modules), "targets_per_module": len(targets)})
			return nil
		}
		b := builder.Builder{Root: root, Config: cfg, Git: git, Verbose: verbose}
		results, runErr := lifecycle.RunTargets(cmd.Context(), targets, cfg.Build.Parallel, func(ctx context.Context, target config.Target) (string, error) {
			result, err := b.Build(ctx, target)
			return result.Binary, err
		})
		for _, result := range results {
			if result.Status == "success" {
				log.Info("build", "target built", map[string]interface{}{"target": result.Target.String(), "output": result.Output, "duration": result.Duration.Round(time.Millisecond).String()})
			} else {
				log.Error("build", "target failed", map[string]interface{}{"target": result.Target.String(), "error": result.Error})
			}
		}
		if runErr == nil {
			if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PostBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
				return e
			}
		}
		if reportPath != "" {
			if err := writeBuildReport(root, reportPath, results); err != nil {
				return err
			}
		}
		if runErr != nil {
			log.Error("build", "build failed", map[string]interface{}{"error": runErr.Error()})
		} else {
			log.Info("success", "build completed", map[string]interface{}{"targets": len(results)})
		}
		return runErr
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
		log := commandLogger(cmd.OutOrStdout(), cmd.ErrOrStderr())
		log.Section("Test")
		cfg, root, e := load()
		if e != nil {
			return e
		}
		if !cfg.Test.Enabled && !cmd.Flags().Changed("force") {
			return fmt.Errorf("tests disabled in configuration")
		}
		a := []string{"test", "./..."}
		if race || cfg.Test.Race {
			a = append(a, "-race")
		}
		if coverage || cfg.Test.Coverage {
			a = append(a, "-coverprofile=coverage.out")
		}
		if allModules {
			modules, err := project.Modules(root)
			if err != nil {
				return err
			}
			for _, module := range modules {
				log.Info("test", "testing module", map[string]interface{}{"module": module.Path})
				x := exec.CommandContext(cmd.Context(), "go", a...)
				x.Dir = module.Dir
				x.Stdout = cmd.OutOrStdout()
				x.Stderr = cmd.ErrOrStderr()
				started := time.Now()
				if err = x.Run(); err != nil {
					log.Error("test", "module tests failed", map[string]interface{}{"module": module.Path, "duration": time.Since(started).Round(time.Millisecond).String(), "error": err.Error()})
					return fmt.Errorf("test module %s: %w", module.Path, err)
				}
				log.Info("success", "module tests passed", map[string]interface{}{"module": module.Path, "duration": time.Since(started).Round(time.Millisecond).String()})
			}
			return nil
		}
		x := exec.CommandContext(cmd.Context(), "go", a...)
		x.Dir = root
		x.Stdout = cmd.OutOrStdout()
		x.Stderr = cmd.ErrOrStderr()
		started := time.Now()
		log.Info("test", "running go test", map[string]interface{}{"directory": root, "race": race || cfg.Test.Race, "coverage": coverage || cfg.Test.Coverage})
		err := x.Run()
		if err != nil {
			log.Error("test", "tests failed", map[string]interface{}{"duration": time.Since(started).Round(time.Millisecond).String(), "error": err.Error()})
			return err
		}
		log.Info("success", "tests passed", map[string]interface{}{"duration": time.Since(started).Round(time.Millisecond).String()})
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
	log := commandLogger(os.Stdout, os.Stderr)
	log.Section("Package")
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
	log.Info("package", "starting package assembly", map[string]interface{}{"project": cfg.Project.Name, "version": git.Version, "profile": profileName})
	if _, e = hooks.Run(ctx, root, cfg.Hooks.PrePackage, os.Stdout, os.Stderr); e != nil {
		return e
	}
	targets := cfg.ResolveTargets()
	if len(cfg.Build.GOOS) == 0 && len(cfg.Build.GOARCH) == 0 {
		targets = []config.Target{{OS: mustOS(), Arch: mustArch()}}
	}
	if allModules {
		modules, err := project.Modules(root)
		if err != nil {
			return err
		}
		built, err := buildWorkspace(ctx, cfg, modules, targets, git.Version, snapshot)
		if err != nil {
			return err
		}
		paths, err := packageWorkspace(root, cfg, modules, built, git.Version)
		if err != nil {
			log.Error("package", "workspace package failed", map[string]interface{}{"error": err.Error()})
			return err
		}
		for _, path := range paths {
			log.Info("success", "artifact packaged", map[string]interface{}{"file": path})
		}
		_, err = hooks.Run(ctx, root, cfg.Hooks.PostPackage, os.Stdout, os.Stderr)
		if err != nil {
			log.Error("package", "post-package hook failed", map[string]interface{}{"error": err.Error()})
			return err
		}
		log.Info("success", "workspace package completed", map[string]interface{}{"artifacts": len(paths)})
		return nil
	}
	b := builder.Builder{Root: root, Config: cfg, Git: git, Verbose: verbose}
	for _, t := range targets {
		r, e := b.Build(ctx, t)
		if e != nil {
			return e
		}
		vars := packageVariables(cfg, cfg.Project.Name, git.Version, git.Commit, git.Branch, t)
		files, cleanup, prepErr := packager.PrepareResources(root, cfg.Package, vars)
		if prepErr != nil {
			return prepErr
		}
		for _, f := range cfg.Package.Formats {
			name := fmt.Sprintf("%s_%s_%s.%s", cfg.Project.Name, git.Version, t.String(), f)
			dest := filepath.Join(root, cfg.Package.Output, name)
			if e = packager.Create(files, r.Binary, dest, f); e != nil {
				cleanup()
				return e
			}
			log.Info("success", "artifact packaged", map[string]interface{}{"file": dest, "target": t.String(), "format": f})
		}
		cleanup()
	}
	_, e = hooks.Run(ctx, root, cfg.Hooks.PostPackage, os.Stdout, os.Stderr)
	if e != nil {
		log.Error("package", "package failed", map[string]interface{}{"error": e.Error()})
		return e
	}
	log.Info("success", "package completed", nil)
	return nil
}
func mustOS() string   { return runtime.GOOS }
func mustArch() string { return runtime.GOARCH }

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

func packageVariables(cfg config.Config, projectName, version, commit, branch string, target config.Target) map[string]string {
	vars := map[string]string{
		"project.name": projectName, "project.version": version,
		"git.commit": commit, "git.branch": branch,
		"build.goos": target.OS, "build.goarch": target.Arch, "module.name": projectName, "go.version": runtime.Version(),
		"build.time": time.Now().UTC().Format(time.RFC3339),
	}
	for k, v := range cfg.Package.Variables {
		vars[k] = v
	}
	return vars
}
