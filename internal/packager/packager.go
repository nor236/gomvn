package packager

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type File struct{ Source, Name string }

func Collect(root string, patterns, exclude []string) ([]File, error) {
	var out []File
	seen := map[string]bool{}
	for _, p := range patterns {
		clean := filepath.Clean(p)
		if filepath.IsAbs(p) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("unsafe include pattern %q", p)
		}
		matches, e := filepath.Glob(filepath.Join(root, clean))
		if e != nil {
			return nil, e
		}
		for _, m := range matches {
			rel, e := filepath.Rel(root, m)
			if e != nil {
				return nil, e
			}
			if seen[rel] || excluded(rel, exclude) {
				continue
			}
			seen[rel] = true
			st, e := os.Stat(m)
			if e != nil {
				return nil, e
			}
			if st.IsDir() {
				walkErr := filepath.Walk(m, func(path string, info os.FileInfo, err error) error {
					if err != nil {
						return err
					}
					if info.IsDir() {
						return nil
					}
					r, _ := filepath.Rel(root, path)
					if !excluded(r, exclude) && !seen[r] {
						seen[r] = true
						out = append(out, File{path, r})
					}
					return nil
				})
				if walkErr != nil {
					return nil, walkErr
				}
			} else {
				out = append(out, File{m, rel})
			}
		}
	}
	return out, nil
}
func excluded(p string, patterns []string) bool {
	for _, x := range patterns {
		if ok, _ := filepath.Match(x, filepath.Base(p)); ok {
			return true
		}
		if ok, _ := filepath.Match(x, p); ok {
			return true
		}
	}
	return false
}
func Create(srcFiles []File, binary, dest, format string) error {
	if format != "zip" && format != "tar.gz" && format != "run" {
		return fmt.Errorf("unsupported archive format %q", format)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".gomvn-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	all := append([]File{{Source: binary, Name: filepath.Base(binary)}}, srcFiles...)
	seen := make(map[string]bool, len(all))
	for _, item := range all {
		name := filepath.ToSlash(filepath.Clean(filepath.FromSlash(item.Name)))
		if err := validateArchiveName(name); err != nil {
			_ = tmp.Close()
			return err
		}
		if seen[name] {
			_ = tmp.Close()
			return fmt.Errorf("duplicate archive entry %q", name)
		}
		seen[name] = true
	}
	switch format {
	case "zip":
		if err = writeZip(tmp, all); err != nil {
			_ = tmp.Close()
			return err
		}
	case "tar.gz":
		if err = writeTarGz(tmp, all); err != nil {
			_ = tmp.Close()
			return err
		}
	case "run":
		if _, err = io.WriteString(tmp, RunScript(filepath.Base(binary))); err != nil {
			_ = tmp.Close()
			return err
		}
		if err = writeTarGz(tmp, all); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if format == "run" {
		if err = os.Chmod(tmpName, 0755); err != nil {
			return err
		}
	}
	if err = os.Rename(tmpName, dest); err != nil {
		return err
	}
	return nil
}

func writeZip(w io.Writer, all []File) error {
	z := zip.NewWriter(w)
	for _, item := range all {
		if err := addZip(z, item); err != nil {
			_ = z.Close()
			return err
		}
	}
	if err := z.Close(); err != nil {
		return fmt.Errorf("close zip: %w", err)
	}
	return nil
}

func writeTarGz(w io.Writer, all []File) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	for _, item := range all {
		if err := addTar(tw, item); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			return err
		}
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		return fmt.Errorf("close tar: %w", err)
	}
	if err := gz.Close(); err != nil {
		return fmt.Errorf("close gzip: %w", err)
	}
	return nil
}

const runArchiveMarker = "__ARCHIVE_BELOW__"

const runScriptTemplate = `#!/usr/bin/env sh
set -u

SELF="$0"
case "$SELF" in
  */*) ;;
  *) SELF="$(command -v "$SELF" 2>/dev/null || printf '%s' "$SELF")" ;;
esac

ARCHIVE_LINE="$(awk '/^__ARCHIVE_BELOW__$/ { print NR + 1; exit 0; }' "$SELF")"
if [ -z "$ARCHIVE_LINE" ]; then
  echo "gomvn self-extract: archive marker not found" >&2
  exit 1
fi

EXTRACT_DIR="$(mktemp -d "${TMPDIR:-/tmp}/gomvn-run.XXXXXX")" || exit 1
cleanup() {
  rm -rf "$EXTRACT_DIR"
}
trap cleanup 0

if ! tail -n "+$ARCHIVE_LINE" "$SELF" | tar -xz -C "$EXTRACT_DIR"; then
  echo "gomvn self-extract: failed to extract archive" >&2
  exit 1
fi

APP_BINARY={{BINARY}}
if [ ! -f "$EXTRACT_DIR/$APP_BINARY" ]; then
  echo "gomvn self-extract: binary not found: $APP_BINARY" >&2
  exit 1
fi
chmod +x "$EXTRACT_DIR/$APP_BINARY" || exit 1
cd "$EXTRACT_DIR" || exit 1
"./$APP_BINARY" "$@"
status=$?
exit "$status"
__ARCHIVE_BELOW__
`

// RunScript renders the self-extracting shell header for the given main binary.
func RunScript(binaryName string) string {
	script := strings.Replace(runScriptTemplate, "{{BINARY}}", shellSingleQuote(binaryName), 1)
	return strings.ReplaceAll(script, "\r\n", "\n")
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
func addZip(z *zip.Writer, x File) error {
	if err := validateArchiveName(x.Name); err != nil {
		return err
	}
	in, e := os.Open(x.Source)
	if e != nil {
		return e
	}
	defer in.Close()
	w, e := z.Create(filepath.ToSlash(x.Name))
	if e != nil {
		return e
	}
	_, e = io.Copy(w, in)
	return e
}
func addTar(t *tar.Writer, x File) error {
	if err := validateArchiveName(x.Name); err != nil {
		return err
	}
	in, e := os.Open(x.Source)
	if e != nil {
		return e
	}
	defer in.Close()
	st, e := in.Stat()
	if e != nil {
		return e
	}
	if e = t.WriteHeader(&tar.Header{Name: filepath.ToSlash(x.Name), Mode: int64(st.Mode().Perm()), Size: st.Size()}); e != nil {
		return e
	}
	_, e = io.Copy(t, in)
	return e
}
func SafeName(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), " ", "-") }

func validateArchiveName(name string) error {
	clean := filepath.Clean(filepath.FromSlash(name))
	if filepath.IsAbs(name) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("unsafe archive entry name %q", name)
	}
	return nil
}
