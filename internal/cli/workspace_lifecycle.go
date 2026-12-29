package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/nor236/gomvn/internal/builder"
	"github.com/nor236/gomvn/internal/buildlog"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/packager"
	"github.com/nor236/gomvn/internal/project"
	"github.com/nor236/gomvn/internal/vcs"
)

type workspaceArtifact struct {
	Module string
	Target config.Target
	Binary string
}

func workspaceModules(root string, allModules bool) ([]project.Module, error) {
	if !allModules {
		return []project.Module{{Path: "", Dir: root, Main: true}}, nil
	}
	return project.Modules(root)
}

func moduleName(m project.Module) string {
	if m.Path == "" {
		return "."
	}
	return m.Path
}

func moduleSlug(m project.Module) string {
	name := strings.Trim(strings.ReplaceAll(m.Path, "/", "-"), "-")
	if name == "" {
		name = filepath.Base(m.Dir)
	}
	name = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, name)
	if name == "" || name == "." {
		name = "module"
	}
	sum := sha256.Sum256([]byte(m.Path + "\x00" + m.Dir))
	return name + "-" + hex.EncodeToString(sum[:3])
}

func buildWorkspace(ctx context.Context, cfg config.Config, modules []project.Module, targets []config.Target, version string, snapshot bool) ([]workspaceArtifact, error) {
	var artifacts []workspaceArtifact
	for _, module := range modules {
		moduleType, typeErr := project.DetectType(module.Dir, cfg.Project.Main)
		if typeErr != nil {
			return nil, typeErr
		}
		if moduleType == "library" {
			buildlog.Info(buildlog.Stage, "skipping module",
				buildlog.F("module", moduleName(module)),
				buildlog.F("reason", "library"))
			continue
		}
		moduleCfg := cfg
		moduleCfg.Project.Name = moduleSlug(module)
		if moduleCfg.Project.Main == "" {
			moduleCfg.Project.Main = "."
		}
		git := vcs.Detect(module.Dir, version, snapshot)
		b := builder.Builder{Root: module.Dir, Config: moduleCfg, Git: git, Verbose: verbose}
		for _, target := range targets {
			r, err := b.Build(ctx, target)
			if err != nil {
				buildlog.Error(buildlog.Stage, "module build failed",
					buildlog.F("module", moduleName(module)),
					buildlog.F("target", target.String()),
					buildlog.F("error", err))
				return nil, fmt.Errorf("build module %s for %s: %w", moduleName(module), target.String(), err)
			}
			artifacts = append(artifacts, workspaceArtifact{Module: moduleSlug(module), Target: target, Binary: r.Binary})
		}
	}
	return artifacts, nil
}

func testWorkspace(ctx context.Context, modules []project.Module, cfg config.Config, out, errOut io.Writer) error {
	args := []string{"test", "./..."}
	if cfg.Test.Race {
		args = append(args, "-race")
	}
	if cfg.Test.Coverage {
		args = append(args, "-coverprofile=coverage.out")
	}
	for _, module := range modules {
		buildlog.Info(buildlog.Stage, "testing module",
			buildlog.F("module", moduleName(module)),
			buildlog.F("dir", module.Dir))
		start := time.Now()
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir, cmd.Stdout, cmd.Stderr = module.Dir, out, errOut
		if err := cmd.Run(); err != nil {
			buildlog.Error(buildlog.Detail, "tests failed",
				buildlog.F("module", moduleName(module)),
				buildlog.F("duration", time.Since(start)),
				buildlog.F("error", err))
			return fmt.Errorf("test module %s: %w", moduleName(module), err)
		}
		buildlog.Info(buildlog.Detail, "tests passed",
			buildlog.F("module", moduleName(module)),
			buildlog.F("duration", time.Since(start)))
	}
	return nil
}

func packageWorkspace(root string, cfg config.Config, modules []project.Module, built []workspaceArtifact, version string) ([]string, error) {
	var paths []string
	moduleBySlug := make(map[string]project.Module, len(modules))
	for _, m := range modules {
		moduleBySlug[moduleSlug(m)] = m
	}
	for _, item := range built {
		m := moduleBySlug[item.Module]
		files, err := packager.Collect(m.Dir, cfg.Package.Include, cfg.Package.Exclude)
		if err != nil {
			return nil, fmt.Errorf("collect module %s: %w", m.Path, err)
		}
		for _, format := range cfg.Package.Formats {
			filename := item.Module + "_" + version + "_" + item.Target.String() + "." + format
			dest := filepath.Join(root, cfg.Package.Output, filename)
			if err := packager.Create(files, item.Binary, dest, format); err != nil {
				buildlog.Error(buildlog.Stage, "archive failed",
					buildlog.F("module", item.Module),
					buildlog.F("format", format),
					buildlog.F("path", dest),
					buildlog.F("error", err))
				return nil, err
			}
			buildlog.Info(buildlog.Stage, "created archive",
				buildlog.F("module", item.Module),
				buildlog.F("format", format),
				buildlog.F("path", dest))
			paths = append(paths, dest)
		}
	}
	return paths, nil
}
