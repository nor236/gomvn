package cli

import (
	"fmt"

	"github.com/nor236/gomvn/internal/config"
)

// packageFormatsForTarget returns the configured formats for target and
// rejects self-extracting "run" packages on unsupported (non Unix-like) targets.
func packageFormatsForTarget(cfg config.Config, target config.Target) ([]string, error) {
	formats := cfg.Package.FormatsForOS(target.OS)
	for _, format := range formats {
		if format == "run" && !config.RunFormatSupportedOS(target.OS) {
			return nil, fmt.Errorf("package format %q is not supported for target %s: only Unix-like targets (linux, darwin, freebsd, ...) are supported", format, target.String())
		}
	}
	return formats, nil
}
