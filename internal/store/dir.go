package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// dirBackend keeps objects as files under a directory. Every write goes
// through a temporary file in the target directory and a rename. Names that
// start with "." are temporary files and are never listed.
type dirBackend struct {
	dir string
}

func (d *dirBackend) String() string { return d.dir }

func (d *dirBackend) path(key string) (string, error) {
	p := filepath.FromSlash(key)
	if !filepath.IsLocal(p) {
		return "", fmt.Errorf("key %q leaves the store", key)
	}
	return filepath.Join(d.dir, p), nil
}

func (d *dirBackend) Get(_ context.Context, key string) (io.ReadCloser, error) {
	if _, err := d.path(key); err != nil {
		return nil, err
	}
	// OpenInRoot also refuses symbolic links that leave the directory.
	f, err := os.OpenInRoot(d.dir, filepath.FromSlash(key))
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
		return nil, d.linkError(key, err)
	}
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || fi.IsDir() {
		f.Close()
		return nil, &fs.PathError{Op: "open", Path: key, Err: fs.ErrNotExist}
	}
	return f, nil
}

// ErrOutside is returned for a key whose path leads, through a symbolic
// link, out of the store. It matches fs.ErrNotExist: the store holds no
// such file.
var ErrOutside = fmt.Errorf("a symbolic link leads out of the store: %w", fs.ErrNotExist)

// linkError tells why OpenInRoot refused key with err: ErrOutside for a
// link out of the directory, fs.ErrNotExist for a link to nothing, else err.
func (d *dirBackend) linkError(key string, err error) error {
	p, perr := filepath.EvalSymlinks(filepath.Join(d.dir, filepath.FromSlash(key)))
	if errors.Is(perr, fs.ErrNotExist) {
		return &fs.PathError{Op: "open", Path: key, Err: fs.ErrNotExist}
	}
	root, rerr := filepath.EvalSymlinks(d.dir)
	if perr != nil || rerr != nil {
		return err
	}
	if rel, rerr := filepath.Rel(root, p); rerr != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("open %s: %w", key, ErrOutside)
	}
	return err
}

func (d *dirBackend) Stat(_ context.Context, key string) (Info, error) {
	p, err := d.path(key)
	if err != nil {
		return Info{}, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return Info{}, err
	}
	if fi.IsDir() {
		return Info{}, &fs.PathError{Op: "stat", Path: key, Err: fs.ErrNotExist}
	}
	return fileInfo(fi), nil
}

func fileInfo(fi fs.FileInfo) Info {
	return Info{Size: fi.Size(), Version: fmt.Sprintf("%d %d", fi.Size(), fi.ModTime().UnixNano())}
}

func (d *dirBackend) Put(_ context.Context, key string, r io.Reader) error {
	return writeFile(d.dir, key, r)
}

// Delete removes the file and then the directories it leaves empty.
func (d *dirBackend) Delete(_ context.Context, key string) error {
	p, err := d.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for dir := filepath.Dir(p); dir != d.dir && strings.HasPrefix(dir, d.dir); dir = filepath.Dir(dir) {
		if os.Remove(dir) != nil {
			break
		}
	}
	return nil
}

func (d *dirBackend) List(_ context.Context, prefix string, delimited bool, fn func(Entry) error) error {
	base, name := path.Split(prefix)
	dir := d.dir
	if base != "" {
		var err error
		if dir, err = d.path(base); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || !strings.HasPrefix(e.Name(), name) {
			continue
		}
		key := base + e.Name()
		switch {
		case e.IsDir() && delimited:
			err = fn(Entry{Key: key + "/", Dir: true})
		case e.IsDir():
			err = d.walk(filepath.Join(dir, e.Name()), key+"/", fn)
		case e.Type().IsRegular():
			var fi fs.FileInfo
			if fi, err = e.Info(); err == nil {
				err = fn(Entry{Key: key, Info: fileInfo(fi)})
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// walk reports every regular file below dir, whose key starts with base.
func (d *dirBackend) walk(dir, base string, fn func(Entry) error) error {
	return filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case p == dir:
			return nil
		case strings.HasPrefix(e.Name(), "."):
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case !e.Type().IsRegular():
			return nil
		}
		fi, err := e.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		return fn(Entry{Key: base + filepath.ToSlash(rel), Info: fileInfo(fi)})
	})
}

// stageRun starts writing run id in a directory beside runs/<id> whose dot
// name keeps it out of listings.
func (d *dirBackend) stageRun(id string) (stagedRun, error) {
	runs := filepath.Join(d.dir, "runs")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(runs, ".stage-"+id+"-")
	if err != nil {
		return nil, err
	}
	return &dirRun{runs: runs, id: id, dir: dir}, nil
}

// dirRun is a run staged in its own directory.
type dirRun struct {
	runs, id, dir string
}

func (r *dirRun) put(_ context.Context, rel string, src io.Reader) error {
	return writeFile(r.dir, rel, src)
}

// commit renames the staged directory to runs/<id>. An existing run is
// first moved aside and deleted once the new one is in place, so between
// the two renames the run is absent, never partial.
func (r *dirRun) commit(context.Context) error {
	dst := filepath.Join(r.runs, r.id)
	_, err := os.Stat(dst)
	if errors.Is(err, fs.ErrNotExist) {
		return os.Rename(r.dir, dst)
	}
	if err != nil {
		return err
	}
	old, err := os.MkdirTemp(r.runs, ".old-"+r.id+"-")
	if err != nil {
		return err
	}
	aside := filepath.Join(old, r.id)
	if err := os.Rename(dst, aside); err != nil {
		os.Remove(old)
		return err
	}
	if err := os.Rename(r.dir, dst); err != nil {
		if rerr := os.Rename(aside, dst); rerr != nil {
			return fmt.Errorf("%w (old run left in %s: %v)", err, aside, rerr)
		}
		os.Remove(old)
		return err
	}
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("remove replaced run: %w", err)
	}
	return nil
}

func (r *dirRun) discard(context.Context) error {
	return os.RemoveAll(r.dir)
}

// writeFile writes r to dir/rel through a temporary file in the same
// directory and a rename, creating parent directories as needed.
func writeFile(dir, rel string, r io.Reader) error {
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return fmt.Errorf("write %s: path leaves the directory", rel)
	}
	dst := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), dst)
	}
	if err != nil {
		os.Remove(f.Name())
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return nil
}
