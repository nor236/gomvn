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
	buildvars "github.com/nor236/gomvn/internal/vars"
)

// PrepareResources stages legacy include patterns and explicit resource mappings.
// Returned files point to the staging directory and must be packaged before cleanup.
// Missing resource sources fail unless pkg.MissingResource is "warn", in which case they are skipped with a warning.
func PrepareResources(root string, pkg config.Package, variables map[string]string, log *logging.Logger) ([]File, func(), error) {
	variables = buildvars.Resolve(variables)
	pkg, err := expandResourceVariables(pkg, variables)
	if err != nil {
		return nil, func() {}, err
	}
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

func expandResourceVariables(pkg config.Package, vars map[string]string) (config.Package, error) {
	var err error
	if pkg.Include, err = expandResourcePatterns(pkg.Include, vars, "package.include"); err != nil {
		return pkg, err
	}
	if pkg.Exclude, err = expandResourcePatterns(pkg.Exclude, vars, "package.exclude"); err != nil {
		return pkg, err
	}
	resources := make([]config.Resource, len(pkg.Resources))
	copy(resources, pkg.Resources)
	for i := range resources {
		field := fmt.Sprintf("package.resources[%d]", i)
		r := &resources[i]
		if r.Source, err = expandResourceValue(r.Source, vars, field+".source"); err != nil {
			return pkg, err
		}
		if r.Target, err = expandResourceValue(r.Target, vars, field+".target"); err != nil {
			return pkg, err
		}
		if r.Includes, err = expandResourcePatterns(r.Includes, vars, field+".includes"); err != nil {
			return pkg, err
		}
		if r.Excludes, err = expandResourcePatterns(r.Excludes, vars, field+".excludes"); err != nil {
			return pkg, err
		}
	}
	pkg.Resources = resources
	return pkg, nil
}

func expandResourcePatterns(patterns []string, vars map[string]string, field string) ([]string, error) {
	if len(patterns) == 0 {
		return patterns, nil
	}
	out := make([]string, len(patterns))
	for i, pattern := range patterns {
		expanded, err := expandResourceValue(pattern, vars, fmt.Sprintf("%s[%d]", field, i))
		if err != nil {
			return nil, err
		}
		out[i] = expanded
	}
	return out, nil
}

func expandResourceValue(value string, variables map[string]string, field string) (string, error) {
	return buildvars.Expand(value, variables, field)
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
	begin, end := filtering.BeginToken, filtering.EndToken
	if begin == "" {
		begin = buildvars.DefaultBeginToken
	}
	if end == "" {
		end = buildvars.DefaultEndToken
	}
	if filter {
		data, err = replaceVariables(string(data), begin, end, vars, filtering.FailOnMissing)
		if err != nil {
			return fmt.Errorf("filter %s: %w", src, err)
		}
	} else if !isBinary(data) {
		// Even without explicit filtering, known build-time variables (built-in
		// plus merged package.variables/profiles variables) appearing in
		// resource/config files are expanded using the configured delimiters
		// (default @{{name}}). Unknown placeholders are left untouched for
		// runtime use.
		data = []byte(buildvars.ReplaceKnownDelimited(string(data), begin, end, vars))
	}
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, st.Mode().Perm())
}

// isBinary reports whether data looks like a binary file. Automatic variable
// expansion is skipped for binary resources to avoid corrupting them.
func isBinary(data []byte) bool {
	limit := len(data)
	if limit > 8192 {
		limit = 8192
	}
	for _, b := range data[:limit] {
		if b == 0 {
			return true
		}
	}
	return false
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
