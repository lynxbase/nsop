package runner

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/google/pprof/profile"
)

// sourceRoots maps source paths, the file names a binary built with
// -trimpath records, to files on the runner.
type sourceRoots struct {
	module   string // module path of the checkout
	checkout string
	modCache string // GOMODCACHE
	goroot   string
}

// diskPath returns the file a source path names, or "" for a path that is
// not a relative slash-separated path:
//
//	github.com/lynxbase/lynxdb/pkg/vec/hash.go        <checkout>/pkg/vec/hash.go
//	github.com/klauspost/compress@v1.20.5/zstd/enc.go <GOMODCACHE>/github.com/klauspost/compress@v1.20.5/zstd/enc.go
//	runtime/proc.go                                   <GOROOT>/src/runtime/proc.go
func (r sourceRoots) diskPath(path string) string {
	if !filepath.IsLocal(filepath.FromSlash(path)) {
		return ""
	}
	if rest, ok := strings.CutPrefix(path, r.module+"/"); ok {
		return filepath.Join(r.checkout, filepath.FromSlash(rest))
	}
	if mod, rest, ok := strings.Cut(path, "@"); ok {
		version, file, ok := strings.Cut(rest, "/")
		if !ok {
			return ""
		}
		return filepath.Join(r.modCache, filepath.FromSlash(escapeModule(mod)+"@"+escapeModule(version)), filepath.FromSlash(file))
	}
	return filepath.Join(r.goroot, "src", filepath.FromSlash(path))
}

// escapeModule applies the module cache's case encoding: an upper case
// letter becomes "!" and the letter in lower case.
func escapeModule(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// profileFiles returns the source paths of the functions in a profile.
func profileFiles(file string) ([]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	p, err := profile.Parse(f)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, fn := range p.Function {
		if fn.Filename != "" {
			paths = append(paths, fn.Filename)
		}
	}
	return paths, nil
}

// copySource copies the file a source path names into dir/<path>. A path
// with no file on disk, such as a generated file, is skipped: copied is
// false and err nil.
func (r sourceRoots) copySource(path, dir string) (copied bool, err error) {
	disk := r.diskPath(path)
	if disk == "" {
		return false, nil
	}
	data, err := os.ReadFile(disk)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	dst := filepath.Join(dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(dst, data, 0o644)
}
