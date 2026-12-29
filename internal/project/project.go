package project

import (
	"os"
	"path/filepath"
	"strings"
)

func ModulePath(root string) string {
	b, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && f[0] == "module" {
				return strings.TrimRight(f[1], "/")
			}
		}
	}
	return ""
}
func DetectName(root string) string {
	if p := ModulePath(root); p != "" {
		i := strings.LastIndex(p, "/")
		if i >= 0 {
			return p[i+1:]
		}
		return p
	}
	return filepath.Base(root)
}
func Validate(root, main string) error {
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return err
	}
	p := main
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	if _, err := os.Stat(p); err != nil {
		return err
	}
	return nil
}
