package report

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Write puts the files of a report into dir. A directory that is not there is made; one that holds a page of an
// earlier round (it has an index.html) is emptied first, so nothing from that round is left behind; any other
// directory with something in it is left alone and the error says so.
func Write(dir string, r Report) error {
	info, err := os.Stat(dir)
	switch {
	case err == nil && !info.IsDir():
		return fmt.Errorf("%s is a file, not a directory", dir)
	case err == nil:
		entries, err := os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("cannot read %s: %s", dir, reason(err))
		}
		if len(entries) > 0 {
			if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
				return fmt.Errorf("%s is not empty and holds no index.html, so it is not a page of an earlier round; give an empty or new directory", dir)
			}
			for _, e := range entries {
				if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
					return fmt.Errorf("cannot empty %s: %s", dir, reason(err))
				}
			}
		}
	default:
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("cannot make %s: %s", dir, reason(err))
		}
	}
	for _, f := range r.Files {
		dst := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return fmt.Errorf("cannot make %s: %s", filepath.Dir(dst), reason(err))
		}
		if f.Data != nil {
			if err := os.WriteFile(dst, f.Data, 0o644); err != nil {
				return fmt.Errorf("cannot write %s: %s", dst, reason(err))
			}
			continue
		}
		if err := copyFile(f.Source, dst); err != nil {
			return fmt.Errorf("cannot copy %s: %s", f.Source, reason(err))
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
