package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/store"
)

// BenchmarkListRuns serves GET /runs over a store of 20 repositories with
// 50 runs each, ten releases and 40 nightlies, once the results are read
// and the comparisons made.
func BenchmarkListRuns(b *testing.B) {
	st, err := store.Open(context.Background(), filepath.Join(b.TempDir(), "data"))
	if err != nil {
		b.Fatal(err)
	}
	im := &importer.Importer{Store: st}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for repo := range 20 {
		var parent *model.Run
		for i := range 50 {
			n := repo*50 + i
			started := start.Add(time.Duration(n) * time.Minute)
			commit := fmt.Sprintf("%040x", n+1)
			run := &model.Run{
				Schema: model.SchemaVersion, ID: started.Format("20060102T150405Z") + "-" + commit[:7],
				Kind: model.KindNightly, Branch: "main", Commit: commit, CommitDate: started, StartedAt: started,
				Repo:   model.Repo{Module: fmt.Sprintf("example.com/org/repo%d", repo)},
				Status: model.StatusOK, Flags: model.Flags{Benchtime: "1s", Count: 3, Packages: []string{"./pkg/a"}},
			}
			if i%5 == 0 {
				run.Kind, run.Version, run.Tag, run.ReleaseDate = model.KindRelease, fmt.Sprintf("1.%d.0", i/5), fmt.Sprintf("v1.%d.0", i/5), &started
			}
			if parent != nil {
				run.Parent = &model.ReleaseRef{Tag: parent.Tag, Version: parent.Version, Commit: parent.Commit}
				run.Commits = []model.Commit{{SHA: commit, Subject: "perf: faster", Date: started}}
			}
			if run.Kind == model.KindRelease {
				parent = run
			}
			runJSON, err := json.Marshal(run)
			if err != nil {
				b.Fatal(err)
			}
			ns := 1000 + n%7
			files := map[string]string{
				"run.json":        string(runJSON),
				"benchmarks.json": manifest,
				"raw/0001.txt": fmt.Sprintf("BenchmarkPhrase/phrase-8 100 %d ns/op\nBenchmarkPhrase/phrase-8 100 %d ns/op\nBenchmarkPhrase/phrase-8 100 %d ns/op\n",
					ns, ns+10, ns+20),
			}
			dir := b.TempDir()
			for name, content := range files {
				p := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					b.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
					b.Fatal(err)
				}
			}
			if _, err := im.Import(dir); err != nil {
				b.Fatal(err)
			}
		}
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cat, err := catalog.New(st, log, time.Hour)
	if err != nil {
		b.Fatal(err)
	}
	srv := New(cat, st, log, "")
	req := httptest.NewRequest(http.MethodGet, Prefix+"/runs", nil)
	srv.ServeHTTP(httptest.NewRecorder(), req)
	for b.Loop() {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("GET /runs: %d %s", rec.Code, rec.Body)
		}
	}
}
