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
	if format != "zip" && format != "tar.gz" {
		return fmt.Errorf("unsupported archive format %q", format)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".gobuild-*.tmp")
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
	if format == "zip" {
		z := zip.NewWriter(tmp)
		for _, item := range all {
			if err = addZip(z, item); err != nil {
				_ = z.Close()
				_ = tmp.Close()
				return err
			}
		}
		if err = z.Close(); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("close zip: %w", err)
		}
	} else {
		gz := gzip.NewWriter(tmp)
		tarWriter := tar.NewWriter(gz)
		for _, item := range all {
			if err = addTar(tarWriter, item); err != nil {
				_ = tarWriter.Close()
				_ = gz.Close()
				_ = tmp.Close()
				return err
			}
		}
		if err = tarWriter.Close(); err != nil {
			_ = gz.Close()
			_ = tmp.Close()
			return fmt.Errorf("close tar: %w", err)
		}
		if err = gz.Close(); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("close gzip: %w", err)
		}
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmpName, dest); err != nil {
		return err
	}
	return nil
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
