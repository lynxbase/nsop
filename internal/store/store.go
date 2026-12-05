// Package store reads and writes the results store: a directory of runs and
// content-addressed blobs, laid out as docs/architecture.md describes. It
// knows files and JSON; parsing their content is up to other packages.
package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"

	"github.com/lynxbase/nsop/internal/model"
)

// Names of the files of a run directory.
const (
	RunFile       = "run.json"
	ManifestFile  = "benchmarks.json"
	LogFile       = "log.txt"
	ResultsFile   = "results.json"
	FunctionsFile = "functions.json"
	SourcesFile   = "sources.json"
	RawDir        = "raw"
	ProfilesDir   = "profiles"
)

// Store is a results store rooted at a directory.
type Store struct {
	dir string
	// commit serializes the swap of run directories within one process.
	commit sync.Mutex
}

// Open opens the store at dir, creating dir, runs/ and blobs/ when missing.
func Open(dir string) (*Store, error) {
	for _, d := range []string{dir, filepath.Join(dir, "runs"), filepath.Join(dir, "blobs")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("open store: %w", err)
		}
	}
	return &Store{dir: dir}, nil
}

// Dir returns the root directory of the store.
func (s *Store) Dir() string { return s.dir }

func (s *Store) runsDir() string { return filepath.Join(s.dir, "runs") }

// RunDir returns the directory of run id.
func (s *Store) RunDir(id string) string { return filepath.Join(s.runsDir(), id) }

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CheckID reports whether id can name a run directory: letters, digits, '.',
// '_' and '-', not starting with a punctuation character. Names starting with
// '.' are reserved for directories being written.
func CheckID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid run id %q", id)
	}
	return nil
}

// RunIDs returns the ids of all runs in ascending order.
func (s *Store) RunIDs() ([]string, error) {
	entries, err := os.ReadDir(s.runsDir())
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && CheckID(e.Name()) == nil {
			ids = append(ids, e.Name())
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// Run reads run.json of run id.
func (s *Store) Run(id string) (*model.Run, error) {
	return readJSON[model.Run](s, id, RunFile)
}

// Manifest reads benchmarks.json of run id.
func (s *Store) Manifest(id string) (*model.Manifest, error) {
	return readJSON[model.Manifest](s, id, ManifestFile)
}

// Results reads results.json of run id. A run without the file returns an
// error that matches fs.ErrNotExist; so do Functions and Sources.
func (s *Store) Results(id string) (*model.Results, error) {
	return readJSON[model.Results](s, id, ResultsFile)
}

// Functions reads functions.json of run id.
func (s *Store) Functions(id string) (*model.FunctionIndex, error) {
	return readJSON[model.FunctionIndex](s, id, FunctionsFile)
}

// Sources reads sources.json of run id.
func (s *Store) Sources(id string) (*model.Sources, error) {
	return readJSON[model.Sources](s, id, SourcesFile)
}

func readJSON[T any](s *Store, id, name string) (*T, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(s.RunDir(id), name))
	if err != nil {
		return nil, fmt.Errorf("read run %s: %w", id, err)
	}
	v := new(T)
	if err := json.Unmarshal(b, v); err != nil {
		return nil, fmt.Errorf("read run %s: %s: %w", id, name, err)
	}
	return v, nil
}

// OpenFile opens a file of run id by its path relative to the run directory,
// such as "raw/0001.txt". Paths that leave the run directory, through ".."
// or a symbolic link, are refused.
func (s *Store) OpenFile(id, rel string) (*os.File, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	f, err := os.OpenInRoot(s.RunDir(id), filepath.FromSlash(rel))
	if err != nil {
		return nil, fmt.Errorf("open file of run %s: %w", id, err)
	}
	return f, nil
}

// Source returns the content of the source file captured with run id under
// source path p. A path the run did not capture returns an error matching
// fs.ErrNotExist.
func (s *Store) Source(id, p string) ([]byte, error) {
	src, err := s.Sources(id)
	if err != nil {
		return nil, err
	}
	sum, ok := src.Files[p]
	if !ok {
		return nil, fmt.Errorf("run %s has no source %s: %w", id, p, fs.ErrNotExist)
	}
	return s.Blob(sum)
}

// Changes returns a token that changes whenever a run is added, removed or
// rewritten. It costs a directory listing and a few stats per run, so a
// server can poll it and reread the store only when the token differs.
func (s *Store) Changes() (string, error) {
	ids, err := s.RunIDs()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, id := range ids {
		tok, err := s.RunChanges(id)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s %s\n", id, tok)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// RunChanges returns a token that changes whenever run id is rewritten, so a
// reader can keep what it derived from a run until the token differs.
func (s *Store) RunChanges(id string) (string, error) {
	if err := CheckID(id); err != nil {
		return "", err
	}
	h := sha256.New()
	for _, name := range []string{RunFile, ManifestFile, ResultsFile, FunctionsFile, SourcesFile} {
		fi, err := os.Stat(filepath.Join(s.RunDir(id), name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("stat run %s: %w", id, err)
		}
		fmt.Fprintf(h, "%s %d %d\n", name, fi.Size(), fi.ModTime().UnixNano())
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// WriteRunJSON replaces file name of the existing run id with v encoded as
// JSON.
func (s *Store) WriteRunJSON(id, name string, v any) error {
	if err := CheckID(id); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(s.RunDir(id), RunFile)); err != nil {
		return fmt.Errorf("write run %s: %w", id, err)
	}
	if err := writeJSON(s.RunDir(id), name, v); err != nil {
		return fmt.Errorf("write run %s: %w", id, err)
	}
	return nil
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

func writeJSON(dir, rel string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return writeFile(dir, rel, bytes.NewReader(append(b, '\n')))
}
