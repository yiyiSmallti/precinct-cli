package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func pack(output, dir string) error {
	return writeOutput(output, 0o644, func(out *os.File) error {
		gz := gzip.NewWriter(out)
		archive := tar.NewWriter(gz)
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("cannot pack non-regular file %s", path)
			}
			name, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			return packFile(archive, path, filepath.ToSlash(name))
		})
		return errors.Join(err, archive.Close(), gz.Close())
	})
}

func packFile(archive *tar.Writer, path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	mode := int64(0o644)
	if strings.HasPrefix(name, "bin/") {
		// Retain the sidecar's executable bit regardless of the build host.
		mode = 0o755
	}
	if err := archive.WriteHeader(&tar.Header{
		Name: "package/" + name, Mode: mode, Size: info.Size(),
		ModTime: time.Unix(499162500, 0).UTC(),
	}); err != nil {
		return err
	}
	_, err = io.CopyN(archive, f, info.Size())
	return err
}
