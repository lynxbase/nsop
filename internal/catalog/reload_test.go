package catalog

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/store"
)

// TestReloadWhileServing reads runs from the snapshots of a catalog that
// polls without delay while another writer stores runs and rewrites the
// derived files of one, as nsop import and nsop import --reindex do; run
// it with -race.
func TestReloadWhileServing(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(id string, benchmarks int) {
		t.Helper()
		stage, err := st.Stage(id)
		if err != nil {
			t.Fatal(err)
		}
		res := &model.Results{Schema: 1}
		for i := range benchmarks {
			res.Benchmarks = append(res.Benchmarks, model.Benchmark{Package: "pkg/a", Name: "BenchmarkA/" + strings.Repeat("x", i+1), Procs: 8,
				Output: "raw/0001.txt", Metrics: []model.Metric{{Unit: "sec/op", Values: []float64{1}}}})
		}
		run := &model.Run{Schema: 1, ID: id, Kind: model.KindCommit, Commit: strings.Repeat("1", 40), Status: model.StatusOK}
		for name, v := range map[string]any{store.ResultsFile: res, store.FunctionsFile: &model.FunctionIndex{Schema: 1}} {
			if err := stage.WriteJSON(name, v); err != nil {
				t.Fatal(err)
			}
		}
		if err := stage.WriteJSON(store.RunFile, run); err != nil {
			t.Fatal(err)
		}
		if err := stage.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	write("20261206T000000Z-1111111", 3)
	cat, err := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), 0)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	done := make(chan struct{})
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
				}
				snap, err := cat.Snapshot()
				if err != nil {
					t.Error(err)
					return
				}
				for _, r := range snap.Runs() {
					if _, err := r.Results(); err != nil {
						t.Error(err)
					}
					if _, err := r.Functions(); err != nil {
						t.Error(err)
					}
				}
			}
		})
	}
	for i := range 20 {
		write(fmt.Sprintf("20261206T0001%02dZ-2222222", i), 2)
		if err := st.WriteRunJSON("20261206T000000Z-1111111", store.ResultsFile, &model.Results{Schema: 1}); err != nil {
			t.Fatal(err)
		}
		if err := st.Changed("reindex"); err != nil {
			t.Fatal(err)
		}
	}
	close(done)
	wg.Wait()
	snap, err := cat.Reload()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(snap.Runs()); n != 21 {
		t.Errorf("%d runs after the writes, want 21", n)
	}
}
