package catalog

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/stats"
	"github.com/lynxbase/nsop/internal/store"
)

// Run is a run of the store as the site names and orders it. Its files are
// read on first use and kept while the run is unchanged in the store.
type Run struct {
	*model.Run
	// Ref is what URLs carry: the version of a release, the short commit
	// otherwise, or the id when that would resolve to another run of its
	// repository.
	Ref string
	// Label is the version, or "<branch> @ <short commit>".
	Label string
	// Date is the release date of a release and the start time otherwise.
	Date   time.Time
	HasLog bool

	repo *Repository
	data *runData
}

// Repository returns the repository the run belongs to.
func (r *Run) Repository() *Repository { return r.repo }

// ShortCommit is the first seven characters of the commit.
func (r *Run) ShortCommit() string { return shortSHA(r.Commit) }

func shortSHA(sha string) string { return sha[:min(7, len(sha))] }

// HasResults reports whether the run produced benchmark results: its status
// is ok or partial. Other runs are never a previous run or a point of a
// history.
func (r *Run) HasResults() bool {
	return r.Status == model.StatusOK || r.Status == model.StatusPartial
}

// runData holds what is read from a run directory, shared by the snapshots
// in which the run has the same change token.
type runData struct {
	st *store.Store
	// objects is nil for a local store, where the operating system caches
	// files.
	objects *objectCache
	id      string
	token   string
	hasLog  bool
	run     *model.Run

	results   lazy[*results]
	functions lazy[*model.FunctionIndex]
	sources   lazy[*model.Sources]
	manifest  lazy[*model.Manifest]
}

type results struct {
	*model.Results
	index map[stats.Key]int
	// files are the short names of the test files that declare the
	// benchmarks of each package, sorted.
	files map[string][]string
}

func (r *Run) loadResults() (*results, error) {
	return r.data.results.get(func() (*results, error) {
		res, err := r.data.st.Results(r.ID)
		if err != nil {
			return nil, err
		}
		out := &results{Results: res, index: make(map[stats.Key]int), files: make(map[string][]string)}
		for i, b := range res.Benchmarks {
			out.index[stats.Key{Package: b.Package, Name: b.Name}] = i
			if b.Test != nil {
				f := path.Base(b.Test.File)
				if !slices.Contains(out.files[b.Package], f) {
					out.files[b.Package] = append(out.files[b.Package], f)
				}
			}
		}
		for _, files := range out.files {
			slices.Sort(files)
		}
		return out, nil
	})
}

// Results returns results.json of the run. The value is shared: callers must
// not modify it.
func (r *Run) Results() (*model.Results, error) {
	res, err := r.loadResults()
	if err != nil {
		return nil, err
	}
	return res.Results, nil
}

// Benchmark returns the position in Results().Benchmarks of the benchmark
// pkg name, or -1 when the run does not have it.
func (r *Run) Benchmark(pkg, name string) (int, error) {
	res, err := r.loadResults()
	if err != nil {
		return 0, err
	}
	i, ok := res.index[stats.Key{Package: pkg, Name: name}]
	if !ok {
		return -1, nil
	}
	return i, nil
}

// TestFiles returns the short names of the test files that declare the
// benchmarks of package pkg, sorted: ["phrase_test.go"].
func (r *Run) TestFiles(pkg string) ([]string, error) {
	res, err := r.loadResults()
	if err != nil {
		return nil, err
	}
	return res.files[pkg], nil
}

// Functions returns functions.json of the run.
func (r *Run) Functions() (*model.FunctionIndex, error) {
	return r.data.functions.get(func() (*model.FunctionIndex, error) { return r.data.st.Functions(r.ID) })
}

// Manifest returns benchmarks.json of the run.
func (r *Run) Manifest() (*model.Manifest, error) {
	return r.data.manifest.get(func() (*model.Manifest, error) { return r.data.st.Manifest(r.ID) })
}

// Sources returns sources.json of the run.
func (r *Run) Sources() (*model.Sources, error) {
	return r.data.sources.get(func() (*model.Sources, error) { return r.data.st.Sources(r.ID) })
}

// Source returns the captured source file at source path p. A path the run
// did not capture returns an error matching fs.ErrNotExist.
func (r *Run) Source(p string) ([]byte, error) {
	src, err := r.Sources()
	if err != nil {
		return nil, err
	}
	sum, ok := src.Files[p]
	if !ok {
		return nil, fmt.Errorf("run %s has no source %s: %w", r.ID, p, fs.ErrNotExist)
	}
	c := r.data.objects
	if c == nil {
		return r.data.st.Blob(sum)
	}
	if b, ok := c.get(sum); ok {
		return b, nil
	}
	b, err := r.data.st.Blob(sum)
	if err == nil {
		c.add(sum, b)
	}
	return b, err
}

// Open opens a file of the run directory by its relative path, such as
// "raw/0001.txt".
func (r *Run) Open(rel string) (io.ReadCloser, error) {
	c := r.data.objects
	if c == nil {
		return r.data.st.OpenFile(r.ID, rel)
	}
	key := fileKey{r.data, rel}
	if b, ok := c.get(key); ok {
		return io.NopCloser(bytes.NewReader(b)), nil
	}
	f, err := r.data.st.OpenFile(r.ID, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read file of run %s: %s: %w", r.ID, rel, err)
	}
	c.add(key, b)
	return io.NopCloser(bytes.NewReader(b)), nil
}

type fileKey struct {
	run *runData
	rel string
}
