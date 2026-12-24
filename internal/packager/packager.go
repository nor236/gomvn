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
				_ = filepath.Walk(m, func(path string, info os.FileInfo, err error) error {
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
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	if format == "zip" {
		f, e := os.Create(dest)
		if e != nil {
			return e
		}
		defer f.Close()
		z := zip.NewWriter(f)
		defer z.Close()
		all := append([]File{{binary, filepath.Base(binary)}}, srcFiles...)
		for _, x := range all {
			if e := addZip(z, x); e != nil {
				return e
			}
		}
		return nil
	}
	f, e := os.Create(dest)
	if e != nil {
		return e
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	defer gz.Close()
	tw := tar.NewWriter(gz)
	defer tw.Close()
	all := append([]File{{binary, filepath.Base(binary)}}, srcFiles...)
	for _, x := range all {
		if e := addTar(tw, x); e != nil {
			return e
		}
	}
	return nil
}
func addZip(z *zip.Writer, x File) error {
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

var _ = fmt.Sprintf
