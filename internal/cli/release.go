package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/nor236/gomvn/internal/buildlog"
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
		start := time.Now()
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
		for _, module := range modules {
			if err = project.Validate(module.Dir, cfg.Project.Main); err != nil {
				return fmt.Errorf("validate module %s: %w", moduleName(module), err)
			}
		}
		buildlog.Info(buildlog.Root, "starting release",
			buildlog.F("project", cfg.Project.Name),
			buildlog.F("root", root),
			buildlog.F("version", git.Version),
			buildlog.F("modules", len(modules)),
			buildlog.F("snapshot", snapshot))
		buildlog.Info(buildlog.Stage, "running pre-release hooks")
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PreRelease, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		if cfg.Test.Enabled {
			buildlog.Info(buildlog.Stage, "running tests")
			if err = testWorkspace(cmd.Context(), modules, cfg, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
				return err
			}
		}
		targets := cfg.ResolveTargets()
		if len(cfg.Build.GOOS) == 0 && len(cfg.Build.GOARCH) == 0 {
			targets = []config.Target{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
		}
		buildlog.Info(buildlog.Stage, "running pre-build hooks")
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PreBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		buildlog.Info(buildlog.Stage, "building release modules")
		built, err := buildWorkspace(cmd.Context(), cfg, modules, targets, git.Version, snapshot)
		if err != nil {
			return err
		}
		buildlog.Info(buildlog.Stage, "running post-build hooks")
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PostBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		buildlog.Info(buildlog.Stage, "running pre-package hooks")
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PrePackage, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		buildlog.Info(buildlog.Stage, "packaging release artifacts")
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
			format := cfg.Package.Formats[i%len(cfg.Package.Formats)]
			m.Artifacts = append(m.Artifacts, release.Artifact{Name: name, Module: item.Module, OS: item.Target.OS, Arch: item.Target.Arch, Format: format, SHA256: hash})
			buildlog.Info(buildlog.Stage, "release artifact",
				buildlog.F("module", item.Module),
				buildlog.F("target", item.Target.String()),
				buildlog.F("format", format),
				buildlog.F("path", path),
				buildlog.F("sha256", hash))
		}
		buildlog.Info(buildlog.Stage, "running post-package hooks")
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PostPackage, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		if cfg.Release.Manifest {
			buildlog.Info(buildlog.Stage, "writing release manifest")
			if err = release.Write(root, cfg.Package.Output, m); err != nil {
				return err
			}
			buildlog.Info(buildlog.Stage, "wrote release manifest",
				buildlog.F("path", filepath.Join(root, cfg.Package.Output, "manifest.json")),
				buildlog.F("artifacts", len(m.Artifacts)))
		}
		buildlog.Info(buildlog.Stage, "running post-release hooks")
		if _, err = hooks.Run(cmd.Context(), root, cfg.Hooks.PostRelease, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
			return err
		}
		buildlog.Info(buildlog.Root, "release complete",
			buildlog.F("status", "success"),
			buildlog.F("artifacts", len(paths)),
			buildlog.F("duration", time.Since(start)))
		return nil
	}}
	c.Flags().BoolVar(&snapshot, "snapshot", false, "allow dirty tree and mark snapshot version")
	c.Flags().StringVar(&version, "version", "", "version override")
	c.Flags().BoolVar(&allModules, "all-modules", false, "release every main module in go.work")
	return c
}
