package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nor236/gomvn/internal/archivename"
	"github.com/nor236/gomvn/internal/builder"
	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/logging"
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

func moduleLabel(m project.Module) string {
	if m.Path != "" {
		return m.Path
	}
	if name := filepath.Base(m.Dir); name != "" && name != "." {
		return name
	}
	return m.Dir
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

func buildWorkspace(ctx context.Context, cfg config.Config, modules []project.Module, targets []config.Target, version string, snapshot bool, log *logging.Logger) ([]workspaceArtifact, error) {
	var artifacts []workspaceArtifact
	for _, module := range modules {
		moduleType, typeErr := project.DetectType(module.Dir, cfg.Project.Main)
		if typeErr != nil {
			return nil, typeErr
		}
		if moduleType == "library" {
			if log != nil {
				log.Info("build", "skipping library module", map[string]interface{}{"module": moduleLabel(module)})
			}
			continue
		}
		moduleCfg := cfg
		moduleCfg.Project.Name = moduleSlug(module)
		if moduleCfg.Project.Main == "" {
			moduleCfg.Project.Main = "."
		}
		git := vcs.Detect(module.Dir, version, snapshot)
		targetLog := log
		if module.Path != "" {
			if log != nil {
				log.Info("build", "building module", map[string]interface{}{
					"module":  module.Path,
					"targets": len(targets),
				})
			}
			targetLog = log.WithIndent(1)
		}
		b := builder.Builder{
			Root: module.Dir, Config: moduleCfg, Git: git, Verbose: verbose, Log: targetLog,
			Vars: func(t config.Target) map[string]string {
				return packageVariables(moduleCfg, moduleCfg.Project.Name, activeProfileName(), version, git.Commit, git.Branch, t)
			},
		}
		for _, target := range targets {
			r, err := b.Build(ctx, target)
			if err != nil {
				return nil, fmt.Errorf("build module %s for %s: %w", module.Path, target.String(), err)
			}
			artifacts = append(artifacts, workspaceArtifact{Module: moduleSlug(module), Target: target, Binary: r.Binary})
		}
	}
	return artifacts, nil
}

func testWorkspace(ctx context.Context, modules []project.Module, cfg config.Config, out, errOut io.Writer, log *logging.Logger) error {
	args := []string{"test", "./..."}
	if cfg.Test.Race {
		args = append(args, "-race")
	}
	if cfg.Test.Coverage {
		args = append(args, "-coverprofile=coverage.out")
	}
	for _, module := range modules {
		if log != nil {
			log.Info("test", "testing module", map[string]interface{}{
				"module": moduleLabel(module),
				"dir":    module.Dir,
			})
		}
		start := time.Now()
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir, cmd.Stdout, cmd.Stderr = module.Dir, out, errOut
		if err := cmd.Run(); err != nil {
			if log != nil {
				log.Error("test", "tests failed", map[string]interface{}{
					"module":   moduleLabel(module),
					"duration": time.Since(start),
					"error":    err.Error(),
				})
			}
			return fmt.Errorf("test module %s: %w", module.Path, err)
		}
		if log != nil {
			log.Info("test", "tests passed", map[string]interface{}{
				"module":   moduleLabel(module),
				"duration": time.Since(start),
			})
		}
	}
	return nil
}

type packagedArtifact struct {
	Path   string
	Module string
	OS     string
	Arch   string
	Format string
}

func packageWorkspace(root string, cfg config.Config, modules []project.Module, built []workspaceArtifact, version string, log *logging.Logger) ([]packagedArtifact, error) {
	var artifacts []packagedArtifact
	moduleBySlug := make(map[string]project.Module, len(modules))
	for _, m := range modules {
		moduleBySlug[moduleSlug(m)] = m
	}
	namer := archivename.New(cfg.Package.NameTemplate)
	for _, item := range built {
		formats, formatErr := packageFormatsForTarget(cfg, item.Target)
		if formatErr != nil {
			return nil, fmt.Errorf("module %s: %w", item.Module, formatErr)
		}
		m := moduleBySlug[item.Module]
		moduleGit := vcs.Detect(m.Dir, version, false)
		vars := packageVariables(cfg, item.Module, activeProfileName(), version, moduleGit.Commit, moduleGit.Branch, item.Target)
		files, cleanup, err := packager.PrepareResources(m.Dir, cfg.Package, vars, log)
		if err != nil {
			return nil, fmt.Errorf("prepare resources for module %s: %w", m.Path, err)
		}
		modulePath := m.Path
		if modulePath == "" {
			modulePath = project.ModulePath(m.Dir)
		}
		nameData := archivename.Data{
			ProjectName: cfg.Project.Name,
			Module:      item.Module,
			ModuleSlug:  item.Module,
			ModulePath:  modulePath,
			Version:     version,
			Os:          item.Target.OS,
			OS:          item.Target.OS,
			Arch:        item.Target.Arch,
			Commit:      moduleGit.Commit,
			Branch:      moduleGit.Branch,
			GoVersion:   runtime.Version(),
			BuildTime:   vars["build.time"],
			Profile:     vars["profile.name"],
			Vars:        vars,
		}
		defaultBase := item.Module + "_" + version + "_" + item.Target.String()
		for _, format := range formats {
			nameData.Format = format
			filename, nameErr := namer.Render(nameData, defaultBase)
			if nameErr != nil {
				cleanup()
				return nil, nameErr
			}
			dest := filepath.Join(root, cfg.Package.Output, filename)
			if err := packager.Create(files, item.Binary, dest, format); err != nil {
				cleanup()
				if log != nil {
					log.Error("package", "archive failed", map[string]interface{}{
						"module": item.Module,
						"target": item.Target.String(),
						"format": format,
						"path":   dest,
						"error":  err.Error(),
					})
				}
				return nil, err
			}
			artifacts = append(artifacts, packagedArtifact{
				Path:   dest,
				Module: item.Module,
				OS:     item.Target.OS,
				Arch:   item.Target.Arch,
				Format: format,
			})
			if log != nil {
				log.Info("package", "created archive", map[string]interface{}{
					"module": item.Module,
					"target": item.Target.String(),
					"format": format,
					"path":   dest,
				})
			}
		}
		cleanup()
	}
	return artifacts, nil
}
