package cli

import (
	"time"

	"github.com/nor236/gomvn/internal/release"
	"github.com/nor236/gomvn/internal/vcs"
	"github.com/spf13/cobra"
)

func verifyCmd() *cobra.Command {
	return &cobra.Command{Use: "verify", Short: "Verify release artifacts against manifest SHA256 values", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Verify")
		start := time.Now()
		cfg, root, err := load()
		if err != nil {
			return err
		}
		git := vcs.Detect(root, "", false)
		if err = expandBaseConfig(&cfg, activeProfileName(), git.Version, git.Commit, git.Branch); err != nil {
			return err
		}
		log.Info("verify", "starting", map[string]interface{}{
			"root":   root,
			"output": cfg.Package.Output,
		})
		if err = release.Verify(root, cfg.Package.Output); err != nil {
			return err
		}
		log.Info("verify", "complete", map[string]interface{}{
			"status":   "success",
			"output":   cfg.Package.Output,
			"duration": time.Since(start),
		})
		return nil
	}}
}
