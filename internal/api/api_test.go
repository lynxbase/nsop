package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/store"
)

const testSource = `package a

import "testing"

func BenchmarkPhrase(b *testing.B) {
	b.Run("phrase", func(b *testing.B) {
		for b.Loop() {
		}
	})
}

func BenchmarkWords(b *testing.B) {
	for b.Loop() {
	}
}
`

func runJSON(id, kind, version, commit, parent string, date int, status string) string {
	extra := ""
	if version != "" {
		extra += `,"version":"` + version + `","tag":"v` + version + `","releaseDate":"2026-01-0` + strconv.Itoa(date) + `T00:00:00Z"`
	}
	if parent != "" {
		extra += `,"parent":{"tag":"v0.1.0","version":"0.1.0","commit":"` + parent + `"},"commits":[{"sha":"` + commit +
			`","subject":"perf: faster phrases","date":"2026-01-02T00:00:00Z","files":["pkg/a/phrase.go"]}]`
	}
	return `{"schema":1,"id":"` + id + `","kind":"` + kind + `","status":"` + status + `"` + extra + `,
"repo":{"module":"example.com/m","github":"o/m"},"commit":"` + commit + `",
"startedAt":"2026-02-0` + strconv.Itoa(date) + `T00:00:00Z","go":{"version":"go1.27.0","goos":"linux","goarch":"amd64"},
"flags":{"benchtime":"1s","count":3,"benchmem":true,"packages":["./pkg/a"]}}`
}

const manifest = `{"schema":1,"benchmarks":[{"package":"pkg/a","name":"BenchmarkPhrase","output":"raw/0001.txt","status":"ok"}]}`

// testServer builds a store with two releases, the second adding a
// benchmark, and a failed commit run.
func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	c1, c2 := strings.Repeat("1", 40), strings.Repeat("2", 40)
	bundles := []map[string]string{{
		"run.json":        runJSON("r1", "release", "0.1.0", c1, "", 1, "ok"),
		"benchmarks.json": manifest,
		"raw/0001.txt": "BenchmarkPhrase/phrase-8 100 2000 ns/op 0 B/op 0 allocs/op\n" +
			"BenchmarkPhrase/phrase-8 100 2100 ns/op 0 B/op 0 allocs/op\nBenchmarkPhrase/phrase-8 100 2050 ns/op 0 B/op 0 allocs/op\n",
	}, {
		"run.json":        runJSON("r2", "release", "0.2.0", c2, c1, 2, "ok"),
		"benchmarks.json": manifest,
		"log.txt":         "2026-02-02T00:00:00Z runner start\n  continued\nnot a log line\n",
		"raw/0001.txt": "BenchmarkPhrase/phrase-8 100 1000 ns/op 0 B/op 0 allocs/op 3 values\n" +
			"BenchmarkPhrase/phrase-8 100 1100 ns/op 0 B/op 0 allocs/op 3 values\nBenchmarkPhrase/phrase-8 100 1050 ns/op 0 B/op 0 allocs/op 3 values\n" +
			"BenchmarkWords-8 50 9000 ns/op\nBenchmarkWords-8 50 9100 ns/op\nBenchmarkWords-8 50 9200 ns/op\n",
		"sources/example.com/m/pkg/a/a_test.go": testSource,
	}, {
		"run.json": runJSON("f1", "commit", "", strings.Repeat("3", 40), "", 3, "failed"),
	}}
	im := &importer.Importer{Store: st}
	for _, files := range bundles {
		dir := t.TempDir()
		for name, content := range files {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := im.Import(dir); err != nil {
			t.Fatal(err)
		}
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cat, err := catalog.New(st, log, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(cat, st, log, ""))
	t.Cleanup(srv.Close)
	return srv
}

func getJSON(t *testing.T, srv *httptest.Server, path string) map[string]any {
	t.Helper()
	resp, err := http.Get(srv.URL + Prefix + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("GET %s: %s %s", path, resp.Status, b)
	}
	var v map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	return v
}

// at follows a path of object keys and array indexes, "packages.0.files".
// It fails when a key is absent: a null must be present as null.
func at(t *testing.T, v any, path string) any {
	t.Helper()
	for _, k := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			var ok bool
			if v, ok = x[k]; !ok {
				t.Fatalf("%s: no key %q", path, k)
			}
		case []any:
			i, err := strconv.Atoi(k)
			if err != nil || i >= len(x) {
				t.Fatalf("%s: no index %q in an array of %d", path, k, len(x))
			}
			v = x[i]
		default:
			t.Fatalf("%s: %q of a %T", path, k, v)
		}
	}
	return v
}

func wantNull(t *testing.T, v any, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if got := at(t, v, p); got != nil {
			t.Errorf("%s = %v, want null", p, got)
		}
	}
}

// wantArray checks that each path holds an array, never null, of length n
// (any length when n < 0).
func wantArray(t *testing.T, v any, n int, paths ...string) {
	t.Helper()
	for _, p := range paths {
		a, ok := at(t, v, p).([]any)
		if !ok {
			t.Errorf("%s = %v, want an array", p, at(t, v, p))
		} else if n >= 0 && len(a) != n {
			t.Errorf("%s has %d elements, want %d", p, len(a), n)
		}
	}
}

func TestRunsNulls(t *testing.T) {
	srv := testServer(t)
	v := getJSON(t, srv, "/runs")
	if got := at(t, v, "runs.0.id"); got != "f1" {
		t.Fatalf("newest run %v, want f1", got)
	}
	// The first release has nothing to compare with.
	wantNull(t, v, "runs.2.previous", "runs.2.geomeanPct", "runs.2.faster", "runs.2.slower", "runs.2.failure", "runs.2.branch")
	if got := at(t, v, "runs.1.faster"); got != 0.0 {
		t.Errorf("runs.1.faster = %v, want 0", got)
	}
}

func TestRunDetailShapes(t *testing.T) {
	srv := testServer(t)
	v := getJSON(t, srv, "/runs/0.2.0")
	wantArray(t, v, 2, "historyRuns", "packages.0.benchmarks.0.history", "packages.0.benchmarks.1.history")
	wantArray(t, v, 1, "packages.0.files", "packages.0.benchmarks.0.custom", "customUnits")
	wantArray(t, v, 0, "packages.0.benchmarks.0.profiles", "packages.0.benchmarks.1.custom")
	// Three samples give no interval; BenchmarkWords is new in 0.2.0 and
	// has no B/op; no functions.json means no src.
	wantNull(t, v, "packages.0.benchmarks.0.ciPct", "packages.0.benchmarks.1.delta",
		"packages.0.benchmarks.1.bytesPerOp", "packages.0.benchmarks.1.history.0",
		"packages.0.benchmarks.0.src", "run.machine.type", "run.finishedAt", "run.durationSec")
	if got := at(t, v, "packages.0.benchmarks.0.delta.pct").(float64); got > -40 || got < -60 {
		t.Errorf("delta.pct = %v, want about -50 (a percentage)", got)
	}
	log := at(t, v, "log").([]any)
	if len(log) != 1 || at(t, v, "log.0.message") != "start\n  continued\nnot a log line" {
		t.Errorf("log = %v", log)
	}

	v = getJSON(t, srv, "/runs/f1")
	wantArray(t, v, 0, "packages", "customUnits", "log")
	wantNull(t, v, "summary", "previous", "run.version")
}

func TestBenchmarkDetailShapes(t *testing.T) {
	srv := testServer(t)
	v := getJSON(t, srv, "/runs/0.2.0/benchmark?pkg=pkg/a&name=BenchmarkWords")
	wantArray(t, v, 0, "siblings", "steps", "measures")
	wantArray(t, v, 2, "history", "historyRuns")
	wantNull(t, v, "sub", "caseLine", "vsPrevious", "vsOldest", "inputBytes", "distributions.0.base")
	wantArray(t, v, 1, "loop")

	v = getJSON(t, srv, "/runs/0.2.0/benchmark?pkg=pkg/a&name=BenchmarkPhrase/phrase")
	wantArray(t, v, 1, "siblings")
	wantArray(t, v, 3, "distributions.0.base", "distributions.0.head")
	if got := at(t, v, "caseLine.link.line"); got != 6.0 {
		t.Errorf("caseLine.link.line = %v, want 6", got)
	}
	if got := at(t, v, "command"); got != "go test -run '^$' -bench '^BenchmarkPhrase$/^phrase$' -benchmem -count 3 -cpuprofile cpu.pprof ./pkg/a" {
		t.Errorf("command = %v", got)
	}
}

func TestCompareAndSearchShapes(t *testing.T) {
	srv := testServer(t)
	v := getJSON(t, srv, "/compare?base=0.1.0&head=0.2.0")
	wantArray(t, v, 1, "commits", "onlyHead", "packages.0.rows")
	wantArray(t, v, 0, "onlyBase", "packages.0.rows.0.profiles")
	wantArray(t, v, 3, "packages.0.rows.0.base.values")

	v = getJSON(t, srv, "/compare?base=0.2.0&head=0.1.0")
	wantNull(t, v, "commits")

	v = getJSON(t, srv, "/search?q=")
	wantArray(t, v, 0, "benchmarks", "functions", "commits", "parsed.terms", "parsed.filters")
	wantNull(t, v, "parsed.error")

	v = getJSON(t, srv, "/search?q=faster&in=0.2.0")
	wantArray(t, v, 1, "commits", "commits.0.matches")
	if rel, before := at(t, v, "commits.0.release.ref"), at(t, v, "commits.0.before.ref"); rel != "0.2.0" || before != "0.1.0" {
		t.Errorf("release %v, before %v, want 0.2.0 and 0.1.0", rel, before)
	}
}
