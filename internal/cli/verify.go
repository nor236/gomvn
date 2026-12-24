package cli

import (
	"fmt"
	"github.com/example/gobuild/internal/release"
	"github.com/spf13/cobra"
)

func verifyCmd() *cobra.Command {
	return &cobra.Command{Use: "verify", Short: "Verify release artifacts against manifest SHA256 values", RunE: func(cmd *cobra.Command, args []string) error {
		cfg, root, err := load()
		if err != nil {
			return err
		}
		if err = release.Verify(root, cfg.Package.Output); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Release artifacts verified")
		return nil
	}}
}
