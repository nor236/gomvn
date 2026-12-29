package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/nor236/gomvn/internal/project"
	"github.com/spf13/cobra"
)

func modulesCmd() *cobra.Command {
	return &cobra.Command{Use: "modules", Short: "List Go workspace modules", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Modules")
		start := time.Now()
		_, root, err := load()
		if err != nil {
			return err
		}
		log.Info("modules", "starting", map[string]interface{}{"root": root})
		items, err := project.Modules(root)
		if err != nil {
			return err
		}
		stage := log.WithIndent(1)
		for _, m := range items {
			stage.Info("modules", "found", map[string]interface{}{"module": m.Path, "dir": m.Dir})
			fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", m.Path, m.Dir)
		}
		log.Info("modules", "complete", map[string]interface{}{
			"status":   "success",
			"modules":  len(items),
			"duration": time.Since(start),
		})
		return nil
	}}
}

func depsCmd() *cobra.Command {
	var output string
	return &cobra.Command{Use: "deps", Short: "Report module dependencies and versions", RunE: func(cmd *cobra.Command, args []string) error {
		log := commandLogger(cmd.ErrOrStderr())
		log.Section("Deps")
		start := time.Now()
		_, root, err := load()
		if err != nil {
			return err
		}
		log.Info("deps", "starting", map[string]interface{}{"root": root})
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
		destination := "stdout"
		if output == "" {
			if _, err = cmd.OutOrStdout().Write(append(result, '\n')); err != nil {
				return err
			}
		} else {
			if !filepath.IsAbs(output) {
				output = filepath.Join(root, output)
			}
			if err = os.MkdirAll(filepath.Dir(output), 0755); err != nil {
				return err
			}
			if err = os.WriteFile(output, append(result, '\n'), 0644); err != nil {
				return err
			}
			destination = output
		}
		log.Info("deps", "complete", map[string]interface{}{
			"status":       "success",
			"dependencies": len(all),
			"output":       destination,
			"duration":     time.Since(start),
		})
		return nil
	}}
}
