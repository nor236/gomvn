package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nor236/gomvn/internal/archivename"
	"github.com/nor236/gomvn/internal/builder"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/hooks"
	"github.com/nor236/gomvn/internal/lifecycle"
	"github.com/nor236/gomvn/internal/logging"
	"github.com/nor236/gomvn/internal/packager"
	"github.com/nor236/gomvn/internal/project"
	"github.com/nor236/gomvn/internal/vcs"
	"github.com/spf13/cobra"
)

func buildCmd() *cobra.Command {
	var all, allModules bool
	var targetOS, targetArch, version, reportPath string
	c := &cobra.Command{Use: "build", Short: "Build the Go project", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Build")
		start := time.Now()
		cfg, root, e := load()
		if e != nil {
			return e
		}
		if cfg.Project.Name == "" {
			cfg.Project.Name = project.DetectName(root)
		}
		git := vcs.Detect(root, version, false)
		if e = expandBaseConfig(&cfg, activeProfileName(), git.Version, git.Commit, git.Branch); e != nil {
			return e
		}
		hookVars := basePackageVariables(cfg, cfg.Project.Name, activeProfileName(), git.Version, git.Commit, git.Branch)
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
		startFields := map[string]interface{}{
			"project": cfg.Project.Name,
			"root":    root,
			"targets": len(targets),
		}
		if profileName != "" {
			startFields["profile"] = profileName
		}
		if allModules {
			startFields["all_modules"] = true
		}
		log.Info("build", "starting", startFields)
		stage := log.WithIndent(1)
		detail := log.WithIndent(2)
		if len(cfg.Hooks.PreBuild) > 0 {
			stage.Info("build", "running pre-build hooks", nil)
			if _, e = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PreBuild, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); e != nil {
				return e
			}
		}
		if allModules {
			modules, err := project.Modules(root)
			if err != nil {
				return err
			}
			stage.Info("build", "building workspace modules", map[string]interface{}{"modules": len(modules)})
			var failures []string
			for _, module := range modules {
				moduleType, typeErr := project.DetectType(module.Dir, cfg.Project.Main)
				if typeErr != nil {
					return typeErr
				}
				if moduleType == "library" {
					detail.Info("build", "skipping library module", map[string]interface{}{"module": moduleLabel(module)})
					continue
				}
				moduleCfg := cfg
				moduleCfg.Project.Name = moduleSlug(module)
				if moduleCfg.Project.Main == "" {
					moduleCfg.Project.Main = "."
				}
				detail.Info("build", "building module", map[string]interface{}{
					"module":  moduleLabel(module),
					"targets": len(targets),
				})
				moduleGit := vcs.Detect(module.Dir, version, false)
				b := builder.Builder{
					Root: module.Dir, Config: moduleCfg, Git: moduleGit, Verbose: verbose, Log: detail.WithIndent(1),
					Vars: func(t config.Target) map[string]string {
						return packageVariables(moduleCfg, moduleCfg.Project.Name, activeProfileName(), moduleGit.Version, moduleGit.Commit, moduleGit.Branch, t)
					},
				}
				for _, target := range targets {
					if _, err := b.Build(cmd.Context(), target); err != nil {
						failures = append(failures, moduleLabel(module)+"/"+target.String()+": "+err.Error())
						break
					}
				}
			}
			if len(failures) > 0 {
				return fmt.Errorf("workspace build failures: %s", strings.Join(failures, "; "))
			}
			if len(cfg.Hooks.PostBuild) > 0 {
				stage.Info("build", "running post-build hooks", nil)
				if _, e = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PostBuild, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); e != nil {
					return e
				}
			}
			log.Info("build", "complete", map[string]interface{}{
				"status":             "success",
				"modules":            len(modules),
				"targets_per_module": len(targets),
				"duration":           time.Since(start),
			})
			return nil
		}
		b := builder.Builder{
			Root: root, Config: cfg, Git: git, Verbose: verbose, Log: detail,
			Vars: func(t config.Target) map[string]string {
				return packageVariables(cfg, cfg.Project.Name, activeProfileName(), git.Version, git.Commit, git.Branch, t)
			},
		}
		stage.Info("build", "building targets", map[string]interface{}{
			"targets":  len(targets),
			"parallel": cfg.Build.Parallel,
		})
		results, runErr := lifecycle.RunTargets(cmd.Context(), targets, cfg.Build.Parallel, func(ctx context.Context, target config.Target) (string, error) {
			result, err := b.Build(ctx, target)
			return result.Binary, err
		})
		if runErr == nil && len(cfg.Hooks.PostBuild) > 0 {
			stage.Info("build", "running post-build hooks", nil)
			if _, e = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PostBuild, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); e != nil {
				return e
			}
		}
		if reportPath != "" {
			if err := writeBuildReport(root, reportPath, results); err != nil {
				return err
			}
			stage.Info("build", "report written", map[string]interface{}{"path": reportPath})
		}
		if runErr != nil {
			return runErr
		}
		log.Info("build", "complete", map[string]interface{}{
			"status":   "success",
			"targets":  len(results),
			"duration": time.Since(start),
		})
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
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Test")
		start := time.Now()
		cfg, root, e := load()
		if e != nil {
			return e
		}
		if !cfg.Test.Enabled && !cmd.Flags().Changed("force") {
			return fmt.Errorf("tests disabled in configuration")
		}
		useRace := race || cfg.Test.Race
		useCoverage := coverage || cfg.Test.Coverage
		a := []string{"test", "./..."}
		if useRace {
			a = append(a, "-race")
		}
		if useCoverage {
			a = append(a, "-coverprofile=coverage.out")
		}
		stage := log.WithIndent(1)
		if allModules {
			modules, err := project.Modules(root)
			if err != nil {
				return err
			}
			log.Info("test", "starting", map[string]interface{}{
				"project":  cfg.Project.Name,
				"root":     root,
				"modules":  len(modules),
				"race":     useRace,
				"coverage": useCoverage,
			})
			stage.Info("test", "testing workspace modules", map[string]interface{}{"modules": len(modules)})
			testCfg := cfg
			testCfg.Test.Race = useRace
			testCfg.Test.Coverage = useCoverage
			if e = testWorkspace(cmd.Context(), modules, testCfg, cmd.OutOrStdout(), cmd.ErrOrStderr(), stage.WithIndent(1)); e != nil {
				return e
			}
			log.Info("test", "complete", map[string]interface{}{
				"status":   "success",
				"modules":  len(modules),
				"duration": time.Since(start),
			})
			return nil
		}
		log.Info("test", "starting", map[string]interface{}{
			"project":  cfg.Project.Name,
			"root":     root,
			"race":     useRace,
			"coverage": useCoverage,
		})
		x := exec.CommandContext(cmd.Context(), "go", a...)
		x.Dir = root
		x.Stdout = cmd.OutOrStdout()
		x.Stderr = cmd.ErrOrStderr()
		started := time.Now()
		stage.Info("test", "running go test", map[string]interface{}{
			"directory": root,
			"race":      useRace,
			"coverage":  useCoverage,
		})
		err := x.Run()
		if err != nil {
			stage.Error("test", "tests failed", map[string]interface{}{
				"root":     root,
				"duration": time.Since(started),
				"error":    err.Error(),
			})
			return err
		}
		stage.Info("test", "tests passed", map[string]interface{}{
			"root":     root,
			"duration": time.Since(started),
		})
		log.Info("test", "complete", map[string]interface{}{
			"status":   "success",
			"duration": time.Since(start),
		})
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
	c := &cobra.Command{Use: "package", Short: "Build and package configured targets", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		return runPackage(cmd.Context(), false, "", allModules, log, cmd.OutOrStdout(), cmd.ErrOrStderr())
	}}
	c.Flags().BoolVar(&allModules, "all-modules", false, "package every main module in go.work")
	return c
}
func runPackage(ctx context.Context, snapshot bool, override string, allModules bool, log *logging.Logger, out, errOut io.Writer) error {
	log.Section("Package")
	start := time.Now()
	cfg, root, e := load()
	if e != nil {
		return e
	}
	if cfg.Project.Name == "" {
		cfg.Project.Name = project.DetectName(root)
	}
	git := vcs.Detect(root, override, snapshot)
	if e = expandBaseConfig(&cfg, activeProfileName(), git.Version, git.Commit, git.Branch); e != nil {
		return e
	}
	hookVars := basePackageVariables(cfg, cfg.Project.Name, activeProfileName(), git.Version, git.Commit, git.Branch)
	if !allModules {
		if e = project.Validate(root, cfg.Project.Main); e != nil {
			return e
		}
	}
	targets := cfg.ResolveTargets()
	if len(cfg.Build.GOOS) == 0 && len(cfg.Build.GOARCH) == 0 {
		targets = []config.Target{{OS: mustOS(), Arch: mustArch()}}
	}
	startFields := map[string]interface{}{
		"project": cfg.Project.Name,
		"root":    root,
		"version": git.Version,
		"targets": len(targets),
		"formats": len(cfg.Package.Formats.Default),
	}
	if profileName != "" {
		startFields["profile"] = profileName
	}
	if allModules {
		startFields["all_modules"] = true
	}
	log.Info("package", "starting", startFields)
	stage := log.WithIndent(1)
	detail := log.WithIndent(2)
	if len(cfg.Hooks.PreBuild) > 0 {
		stage.Info("package", "running pre-build hooks", nil)
		if _, e = hooks.RunLoggedWithVars(ctx, root, cfg.Hooks.PreBuild, hookVars, out, errOut, detail); e != nil {
			return e
		}
	}
	if allModules {
		modules, err := project.Modules(root)
		if err != nil {
			return err
		}
		stage.Info("package", "building workspace modules", map[string]interface{}{"modules": len(modules)})
		built, err := buildWorkspace(ctx, cfg, modules, targets, git.Version, snapshot, detail)
		if err != nil {
			return err
		}
		if len(cfg.Hooks.PostBuild) > 0 {
			stage.Info("package", "running post-build hooks", nil)
			if _, err = hooks.RunLoggedWithVars(ctx, root, cfg.Hooks.PostBuild, hookVars, out, errOut, detail); err != nil {
				return err
			}
		}
		if len(cfg.Hooks.PrePackage) > 0 {
			stage.Info("package", "running pre-package hooks", nil)
			if _, err = hooks.RunLoggedWithVars(ctx, root, cfg.Hooks.PrePackage, hookVars, out, errOut, detail); err != nil {
				return err
			}
		}
		stage.Info("package", "packaging workspace artifacts", nil)
		packaged, err := packageWorkspace(root, cfg, modules, built, git.Version, detail)
		if err != nil {
			return err
		}
		if len(cfg.Hooks.PostPackage) > 0 {
			stage.Info("package", "running post-package hooks", nil)
			if _, err = hooks.RunLoggedWithVars(ctx, root, cfg.Hooks.PostPackage, hookVars, out, errOut, detail); err != nil {
				return err
			}
		}
		log.Info("package", "complete", map[string]interface{}{
			"status":    "success",
			"modules":   len(modules),
			"artifacts": len(packaged),
			"duration":  time.Since(start),
		})
		return nil
	}
	b := builder.Builder{
		Root: root, Config: cfg, Git: git, Verbose: verbose, Log: detail,
		Vars: func(t config.Target) map[string]string {
			return packageVariables(cfg, cfg.Project.Name, activeProfileName(), git.Version, git.Commit, git.Branch, t)
		},
	}
	stage.Info("package", "building targets", map[string]interface{}{"targets": len(targets)})
	type builtTarget struct {
		target config.Target
		result builder.Result
	}
	buildResults := make([]builtTarget, 0, len(targets))
	for _, t := range targets {
		r, e := b.Build(ctx, t)
		if e != nil {
			return e
		}
		buildResults = append(buildResults, builtTarget{target: t, result: r})
	}
	if len(cfg.Hooks.PostBuild) > 0 {
		stage.Info("package", "running post-build hooks", nil)
		if _, e = hooks.RunLoggedWithVars(ctx, root, cfg.Hooks.PostBuild, hookVars, out, errOut, detail); e != nil {
			return e
		}
	}
	if len(cfg.Hooks.PrePackage) > 0 {
		stage.Info("package", "running pre-package hooks", nil)
		if _, e = hooks.RunLoggedWithVars(ctx, root, cfg.Hooks.PrePackage, hookVars, out, errOut, detail); e != nil {
			return e
		}
	}
	stage.Info("package", "packaging targets", map[string]interface{}{"targets": len(buildResults)})
	namer := archivename.New(cfg.Package.NameTemplate)
	modulePath := project.ModulePath(root)
	if modulePath == "" {
		modulePath = cfg.Project.Name
	}
	artifacts := 0
	for _, built := range buildResults {
		t := built.target
		r := built.result
		formats, formatErr := packageFormatsForTarget(cfg, t)
		if formatErr != nil {
			return formatErr
		}
		vars := packageVariables(cfg, cfg.Project.Name, activeProfileName(), git.Version, git.Commit, git.Branch, t)
		files, cleanup, prepErr := packager.PrepareResources(root, cfg.Package, vars, detail)
		if prepErr != nil {
			return prepErr
		}
		nameData := archivename.Data{
			ProjectName: cfg.Project.Name,
			Module:      cfg.Project.Name,
			ModuleSlug:  cfg.Project.Name,
			ModulePath:  modulePath,
			Version:     git.Version,
			Os:          t.OS,
			OS:          t.OS,
			Arch:        t.Arch,
			Commit:      git.Commit,
			Branch:      git.Branch,
			GoVersion:   runtime.Version(),
			BuildTime:   vars["build.time"],
			Profile:     vars["profile.name"],
			Vars:        vars,
		}
		defaultBase := fmt.Sprintf("%s_%s_%s", cfg.Project.Name, git.Version, t.String())
		for _, f := range formats {
			nameData.Format = f
			name, nameErr := namer.Render(nameData, defaultBase)
			if nameErr != nil {
				cleanup()
				return nameErr
			}
			dest := filepath.Join(root, cfg.Package.Output, name)
			if e = packager.Create(files, r.Binary, dest, f); e != nil {
				cleanup()
				detail.Error("package", "archive failed", map[string]interface{}{
					"target": t.String(),
					"format": f,
					"path":   dest,
					"error":  e.Error(),
				})
				return e
			}
			artifacts++
			detail.Info("package", "created archive", map[string]interface{}{
				"target": t.String(),
				"format": f,
				"path":   dest,
			})
		}
		cleanup()
	}
	if len(cfg.Hooks.PostPackage) > 0 {
		stage.Info("package", "running post-package hooks", nil)
		if _, e = hooks.RunLoggedWithVars(ctx, root, cfg.Hooks.PostPackage, hookVars, out, errOut, detail); e != nil {
			return e
		}
	}
	log.Info("package", "complete", map[string]interface{}{
		"status":    "success",
		"targets":   len(targets),
		"artifacts": artifacts,
		"duration":  time.Since(start),
	})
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
