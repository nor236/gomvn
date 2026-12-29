package cli

import (
	"time"

	"github.com/nor236/gomvn/internal/buildlog"
	"github.com/nor236/gomvn/internal/release"
	"github.com/spf13/cobra"
)

func verifyCmd() *cobra.Command {
	return &cobra.Command{Use: "verify", Short: "Verify release artifacts against manifest SHA256 values", RunE: func(cmd *cobra.Command, args []string) error {
		start := time.Now()
		cfg, root, err := load()
		if err != nil {
			return err
		}
		buildlog.Info(buildlog.Root, "starting verify",
			buildlog.F("root", root),
			buildlog.F("output", cfg.Package.Output))
		if err = release.Verify(root, cfg.Package.Output); err != nil {
			return err
		}
		buildlog.Info(buildlog.Root, "verify complete",
			buildlog.F("status", "success"),
			buildlog.F("duration", time.Since(start)))
		return nil
	}}
}
