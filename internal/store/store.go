// Package store reads and writes the results store: runs and
// content-addressed blobs, laid out as docs/architecture.md describes, in a
// local directory or an S3 bucket. It knows files and JSON; parsing their
// content is up to other packages.
package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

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

// ChangesFile, at the root of the store, is rewritten after every write of
// a run or of derived files. A server watching an object store reads its
// version to learn that something changed.
const ChangesFile = "changes.txt"

// DerivedFiles are the files of a run that the importer writes and a
// reindex rewrites. Every other file of a run is written once.
var DerivedFiles = []string{ResultsFile, FunctionsFile, SourcesFile}

// Store is a results store. Its methods without a context argument run
// with a background context; the AWS SDK bounds their requests with its
// own timeouts and retries.
type Store struct {
	b Backend
	// remote is set for an object store, where listing costs a request per
	// directory and every request has a price.
	remote bool

	mu      sync.Mutex
	writers map[string]*sync.Mutex // per run id
}

// Open opens the store at location: a local directory, created when
// missing, or s3://bucket[/prefix] with the options endpoint, region,
// path_style and profile in its query.
func Open(ctx context.Context, location string) (*Store, error) {
	if strings.HasPrefix(location, "s3://") {
		l, err := parseS3Location(location)
		if err != nil {
			return nil, err
		}
		b, err := newS3Backend(ctx, l)
		if err != nil {
			return nil, err
		}
		return &Store{b: b, remote: true}, nil
	}
	if strings.Contains(location, "://") {
		return nil, fmt.Errorf("store location %q: only local paths and s3:// are supported", location)
	}
	dir, err := filepath.Abs(location)
	if err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("open store: %w", err)
	}
	return &Store{b: &dirBackend{dir: dir}}, nil
}

// String names the store's location for logs.
func (s *Store) String() string { return s.b.String() }

// Remote reports whether the store is an object store.
func (s *Store) Remote() bool { return s.remote }

func runKey(id, rel string) string { return "runs/" + id + "/" + rel }

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// CheckID reports whether id can name a run directory: letters, digits, '.',
// '_' and '-', not starting with a punctuation character. Names starting with
// '.' are reserved for temporary files.
func CheckID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid run id %q", id)
	}
	return nil
}

// checkRel reports whether rel is a clean slash-separated path inside a run
// directory.
func checkRel(rel string) error {
	if rel == "" || path.Clean(rel) != rel || !filepath.IsLocal(filepath.FromSlash(rel)) || strings.Contains(rel, `\`) {
		return fmt.Errorf("path %q is not a clean path inside the run directory", rel)
	}
	return nil
}

// RunIDs returns the ids of all run directories in ascending order,
// including runs that are not complete; RunState tells which are.
func (s *Store) RunIDs() ([]string, error) {
	var ids []string
	err := s.b.List(context.Background(), "runs/", true, func(e Entry) error {
		id, ok := strings.CutSuffix(strings.TrimPrefix(e.Key, "runs/"), "/")
		if e.Dir && ok && CheckID(id) == nil {
			ids = append(ids, id)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	slices.Sort(ids)
	return ids, nil
}

// RunState is what the top-level files of a run directory say about the
// run.
type RunState struct {
	// Complete reports whether run.json exists. Every writer writes it as
	// the last file of a run, so a run without it is being written or was
	// left unfinished, and readers treat it as absent.
	Complete bool
	HasLog   bool
	// Token changes whenever run.json, benchmarks.json or a derived file
	// is written.
	Token string
}

// RunState lists the top-level files of run id: one request on an object
// store, a directory read on disk.
func (s *Store) RunState(id string) (RunState, error) {
	if err := CheckID(id); err != nil {
		return RunState{}, err
	}
	files := make(map[string]Info)
	err := s.b.List(context.Background(), runKey(id, ""), true, func(e Entry) error {
		if !e.Dir {
			files[path.Base(e.Key)] = e.Info
		}
		return nil
	})
	if err != nil {
		return RunState{}, fmt.Errorf("list run %s: %w", id, err)
	}
	h := sha256.New()
	for _, name := range append([]string{RunFile, ManifestFile}, DerivedFiles...) {
		if fi, ok := files[name]; ok {
			fmt.Fprintf(h, "%s %s\n", name, fi.Version)
		}
	}
	_, complete := files[RunFile]
	_, hasLog := files[LogFile]
	return RunState{Complete: complete, HasLog: hasLog, Token: hex.EncodeToString(h.Sum(nil))}, nil
}

// Changes returns a token that changes whenever a run is added, removed or
// rewritten. A server polls it and rereads the store only when it differs.
//
// On disk it costs a directory listing and a read of each run directory,
// and a walk of suites/. On an object store it is the version of
// ChangesFile, one request; a bucket without that file, filled by other
// tools, falls back to the list of run directories and of the files of
// suites/, one request per thousand runs or files, which misses rewritten
// derived files.
func (s *Store) Changes() (string, error) {
	if s.remote {
		info, err := s.b.Stat(context.Background(), ChangesFile)
		if err == nil {
			return "changes " + info.Version, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	ids, err := s.RunIDs()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, id := range ids {
		tok := ""
		if !s.remote {
			st, err := s.RunState(id)
			if err != nil {
				return "", err
			}
			tok = st.Token
		}
		fmt.Fprintf(h, "%s %s\n", id, tok)
	}
	if err := s.resultsToken(h); err != nil {
		return "", err
	}
	return "runs " + hex.EncodeToString(h.Sum(nil)), nil
}

// Changed records in ChangesFile that what was written.
func (s *Store) Changed(what string) error {
	line := time.Now().UTC().Format(time.RFC3339Nano) + " " + what + "\n"
	if err := s.b.Put(context.Background(), ChangesFile, strings.NewReader(line)); err != nil {
		return fmt.Errorf("record change: %w", err)
	}
	return nil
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
	b, err := readAll(context.Background(), s.b, runKey(id, name))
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
// such as "raw/0001.txt". Paths that leave the run directory are refused.
func (s *Store) OpenFile(id, rel string) (io.ReadCloser, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	if err := checkRel(rel); err != nil {
		return nil, fmt.Errorf("open file of run %s: %w", id, err)
	}
	r, err := s.b.Get(context.Background(), runKey(id, rel))
	if err != nil {
		return nil, fmt.Errorf("open file of run %s: %w", id, err)
	}
	return r, nil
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

// WriteRunJSON replaces file name of the existing run id with v encoded as
// JSON.
func (s *Store) WriteRunJSON(id, name string, v any) error {
	if err := CheckID(id); err != nil {
		return err
	}
	ctx := context.Background()
	if _, err := s.b.Stat(ctx, runKey(id, RunFile)); err != nil {
		return fmt.Errorf("write run %s: %w", id, err)
	}
	b, err := marshal(v)
	if err != nil {
		return fmt.Errorf("write run %s: %s: %w", id, name, err)
	}
	if err := s.b.Put(ctx, runKey(id, name), bytes.NewReader(b)); err != nil {
		return fmt.Errorf("write run %s: %w", id, err)
	}
	return nil
}

func marshal(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// lockRun serializes the writers of run id within this process and returns
// the unlock function.
func (s *Store) lockRun(id string) func() {
	s.mu.Lock()
	if s.writers == nil {
		s.writers = make(map[string]*sync.Mutex)
	}
	m := s.writers[id]
	if m == nil {
		m = new(sync.Mutex)
		s.writers[id] = m
	}
	s.mu.Unlock()
	m.Lock()
	return m.Unlock
}
