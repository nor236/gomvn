package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/hooks"
	"github.com/nor236/gomvn/internal/project"
	"github.com/nor236/gomvn/internal/release"
	"github.com/nor236/gomvn/internal/vcs"
	"github.com/spf13/cobra"
)

func releaseCmd() *cobra.Command {
	var snapshot, allModules bool
	var version string
	c := &cobra.Command{Use: "release", Short: "Run tests, build, package and generate release metadata", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Release")
		started := time.Now()
		cfg, root, err := load()
		if err != nil {
			return err
		}
		if cfg.Project.Name == "" {
			cfg.Project.Name = project.DetectName(root)
		}
		git := vcs.Detect(root, version, snapshot)
		if git.Dirty && !snapshot {
			return fmt.Errorf("working tree is dirty; use --snapshot for an uncommitted build")
		}
		if err = expandBaseConfig(&cfg, activeProfileName(), git.Version, git.Commit, git.Branch); err != nil {
			return err
		}
		hookVars := basePackageVariables(cfg, cfg.Project.Name, activeProfileName(), git.Version, git.Commit, git.Branch)
		modules, err := workspaceModules(root, allModules)
		if err != nil {
			return err
		}
		startFields := map[string]interface{}{
			"project":  cfg.Project.Name,
			"root":     root,
			"version":  git.Version,
			"modules":  len(modules),
			"snapshot": snapshot,
		}
		if profileName != "" {
			startFields["profile"] = profileName
		}
		log.Info("release", "starting", startFields)
		stage := log.WithIndent(1)
		detail := log.WithIndent(2)
		for _, module := range modules {
			if err = project.Validate(module.Dir, cfg.Project.Main); err != nil {
				return fmt.Errorf("validate module %s: %w", module.Path, err)
			}
		}
		if len(cfg.Hooks.PreRelease) > 0 {
			stage.Info("release", "running pre-release hooks", nil)
			if _, err = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PreRelease, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); err != nil {
				return err
			}
		}
		if cfg.Test.Enabled {
			stage.Info("release", "running tests", nil)
			if err = testWorkspace(cmd.Context(), modules, cfg, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); err != nil {
				return err
			}
		} else {
			stage.Warn("release", "skipping tests", map[string]interface{}{"reason": "disabled"})
		}
		targets := cfg.ResolveTargets()
		if len(cfg.Build.GOOS) == 0 && len(cfg.Build.GOARCH) == 0 {
			targets = []config.Target{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
		}
		if len(cfg.Hooks.PreBuild) > 0 {
			stage.Info("release", "running pre-build hooks", nil)
			if _, err = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PreBuild, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); err != nil {
				return err
			}
		}
		stage.Info("release", "building", map[string]interface{}{"targets": len(targets)})
		built, err := buildWorkspace(cmd.Context(), cfg, modules, targets, git.Version, snapshot, detail)
		if err != nil {
			return err
		}
		if len(cfg.Hooks.PostBuild) > 0 {
			stage.Info("release", "running post-build hooks", nil)
			if _, err = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PostBuild, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); err != nil {
				return err
			}
		}
		if len(cfg.Hooks.PrePackage) > 0 {
			stage.Info("release", "running pre-package hooks", nil)
			if _, err = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PrePackage, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); err != nil {
				return err
			}
		}
		stage.Info("release", "packaging", nil)
		packaged, err := packageWorkspace(root, cfg, modules, built, git.Version, detail)
		if err != nil {
			return err
		}
		m := release.Manifest{Project: cfg.Project.Name, Version: git.Version, Commit: git.Commit, Branch: git.Branch, BuildTime: time.Now().UTC().Format(time.RFC3339)}
		if out, e := exec.CommandContext(cmd.Context(), "go", "version").Output(); e == nil {
			m.GoVersion = string(out)
		}
		for _, item := range packaged {
			hash, e := release.Hash(item.Path)
			if e != nil {
				return e
			}
			name := filepath.Base(item.Path)
			m.Artifacts = append(m.Artifacts, release.Artifact{Name: name, Module: item.Module, OS: item.OS, Arch: item.Arch, Format: item.Format, SHA256: hash})
			detail.Info("release", "artifact prepared", map[string]interface{}{
				"file":   item.Path,
				"module": item.Module,
				"sha256": hash,
			})
		}
		if len(cfg.Hooks.PostPackage) > 0 {
			stage.Info("release", "running post-package hooks", nil)
			if _, err = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PostPackage, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); err != nil {
				return err
			}
		}
		if cfg.Release.Manifest {
			stage.Info("release", "writing manifest", nil)
			if err = release.Write(root, cfg.Package.Output, m); err != nil {
				return err
			}
			stage.Info("release", "manifest written", map[string]interface{}{
				"path":      filepath.Join(root, cfg.Package.Output, "manifest.json"),
				"artifacts": len(m.Artifacts),
			})
		}
		if len(cfg.Hooks.PostRelease) > 0 {
			stage.Info("release", "running post-release hooks", nil)
			if _, err = hooks.RunLoggedWithVars(cmd.Context(), root, cfg.Hooks.PostRelease, hookVars, cmd.OutOrStdout(), cmd.ErrOrStderr(), detail); err != nil {
				return err
			}
		}
		log.Info("release", "complete", map[string]interface{}{
			"status":    "success",
			"artifacts": len(packaged),
			"duration":  time.Since(started),
		})
		return nil
	}}
	c.Flags().BoolVar(&snapshot, "snapshot", false, "allow dirty tree and mark snapshot version")
	c.Flags().StringVar(&version, "version", "", "version override")
	c.Flags().BoolVar(&allModules, "all-modules", false, "release every main module in go.work")
	return c
}
