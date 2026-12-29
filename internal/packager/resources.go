package packager

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nor236/gomvn/internal/config"
	"github.com/nor236/gomvn/internal/logging"
)

// PrepareResources stages legacy include patterns and explicit resource mappings.
// Returned files point to the staging directory and must be packaged before cleanup.
// Missing resource sources fail unless pkg.MissingResource is "warn", in which case they are skipped with a warning.
func PrepareResources(root string, pkg config.Package, variables map[string]string, log *logging.Logger) ([]File, func(), error) {
	stage, err := os.MkdirTemp("", "gomvn-resources-*")
	if err != nil {
		return nil, func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(stage) }
	var files []File
	if len(pkg.Include) > 0 {
		legacy, e := Collect(root, pkg.Include, pkg.Exclude)
		if e != nil {
			cleanup()
			return nil, func() {}, e
		}
		for _, f := range legacy {
			dst := filepath.Join(stage, filepath.FromSlash(f.Name))
			if e = copyResource(f.Source, dst, pkg.Filtering.Enabled, pkg.Filtering, variables); e != nil {
				cleanup()
				return nil, func() {}, e
			}
			files = append(files, File{Source: dst, Name: f.Name})
		}
	}
	for i, rule := range pkg.Resources {
		if err = applyResource(root, stage, i, rule, pkg, variables, &files, log); err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("resource rule %d (%s): %w", i, rule.Source, err)
		}
	}
	seen := map[string]bool{}
	for _, f := range files {
		name := filepath.ToSlash(filepath.Clean(f.Name))
		if err := validateArchiveName(name); err != nil {
			cleanup()
			return nil, func() {}, err
		}
		if seen[name] {
			cleanup()
			return nil, func() {}, fmt.Errorf("duplicate resource target %q", name)
		}
		seen[name] = true
	}
	return files, cleanup, nil
}

func applyResource(root, stage string, ruleIndex int, rule config.Resource, pkg config.Package, vars map[string]string, files *[]File, log *logging.Logger) error {
	if err := validateArchiveName(filepath.ToSlash(rule.Target)); err != nil {
		return fmt.Errorf("invalid target: %w", err)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return err
	}
	source := filepath.Join(absRoot, filepath.Clean(rule.Source))
	st, err := os.Lstat(source)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if pkg.MissingResource != "warn" {
				return fmt.Errorf("resource source does not exist: %s", rule.Source)
			}
			if log != nil {
				log.Warn("package", "resource source missing; skipping", map[string]interface{}{
					"rule":   ruleIndex,
					"source": rule.Source,
					"target": rule.Target,
					"action": "skipped",
				})
			}
			return nil
		}
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlink source is not allowed: %s", rule.Source)
	}
	resolvedSource, err := filepath.EvalSymlinks(source)
	if err != nil {
		return err
	}
	relSource, err := filepath.Rel(resolvedRoot, resolvedSource)
	if err != nil || relSource == ".." || strings.HasPrefix(relSource, ".."+string(filepath.Separator)) || filepath.IsAbs(relSource) {
		return fmt.Errorf("resource source escapes project root: %s", rule.Source)
	}
	if !st.IsDir() {
		if (len(rule.Includes) > 0 && !matches(filepath.ToSlash(rule.Source), rule.Includes)) || matches(filepath.ToSlash(rule.Source), rule.Excludes) || matches(filepath.ToSlash(rule.Source), pkg.Exclude) {
			return nil
		}
		dst := filepath.Join(stage, filepath.Clean(rule.Target))
		if err := copyResource(source, dst, rule.Filtering || pkg.Filtering.Enabled, pkg.Filtering, vars); err != nil {
			return err
		}
		*files = append(*files, File{Source: dst, Name: filepath.ToSlash(rule.Target)})
		return nil
	}
	return filepath.WalkDir(source, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == source {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if len(rule.Includes) > 0 && !matches(relSlash, rule.Includes) {
			return nil
		}
		if matches(relSlash, rule.Excludes) || matches(relSlash, pkg.Exclude) {
			return nil
		}
		dstName := filepath.Join(filepath.Clean(rule.Target), rel)
		dst := filepath.Join(stage, dstName)
		if err := copyResource(path, dst, rule.Filtering || pkg.Filtering.Enabled, pkg.Filtering, vars); err != nil {
			return err
		}
		*files = append(*files, File{Source: dst, Name: filepath.ToSlash(dstName)})
		return nil
	})
}

func matches(name string, patterns []string) bool {
	for _, p := range patterns {
		p = filepath.ToSlash(p)
		if p == "" {
			continue
		}
		if ok, _ := filepath.Match(p, name); ok {
			return true
		}
		if ok, _ := filepath.Match(p, filepath.Base(name)); ok {
			return true
		}
		if strings.HasPrefix(p, "**/") {
			if ok, _ := filepath.Match(strings.TrimPrefix(p, "**/"), filepath.Base(name)); ok {
				return true
			}
		}
		if p == "**" || p == "**/*" {
			return true
		}
	}
	return false
}

func copyResource(src, dst string, filter bool, filtering config.Filtering, vars map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if filter {
		begin, end := filtering.BeginToken, filtering.EndToken
		if begin == "" {
			begin = "${"
		}
		if end == "" {
			end = "}"
		}
		data, err = replaceVariables(string(data), begin, end, vars, filtering.FailOnMissing)
		if err != nil {
			return fmt.Errorf("filter %s: %w", src, err)
		}
	}
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, st.Mode().Perm())
}

func replaceVariables(input, begin, end string, vars map[string]string, fail bool) ([]byte, error) {
	var out strings.Builder
	for {
		start := strings.Index(input, begin)
		if start < 0 {
			out.WriteString(input)
			break
		}
		out.WriteString(input[:start])
		rest := input[start+len(begin):]
		stop := strings.Index(rest, end)
		if stop < 0 {
			out.WriteString(input[start:])
			break
		}
		key := rest[:stop]
		value, ok := vars[key]
		if !ok {
			if fail {
				return nil, fmt.Errorf("unresolved variable %q", key)
			}
			out.WriteString(begin + key + end)
		} else {
			out.WriteString(value)
		}
		input = rest[stop+len(end):]
	}
	return []byte(out.String()), nil
}
