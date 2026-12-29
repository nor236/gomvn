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
		log := commandLogger(cmd.OutOrStdout(), cmd.ErrOrStderr())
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
		modules, err := workspaceModules(root, allModules)
		if err != nil {
			return err
		}
		log.Info("release", "starting release pipeline", map[string]interface{}{"project": cfg.Project.Name, "version": git.Version, "profile": profileName, "modules": len(modules)})
		for _, module := range modules {
			if err = project.Validate(module.Dir, cfg.Project.Main); err != nil {
				return fmt.Errorf("validate module %s: %w", module.Path, err)
			}
		}
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PreRelease, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		if cfg.Test.Enabled {
			log.Section("Tests")
			if err = testWorkspace(cmd.Context(), modules, cfg, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
				log.Error("test", "release tests failed", map[string]interface{}{"error": err.Error()})
				return err
			}
			log.Info("success", "tests completed", nil)
		} else {
			log.Warn("test", "tests are disabled; skipping", nil)
		}
		log.Section("Build")
		targets := cfg.ResolveTargets()
		if len(cfg.Build.GOOS) == 0 && len(cfg.Build.GOARCH) == 0 {
			targets = []config.Target{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
		}
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PreBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		built, err := buildWorkspace(cmd.Context(), cfg, modules, targets, git.Version, snapshot)
		if err != nil {
			return err
		}
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PostBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PrePackage, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		log.Section("Package")
		paths, err := packageWorkspace(root, cfg, modules, built, git.Version)
		if err != nil {
			return err
		}
		m := release.Manifest{Project: cfg.Project.Name, Version: git.Version, Commit: git.Commit, Branch: git.Branch, BuildTime: time.Now().UTC().Format(time.RFC3339)}
		if out, e := exec.CommandContext(cmd.Context(), "go", "version").Output(); e == nil {
			m.GoVersion = string(out)
		}
		for i, path := range paths {
			hash, e := release.Hash(path)
			if e != nil {
				return e
			}
			name := filepath.Base(path)
			item := built[i/len(cfg.Package.Formats)]
			m.Artifacts = append(m.Artifacts, release.Artifact{Name: name, Module: item.Module, OS: item.Target.OS, Arch: item.Target.Arch, Format: cfg.Package.Formats[i%len(cfg.Package.Formats)], SHA256: hash})
			log.Info("release", "artifact prepared", map[string]interface{}{"file": path, "module": item.Module, "sha256": hash})
		}
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PostPackage, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		if cfg.Release.Manifest {
			if err = release.Write(root, cfg.Package.Output, m); err != nil {
				return err
			}
		}
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PostRelease, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		log.Info("success", "release completed", map[string]interface{}{"artifacts": len(paths), "duration": time.Since(started).Round(time.Millisecond).String()})
		return nil
	}}
	c.Flags().BoolVar(&snapshot, "snapshot", false, "allow dirty tree and mark snapshot version")
	c.Flags().StringVar(&version, "version", "", "version override")
	c.Flags().BoolVar(&allModules, "all-modules", false, "release every main module in go.work")
	return c
}
