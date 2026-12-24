package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/example/gobuild/internal/project"
	"github.com/spf13/cobra"
)

func modulesCmd() *cobra.Command {
	return &cobra.Command{Use: "modules", Short: "List Go workspace modules", RunE: func(cmd *cobra.Command, args []string) error {
		_, root, err := load()
		if err != nil {
			return err
		}
		items, err := project.Modules(root)
		if err != nil {
			return err
		}
		for _, m := range items {
			fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", m.Path, m.Dir)
		}
		return nil
	}}
}

func depsCmd() *cobra.Command {
	var output string
	return &cobra.Command{Use: "deps", Short: "Report module dependencies and versions", RunE: func(cmd *cobra.Command, args []string) error {
		_, root, err := load()
		if err != nil {
			return err
		}
		x := exec.CommandContext(cmd.Context(), "go", "list", "-m", "-json", "all")
		x.Dir = root
		data, err := x.Output()
		if err != nil {
			return fmt.Errorf("go list -m: %w", err)
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		type dep struct {
			Path    string `json:"Path"`
			Version string `json:"Version"`
			Main    bool   `json:"Main"`
			Update  *struct {
				Version string `json:"Version"`
			} `json:"Update,omitempty"`
		}
		var all []dep
		for {
			var d dep
			err = dec.Decode(&d)
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			all = append(all, d)
		}
		result, err := json.MarshalIndent(struct {
			Root         string `json:"root"`
			Dependencies []dep  `json:"dependencies"`
		}{root, all}, "", "  ")
		if err != nil {
			return err
		}
		if output == "" {
			_, err = cmd.OutOrStdout().Write(append(result, '\n'))
			return err
		}
		if !filepath.IsAbs(output) {
			output = filepath.Join(root, output)
		}
		if err = os.MkdirAll(filepath.Dir(output), 0755); err != nil {
			return err
		}
		return os.WriteFile(output, append(result, '\n'), 0644)
	}}
}
