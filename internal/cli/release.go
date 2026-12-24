package cli

import (
	"fmt"
	"github.com/example/gobuild/internal/builder"
	"github.com/example/gobuild/internal/config"
	"github.com/example/gobuild/internal/hooks"
	"github.com/example/gobuild/internal/packager"
	"github.com/example/gobuild/internal/project"
	"github.com/example/gobuild/internal/release"
	"github.com/example/gobuild/internal/vcs"
	"github.com/spf13/cobra"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func releaseCmd() *cobra.Command {
	var snapshot bool
	var version string
	c := &cobra.Command{Use: "release", Short: "Run tests, build, package and generate release metadata", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, root, e := load()
		if e != nil {
			return e
		}
		if cfg.Project.Name == "" {
			cfg.Project.Name = project.DetectName(root)
		}
		if e = project.Validate(root, cfg.Project.Main); e != nil {
			return e
		}
		git := vcs.Detect(root, version, snapshot)
		if git.Dirty && !snapshot {
			return fmt.Errorf("working tree is dirty; use --snapshot for an uncommitted build")
		}
		if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PreRelease, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		if cfg.Test.Enabled {
			t := exec.CommandContext(cmd.Context(), "go", "test", "./...")
			t.Dir = root
			t.Stdout = cmd.OutOrStdout()
			t.Stderr = cmd.ErrOrStderr()
			if e = t.Run(); e != nil {
				return fmt.Errorf("test: %w", e)
			}
		}
		targets := cfg.ResolveTargets()
		if len(cfg.Build.GOOS) == 0 && len(cfg.Build.GOARCH) == 0 {
			targets = []config.Target{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
		}
		if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PreBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		b := builder.Builder{Root: root, Config: cfg, Git: git, Verbose: verbose}
		files, e := packager.Collect(root, cfg.Package.Include, cfg.Package.Exclude)
		if e != nil {
			return e
		}
		type builtTarget struct {
			target config.Target
			binary string
		}
		built := make([]builtTarget, 0, len(targets))
		for _, target := range targets {
			r, err := b.Build(cmd.Context(), target)
			if err != nil {
				return err
			}
			built = append(built, builtTarget{target: target, binary: r.Binary})
		}
		if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PostBuild, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PrePackage, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		m := release.Manifest{Project: cfg.Project.Name, Version: git.Version, Commit: git.Commit, Branch: git.Branch, BuildTime: time.Now().UTC().Format(time.RFC3339)}
		goVersion := exec.Command("go", "version")
		if out, err := goVersion.Output(); err == nil {
			m.GoVersion = string(out)
		}
		for _, item := range built {
			for _, format := range cfg.Package.Formats {
				filename := fmt.Sprintf("%s_%s_%s.%s", cfg.Project.Name, git.Version, item.target.String(), format)
				dest := filepath.Join(root, cfg.Package.Output, filename)
				if e = packager.Create(files, item.binary, dest, format); e != nil {
					return e
				}
				hash, err := release.Hash(dest)
				if err != nil {
					return err
				}
				m.Artifacts = append(m.Artifacts, release.Artifact{Name: filename, OS: item.target.OS, Arch: item.target.Arch, Format: format, SHA256: hash})
				fmt.Fprintln(cmd.OutOrStdout(), "Released", dest)
			}
		}
		if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PostPackage, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		if cfg.Release.Manifest {
			if e = release.Write(root, cfg.Package.Output, m); e != nil {
				return e
			}
		}
		if _, e = hooks.Run(cmd.Context(), root, cfg.Hooks.PostRelease, cmd.OutOrStdout(), cmd.ErrOrStderr()); e != nil {
			return e
		}
		return nil
	}}
	c.Flags().BoolVar(&snapshot, "snapshot", false, "allow dirty tree and mark snapshot version")
	c.Flags().StringVar(&version, "version", "", "version override")
	return c
}
func _unused(c config.Config, root string) error { _, _ = os.Stat(root); return nil }
