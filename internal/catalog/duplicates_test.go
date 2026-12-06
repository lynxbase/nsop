package catalog

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/store"
)

// A run of nsop 0.3.0 holds BenchmarkOps/a/b twice: once from the call of
// BenchmarkOps/a, whose name it extends, and once from its own call. The
// catalog serves it once, the one of its own call, with functions.json
// renumbered, and serves the run as stored once it is reindexed.
func TestRunWithBenchmarkTwice(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const id = "20261206T194353Z-0a693a0"
	stage, err := st.Stage(id)
	if err != nil {
		t.Fatal(err)
	}
	sample := func(v float64) []model.Metric {
		return []model.Metric{{Unit: "sec/op", Values: []float64{v}}}
	}
	files := map[string]any{
		store.ResultsFile: &model.Results{Schema: 1, Benchmarks: []model.Benchmark{
			{Package: "pkg/a", Name: "BenchmarkOps/a", Procs: 8, Output: "raw/0001.txt", Metrics: sample(1)},
			{Package: "pkg/a", Name: "BenchmarkOps/a/b", Procs: 8, Output: "raw/0001.txt", Metrics: sample(2)},
			{Package: "pkg/a", Name: "BenchmarkOps/a/b", Procs: 8, Output: "raw/0002.txt", Metrics: sample(3)},
			{Package: "pkg/a", Name: "BenchmarkPlain", Procs: 8, Output: "raw/0003.txt", Metrics: sample(4)},
		}},
		store.FunctionsFile: &model.FunctionIndex{Schema: 1, Measures: [][]int{{0}, {1}, {1}, {}}, Functions: []model.FunctionEntry{
			{Name: "a.run", Uses: []model.FunctionUse{{Benchmark: 0}, {Benchmark: 1}, {Benchmark: 3}}},
			{Name: "a.plain", Uses: []model.FunctionUse{{Benchmark: 3}}},
		}},
		store.RunFile: &model.Run{Schema: 1, ID: id, Kind: model.KindCommit, Commit: strings.Repeat("1", 40), Status: model.StatusOK},
	}
	for _, name := range []string{store.ResultsFile, store.FunctionsFile, store.RunFile} {
		if err := stage.WriteJSON(name, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := stage.Commit(); err != nil {
		t.Fatal(err)
	}
	log := new(syncBuffer)
	cat, err := New(st, slog.New(slog.NewTextHandler(log, nil)), 0)
	if err != nil {
		t.Fatal(err)
	}

	var data *runData
	served := func() (names []string, uses [][]int) {
		t.Helper()
		snap, err := cat.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		run := snap.Runs()[0]
		if run.data == data {
			t.Error("the run was not read again")
		}
		data = run.data
		res, err := run.Results()
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range res.Benchmarks {
			names = append(names, b.Name+" "+b.Output)
		}
		fi, err := run.Functions()
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fi.Functions {
			var u []int
			for _, use := range f.Uses {
				u = append(u, use.Benchmark)
			}
			uses = append(uses, u)
		}
		return names, append(uses, fi.Measures...)
	}
	want := "[BenchmarkOps/a raw/0001.txt BenchmarkOps/a/b raw/0002.txt BenchmarkPlain raw/0003.txt] [[0 2] [2] [0] [1] []]"
	if names, uses := served(); fmt.Sprint(names, uses) != want {
		t.Errorf("served %s, want %s", fmt.Sprint(names, uses), want)
	}
	if !strings.Contains(log.String(), "run holds benchmarks twice; served once") {
		t.Errorf("the server log does not say the run holds benchmarks twice:\n%s", log.String())
	}

	// As nsop import --reindex rewrites it.
	clean := files[store.ResultsFile].(*model.Results)
	clean.Benchmarks = append(clean.Benchmarks[:1], clean.Benchmarks[2:]...)
	if err := st.WriteRunJSON(id, store.ResultsFile, clean); err != nil {
		t.Fatal(err)
	}
	if err := st.WriteRunJSON(id, store.FunctionsFile, &model.FunctionIndex{Schema: 1, Measures: [][]int{{0}, {1}, {}}, Functions: []model.FunctionEntry{
		{Name: "a.run", Uses: []model.FunctionUse{{Benchmark: 0}, {Benchmark: 2}}},
		{Name: "a.plain", Uses: []model.FunctionUse{{Benchmark: 2}}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.Changed("reindex " + id); err != nil {
		t.Fatal(err)
	}
	log.Reset()
	if names, uses := served(); fmt.Sprint(names, uses) != want || strings.Contains(log.String(), "twice") {
		t.Errorf("after the reindex: served %s, want %s; log %s", fmt.Sprint(names, uses), want, log.String())
	}
}

// nsop 0.3.1 and older stored a recursive function under test once per
// recursive call; the catalog serves it once.
func TestRunWithFunctionUnderTestTwice(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const id = "20261206T194353Z-0a693a0"
	stage, err := st.Stage(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		name string
		v    any
	}{
		{store.ResultsFile, &model.Results{Schema: 1, Benchmarks: []model.Benchmark{
			{Package: "pkg/a", Name: "BenchmarkOptimize", Procs: 8, Output: "raw/0001.txt", Metrics: []model.Metric{{Unit: "sec/op", Values: []float64{1}}}},
		}}},
		{store.FunctionsFile, &model.FunctionIndex{Schema: 1, Measures: [][]int{{0, 1, 2, 2}}, Functions: []model.FunctionEntry{
			{Name: "opt.Optimize"}, {Name: "opt.columnPruning"}, {Name: "opt.prune"},
		}}},
		{store.RunFile, &model.Run{Schema: 1, ID: id, Kind: model.KindCommit, Commit: strings.Repeat("1", 40), Status: model.StatusOK}},
	} {
		if err := stage.WriteJSON(f.name, f.v); err != nil {
			t.Fatal(err)
		}
	}
	if err := stage.Commit(); err != nil {
		t.Fatal(err)
	}
	cat, err := New(st, slog.New(slog.DiscardHandler), 0)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := cat.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	fi, err := snap.Runs()[0].Functions()
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(fi.Measures); got != "[[0 1 2]]" {
		t.Errorf("measures %s, want [[0 1 2]]", got)
	}
}

// syncBuffer is a buffer the catalog's goroutines can log to.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func (b *syncBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.b.Reset()
}
