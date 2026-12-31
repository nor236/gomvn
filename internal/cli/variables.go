package cli

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nor236/gomvn/internal/config"
	buildvars "github.com/nor236/gomvn/internal/vars"
)

func activeProfileName() string {
	return normalizeProfileName(profileName)
}

func normalizeProfileName(profile string) string {
	if p := strings.TrimSpace(profile); p != "" {
		return p
	}
	return "dev"
}

func buildPackageVariables(cfg config.Config, projectName, profile, version, commit, branch string, target *config.Target) map[string]string {
	vars := map[string]string{
		"project.name": projectName, "project.version": version,
		"git.commit": commit, "git.branch": branch, "profile.name": normalizeProfileName(profile),
		"module.name": projectName, "go.version": runtime.Version(),
		"build.time": time.Now().UTC().Format(time.RFC3339),
	}
	if target != nil {
		vars["build.goos"] = target.OS
		vars["build.goarch"] = target.Arch
	}
	for k, v := range cfg.Package.Variables {
		vars[k] = v
	}
	return buildvars.Resolve(vars)
}

func basePackageVariables(cfg config.Config, projectName, profile, version, commit, branch string) map[string]string {
	return buildPackageVariables(cfg, projectName, profile, version, commit, branch, nil)
}

func packageVariables(cfg config.Config, projectName, profile, version, commit, branch string, target config.Target) map[string]string {
	return buildPackageVariables(cfg, projectName, profile, version, commit, branch, &target)
}

// expandBaseConfig expands non-target build variables in paths and validates
// the expanded configuration before commands use it.
func expandBaseConfig(cfg *config.Config, profile, version, commit, branch string) error {
	table := basePackageVariables(*cfg, cfg.Project.Name, profile, version, commit, branch)
	main, err := buildvars.Expand(cfg.Project.Main, table, "project.main")
	if err != nil {
		return err
	}
	clean := filepath.Clean(main)
	if filepath.IsAbs(main) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("project.main must be a relative path inside the project: %q", main)
	}
	output, err := buildvars.Expand(cfg.Package.Output, table, "package.output")
	if err != nil {
		return err
	}
	cfg.Project.Main = main
	cfg.Package.Output = output
	return cfg.Validate()
}
