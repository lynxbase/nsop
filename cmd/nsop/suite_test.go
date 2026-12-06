package main

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
)

const (
	exampleResult = "../../docs/suites/examples/results/lynxdb-26.12.2.9"
	lynxdbCommit  = "e394d3ab395c9349a2d738b6d3d7fcd45acdf3be"
	forkCommit    = "a8d38094607d63c0695c54c53bf56b595a71790e"
)

// TestSuiteImportOfAnotherRepository imports the example result as nsop
// suite run writes it in a fork of the benchmark that holds the suite, at
// the fork's commit, into a store with the run of LynxDB's release.
func TestSuiteImportOfAnotherRepository(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	st, err := store.Open(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	bundle := t.TempDir()
	for name, content := range map[string]string{
		"run.json": `{"schema":1,"id":"20261206T152935Z-e394d3a","kind":"release","status":"ok","version":"26.12.2.9","tag":"v26.12.2.9-stable",
"repo":{"module":"github.com/lynxbase/lynxdb","github":"lynxbase/lynxdb"},"commit":"` + lynxdbCommit + `","branch":"main",
"commitDate":"2026-12-05T11:47:21Z","startedAt":"2026-12-06T15:29:35Z","go":{"version":"go1.27.0","goos":"linux","goarch":"amd64"},
"flags":{"benchtime":"1s","count":1,"benchmem":true,"packages":["./pkg/a"]}}`,
		"benchmarks.json": `{"schema":1,"benchmarks":[{"package":"pkg/a","name":"BenchmarkA","output":"raw/0001.txt","status":"ok"}]}`,
		"raw/0001.txt":    "BenchmarkA-8 100 2000 ns/op\n",
	} {
		p := filepath.Join(bundle, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := (&importer.Importer{Store: st}).Import(bundle); err != nil {
		t.Fatal(err)
	}

	forkDate := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	// What the harness wrote is kept; nsop's default, the fork's short
	// commit, is not.
	for _, c := range []struct{ version, date string }{{"dev", "2026-12-06"}, {"a8d3809", "2026-12-07"}} {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(exampleResult)); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "result.json"))
		if err != nil {
			t.Fatal(err)
		}
		r, err := suite.ParseResult(b)
		if err != nil {
			t.Fatal(err)
		}
		r.Repository, r.System.Version, r.Date = "lynxbase/JSONBench", c.version, c.date
		r.Revision = &suite.Revision{Commit: forkCommit, Branch: "feat/lynxdb-nsop-suite", CommitDate: &forkDate}
		if err := suite.WriteDir(dir, r, nil); err != nil {
			t.Fatal(err)
		}
		if err := cmdSuiteImport([]string{"--data", data, "--repo", "lynxbase/lynxdb", "--commit", lynxdbCommit, "--tag", "v26.12.2.9-stable", dir}); err != nil {
			t.Fatal(err)
		}
	}

	stored, _, err := suite.LoadStored(st)
	if err != nil || len(stored) != 2 {
		t.Fatalf("stored %d results, %v", len(stored), err)
	}
	for i, want := range []string{"dev", "26.12.2.9"} {
		r := stored[i].Result
		got, _ := json.Marshal(struct {
			Repository, Version string
			Revision            *suite.Revision
			Scripts             string
		}{r.Repository, r.System.Version, r.Revision, r.Source.Scripts})
		if want := `{"Repository":"lynxbase/lynxdb","Version":"` + want + `","Revision":{"commit":"` + lynxdbCommit +
			`","tag":"v26.12.2.9-stable","version":"26.12.2.9","branch":"main","commitDate":"2026-12-05T11:47:21Z"},` +
			`"Scripts":"https://github.com/lynxbase/JSONBench/tree/` + forkCommit + `/bench/jsonbench"}`; string(got) != want {
			t.Errorf("stored %s\nwant   %s", got, want)
		}
	}

	// The repository's own result directory is stored as it is.
	if err := cmdSuiteImport([]string{"--data", data, "--repo", "lynxbase/lynxdb", "--commit", lynxdbCommit, "--tag", "v26.12.2.9-stable", exampleResult}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ReadResultFile("20261205-jsonbench-lynxdb-1000m-fc37cc5e", store.ResultFile); err != nil {
		t.Errorf("the example result is not stored under the hash of its file: %v", err)
	}
}

// TestSuiteImportSystemName imports a published ClickBench file and an nsop
// result under a name of their own.
func TestSuiteImportSystemName(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	original := "../../docs/suites/examples/results/clickbench-clickhouse/original.json"
	if err := cmdSuiteImport([]string{"--data", data, "--repo", "lynxbase/lynxdb", "--system", "clickhouse-tuned", "--system-name", "ClickHouse (tuned)", original}); err != nil {
		t.Fatal(err)
	}
	if err := cmdSuiteImport([]string{"--data", data, "--system-name", "LynxDB (nightly)", exampleResult}); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	stored, _, err := suite.LoadStored(st)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, s := range stored {
		names[s.Result.System.Key] = s.Result.System.Name
		if s.Result.Source.Original != "" {
			want, _ := os.ReadFile(original)
			if b, err := st.ReadResultFile(s.ID, s.Result.Source.Original); err != nil || string(b) != string(want) {
				t.Errorf("the original is not stored as published: %v", err)
			}
		}
	}
	if want := map[string]string{"clickhouse-tuned": "ClickHouse (tuned)", "lynxdb": "LynxDB (nightly)"}; !maps.Equal(names, want) {
		t.Errorf("names %v, want %v", names, want)
	}
}

// TestSuiteImportWithoutRun imports a result of another repository at a
// revision the store has no run of.
func TestSuiteImportWithoutRun(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(exampleResult)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := suite.ParseResult(b)
	if err != nil {
		t.Fatal(err)
	}
	r.Repository, r.Revision = "lynxbase/JSONBench", &suite.Revision{Commit: forkCommit, Branch: "feat/lynxdb-nsop-suite"}
	if err := suite.WriteDir(dir, r, nil); err != nil {
		t.Fatal(err)
	}

	stderr := filepath.Join(t.TempDir(), "stderr")
	f, err := os.Create(stderr)
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = f
	err = cmdSuiteImport([]string{"--data", data, "--repo", "lynxbase/lynxdb", "--tag", "v26.12.2.9-stable", dir})
	os.Stderr = saved
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(stderr)
	if want := "nsop: warning: " + dir + ": no run of v26.12.2.9-stable in " + data + ": the result is stored without branch and commit date"; !strings.HasPrefix(string(got), want) {
		t.Errorf("stderr %q, want it to start with %q", got, want)
	}
}
