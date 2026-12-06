package importer

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/lynxbase/nsop/internal/store"
)

// Limits of an archive given to ImportArchive.
const (
	MaxArchiveBytes = 1 << 30 // extracted file content
	MaxArchiveFiles = 100_000
)

// ImportArchive imports a bundle sent as a gzip-compressed tar stream. The
// archive holds the files of the bundle directory, either at its top level
// or inside one top-level directory. Absolute paths, paths with "..", links
// and special files are refused, and so are archives over MaxArchiveBytes
// or MaxArchiveFiles. A refused archive returns an *InvalidBundleError.
func (im *Importer) ImportArchive(r io.Reader) (*Imported, error) {
	dir, err := os.MkdirTemp("", "nsop-upload-")
	if err != nil {
		return nil, fmt.Errorf("import archive: %w", err)
	}
	defer os.RemoveAll(dir)
	if err := Extract(r, dir); err != nil {
		return nil, fmt.Errorf("import archive: %w", err)
	}
	bundle, err := TopDir(dir, store.RunFile)
	if err != nil {
		return nil, fmt.Errorf("import archive: %w", err)
	}
	imp, err := im.Import(bundle)
	if err != nil {
		return nil, fmt.Errorf("import archive: %w", err)
	}
	return imp, nil
}

// Extract writes the files of a gzip-compressed tar stream to the empty
// directory dir, with the checks and limits of ImportArchive. A refused
// archive returns an *InvalidBundleError.
func Extract(r io.Reader, dir string) error {
	invalid := func(format string, args ...any) error {
		return &InvalidBundleError{[]string{fmt.Sprintf(format, args...)}}
	}
	zr, err := gzip.NewReader(r)
	if err != nil {
		return invalid("archive: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	tr := tar.NewReader(zr)
	var size int64
	for files := 0; ; files++ {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return invalid("archive: %v", err)
		}
		if files >= MaxArchiveFiles {
			return invalid("archive: more than %d entries", MaxArchiveFiles)
		}
		name := path.Clean(hdr.Name)
		if !filepath.IsLocal(filepath.FromSlash(name)) && name != "." {
			return invalid("archive entry %q: path leaves the bundle", hdr.Name)
		}
		if strings.HasPrefix(path.Base(name), "._") {
			// AppleDouble metadata that macOS tar adds next to each file.
			continue
		}
		switch hdr.Typeflag {
		case tar.TypeXGlobalHeader:
		case tar.TypeDir:
			if err := root.MkdirAll(name, 0o755); collides(err) {
				return invalid("archive entry %q: another entry has its name", hdr.Name)
			} else if err != nil {
				return err
			}
		case tar.TypeReg:
			if size += hdr.Size; hdr.Size < 0 || size > MaxArchiveBytes {
				return invalid("archive: content exceeds %d bytes", MaxArchiveBytes)
			}
			src := &entryReader{r: tr}
			if err := extractFile(root, name, src, hdr.Size); collides(err) {
				return invalid("archive entry %q: another entry has its name or is its parent", hdr.Name)
			} else if err != nil && src.err != nil {
				return invalid("archive entry %q: %v", hdr.Name, src.err)
			} else if err != nil {
				return fmt.Errorf("archive entry %q: %w", hdr.Name, err)
			}
		default:
			return invalid("archive entry %q: links and special files are not allowed", hdr.Name)
		}
	}
}

// entryReader keeps the error of reading an entry's content, which tells a
// cut or corrupt archive from a failed write of the file.
type entryReader struct {
	r   io.Reader
	err error
}

func (e *entryReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err != nil && err != io.EOF {
		e.err = err
	}
	return n, err
}

// collides reports an error of writing an entry where an earlier entry
// wrote a file or a directory of that name.
func collides(err error) bool {
	return errors.Is(err, fs.ErrExist) || errors.Is(err, syscall.ENOTDIR)
}

func extractFile(root *os.Root, name string, r io.Reader, size int64) error {
	if dir := path.Dir(name); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.CopyN(f, r, size)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// TopDir returns dir when it holds the file name, or its only entry when
// that is a directory holding it: an archive holds a directory's files at
// its top level or inside one directory.
func TopDir(dir, name string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
		return dir, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(entries) == 1 && entries[0].IsDir() {
		sub := filepath.Join(dir, entries[0].Name())
		if _, err := os.Stat(filepath.Join(sub, name)); err == nil {
			return sub, nil
		}
	}
	return "", &InvalidBundleError{[]string{fmt.Sprintf("archive: no %s at the top level or in a single top-level directory", name)}}
}
