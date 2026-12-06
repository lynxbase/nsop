// Package importer imports run bundles into the results store and rebuilds
// the files it derives from them.
package importer

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/lynxbase/nsop/internal/bench"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/store"
)

// FunctionsFunc builds functions.json of a run. open reads a file of the
// run directory by its relative path; source reads a captured source file
// by source path.
type FunctionsFunc func(run *model.Run, results *model.Results,
	open func(path string) (io.ReadCloser, error),
	source func(path string) ([]byte, error)) (*model.FunctionIndex, error)

// sourcesDir holds the captured source files in a bundle, each at its source
// path.
const sourcesDir = "sources"

// Importer imports bundles into Store.
type Importer struct {
	Store *store.Store
	// Functions builds functions.json. When nil, none is written.
	Functions FunctionsFunc
}

// Imported describes a run the importer wrote.
type Imported struct {
	Run *model.Run
	// Benchmarks is the number of benchmarks in results.json, 0 for a run
	// without a manifest.
	Benchmarks int
}

// Import imports the bundle in directory dir. A run with the same id is
// replaced as a whole. A bundle that fails validation returns an
// *InvalidBundleError.
func (im *Importer) Import(dir string) (*Imported, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("import %s: %w", dir, err)
	}
	defer root.Close()
	b, err := readBundle(root)
	if err != nil {
		return nil, fmt.Errorf("import %s: %w", dir, err)
	}
	imp, err := im.importBundle(b)
	if err != nil {
		return nil, fmt.Errorf("import %s: run %s: %w", dir, b.run.ID, err)
	}
	return imp, nil
}

func (im *Importer) importBundle(b *bundle) (*Imported, error) {
	// Blobs first: they are shared and content-addressed, so they are
	// harmless when the import fails later.
	var sources *model.Sources
	if fi, err := b.root.Stat(sourcesDir); err == nil && fi.IsDir() {
		sources = &model.Sources{Schema: model.SchemaVersion, Files: map[string]string{}}
		err := walkFiles(b.root, sourcesDir, func(rel string) error {
			f, err := b.root.Open(rel)
			if err != nil {
				return err
			}
			defer f.Close()
			sum, err := im.Store.PutBlob(f)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			sources.Files[strings.TrimPrefix(rel, sourcesDir+"/")] = sum
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	// The derived files are built from the bundle before the run is
	// staged, so a bundle that does not parse leaves the store as it was.
	imp := &Imported{Run: b.run}
	var results *model.Results
	var functions *model.FunctionIndex
	if b.manifest != nil {
		open := func(rel string) (io.ReadCloser, error) { return b.root.Open(rel) }
		readSource := func(p string) ([]byte, error) {
			if sources == nil || sources.Files[p] == "" {
				return nil, fmt.Errorf("source %s: %w", p, fs.ErrNotExist)
			}
			return b.root.ReadFile(sourcesDir + "/" + p)
		}
		var err error
		if results, functions, err = im.derive(b.run, b.manifest, sources, open, readSource); err != nil {
			return nil, err
		}
		imp.Benchmarks = len(results.Benchmarks)
	}

	st, err := im.Store.Stage(b.run.ID)
	if err != nil {
		return nil, err
	}
	defer st.Discard()
	if err := st.WriteFile(store.RunFile, bytes.NewReader(b.runJSON)); err != nil {
		return nil, err
	}
	for _, name := range []string{store.ManifestFile, store.LogFile} {
		if err := copyFile(b.root, name, st); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	for _, dir := range []string{store.RawDir, store.ProfilesDir} {
		err := walkFiles(b.root, dir, func(rel string) error { return copyFile(b.root, rel, st) })
		if err != nil {
			return nil, err
		}
	}
	if sources != nil {
		if err := st.WriteJSON(store.SourcesFile, sources); err != nil {
			return nil, err
		}
	}
	if results != nil {
		if err := st.WriteJSON(store.ResultsFile, results); err != nil {
			return nil, err
		}
	}
	if functions != nil {
		if err := st.WriteJSON(store.FunctionsFile, functions); err != nil {
			return nil, err
		}
	}
	if err := st.Commit(); err != nil {
		return nil, err
	}
	return imp, nil
}

// Reindex rebuilds results.json and functions.json of run id from the files
// the runner wrote and the stored sources. A run without a manifest is left
// as it is.
func (im *Importer) Reindex(id string) (*Imported, error) {
	run, err := im.Store.Run(id)
	if err != nil {
		return nil, fmt.Errorf("reindex: %w", err)
	}
	imp := &Imported{Run: run}
	manifest, err := im.Store.Manifest(id)
	if errors.Is(err, fs.ErrNotExist) {
		return imp, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reindex: %w", err)
	}
	sources, err := im.Store.Sources(id)
	if errors.Is(err, fs.ErrNotExist) {
		sources = nil
	} else if err != nil {
		return nil, fmt.Errorf("reindex: %w", err)
	}
	open := func(rel string) (io.ReadCloser, error) { return im.Store.OpenFile(id, rel) }
	readSource := func(p string) ([]byte, error) {
		if sources == nil {
			return nil, fmt.Errorf("source %s: %w", p, fs.ErrNotExist)
		}
		sum, ok := sources.Files[p]
		if !ok {
			return nil, fmt.Errorf("source %s: %w", p, fs.ErrNotExist)
		}
		return im.Store.Blob(sum)
	}
	results, functions, err := im.derive(run, manifest, sources, open, readSource)
	if err != nil {
		return nil, fmt.Errorf("reindex run %s: %w", id, err)
	}
	if err := im.Store.WriteRunJSON(id, store.ResultsFile, results); err != nil {
		return nil, fmt.Errorf("reindex: %w", err)
	}
	if functions != nil {
		if err := im.Store.WriteRunJSON(id, store.FunctionsFile, functions); err != nil {
			return nil, fmt.Errorf("reindex: %w", err)
		}
	}
	if err := im.Store.Changed("reindex " + id); err != nil {
		return nil, fmt.Errorf("reindex: %w", err)
	}
	imp.Benchmarks = len(results.Benchmarks)
	return imp, nil
}

// derive builds results.json and, with im.Functions set, functions.json.
// open reads a file of the run directory, readSource a captured source file.
func (im *Importer) derive(run *model.Run, manifest *model.Manifest, sources *model.Sources,
	open func(string) (io.ReadCloser, error), readSource func(string) ([]byte, error)) (*model.Results, *model.FunctionIndex, error) {
	results, err := buildResults(run, manifest, sources, open, readSource)
	if err != nil {
		return nil, nil, err
	}
	if im.Functions == nil {
		return results, nil, nil
	}
	fi, err := im.Functions(run, results, open, readSource)
	if err != nil {
		return nil, nil, fmt.Errorf("build %s: %w", store.FunctionsFile, err)
	}
	return results, fi, nil
}

// buildResults parses the output of every manifest entry with status ok. A
// benchmark with an entry of its own is taken from that entry's output only:
// go test runs every benchmark whose name extends the pattern's, so the call
// for "BenchmarkA/b" also prints "BenchmarkA/b/c". Benchmarks are sorted by
// package, then in manifest order.
func buildResults(run *model.Run, manifest *model.Manifest, sources *model.Sources,
	open func(string) (io.ReadCloser, error), readSource func(string) ([]byte, error)) (*model.Results, error) {
	results := &model.Results{Schema: model.SchemaVersion, Benchmarks: []model.Benchmark{}}
	tests := map[string]map[string]model.Location{} // package → Benchmark function → declaration
	type benchmark struct{ pkg, name string }
	entries := map[benchmark]bool{}
	for _, e := range manifest.Benchmarks {
		entries[benchmark{e.Package, e.Name}] = true
	}
	for _, e := range manifest.Benchmarks {
		if e.Status != model.EntryOK {
			continue
		}
		f, err := open(e.Output)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", e.Package, e.Name, err)
		}
		bs, err := bench.Parse(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", e.Package, e.Name, err)
		}
		funcs, ok := tests[e.Package]
		if !ok {
			funcs, err = benchmarkFuncs(run.Repo.Module, e.Package, sources, readSource)
			if err != nil {
				return nil, err
			}
			tests[e.Package] = funcs
		}
		for _, b := range bs {
			// go test adds no -procs suffix with GOMAXPROCS 1, so a
			// trailing "-8" is part of the name.
			if run.GOMAXPROCS == 1 && b.Procs != 1 {
				b.Name, b.Procs = b.Name+"-"+strconv.Itoa(b.Procs), 1
			}
			if b.Name != e.Name && entries[benchmark{e.Package, b.Name}] {
				continue
			}
			b.Package = e.Package
			b.Output = e.Output
			b.Profiles = e.Profiles
			parent, _ := bench.SplitName(b.Name)
			if loc, ok := funcs[parent]; ok {
				b.Test = &loc
			}
			results.Benchmarks = append(results.Benchmarks, b)
		}
	}
	slices.SortStableFunc(results.Benchmarks, func(a, b model.Benchmark) int {
		return strings.Compare(a.Package, b.Package)
	})
	return results, nil
}

// benchmarkFuncs finds the Benchmark functions in the captured _test.go
// files of package pkg of module.
func benchmarkFuncs(module, pkg string, sources *model.Sources, readSource func(string) ([]byte, error)) (map[string]model.Location, error) {
	funcs := map[string]model.Location{}
	if module == "" || sources == nil {
		return funcs, nil
	}
	dir := module
	if pkg != "." {
		dir = module + "/" + pkg
	}
	var files []string
	for p := range sources.Files {
		if path.Dir(p) == dir && strings.HasSuffix(p, "_test.go") {
			files = append(files, p)
		}
	}
	slices.Sort(files)
	for _, p := range files {
		src, err := readSource(p)
		if err != nil {
			return nil, err
		}
		decls, err := bench.Funcs(p, src)
		if err != nil {
			return nil, err
		}
		for _, f := range decls {
			if _, dup := funcs[f.Name]; !dup {
				funcs[f.Name] = f.Loc
			}
		}
	}
	return funcs, nil
}

// copyFile copies regular file rel of root to the same path in st.
func copyFile(root *os.Root, rel string, st *store.Stage) error {
	fi, err := root.Lstat(rel)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s: not a regular file", rel)
	}
	f, err := root.Open(rel)
	if err != nil {
		return err
	}
	defer f.Close()
	return st.WriteFile(rel, f)
}

// walkFiles calls fn with the slash-separated path of every regular file
// below dir of root. A missing dir has no files; links and other special
// files are an error.
func walkFiles(root *os.Root, dir string, fn func(rel string) error) error {
	err := fs.WalkDir(root.FS(), dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir():
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("%s: not a regular file", p)
		}
		return fn(p)
	})
	if errors.Is(err, fs.ErrNotExist) {
		if _, serr := root.Stat(dir); errors.Is(serr, fs.ErrNotExist) {
			return nil
		}
	}
	return err
}
