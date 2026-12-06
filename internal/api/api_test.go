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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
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
// benchmark, a failed commit run, and the bundles of extra.
func testServer(t *testing.T, extra ...map[string]string) *httptest.Server {
	t.Helper()
	return newTestServer(t, "", extra...)
}

// newTestServer is testServer with uploads that take uploadToken, off when
// it is empty.
func newTestServer(t *testing.T, uploadToken string, extra ...map[string]string) *httptest.Server {
	t.Helper()
	return resultsServer(t, uploadToken, nil, extra...)
}

// resultsServer is newTestServer with the suite result directories of
// results in the store.
func resultsServer(t *testing.T, uploadToken string, results []string, extra ...map[string]string) *httptest.Server {
	t.Helper()
	return storeServer(t, resultsStore(t, results, extra...), uploadToken)
}

// resultsStore returns the store of resultsServer.
func resultsStore(t *testing.T, results []string, extra ...map[string]string) *store.Store {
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
	im := &importer.Importer{Store: st, Functions: profile.IndexFunctions}
	for _, files := range append(bundles, extra...) {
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
	for _, dir := range results {
		if _, err := suite.Add(st, dir, false); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

// storeServer serves st with uploads that take uploadToken.
func storeServer(t *testing.T, st *store.Store, uploadToken string) *httptest.Server {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cat, err := catalog.New(st, log, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(cat, st, log, uploadToken))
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
	if got := at(t, v, "packages.0.benchmarks.0.samples"); got != 3.0 {
		t.Errorf("samples = %v, want 3", got)
	}
	log := at(t, v, "log").([]any)
	if len(log) != 1 || at(t, v, "log.0.message") != "start\n  continued\nnot a log line" {
		t.Errorf("log = %v", log)
	}

	if got := at(t, v, "log.0.source"); got != "runner" {
		t.Errorf("log.0.source = %v, want runner", got)
	}

	v = getJSON(t, srv, "/runs/f1")
	wantArray(t, v, 0, "packages", "customUnits", "log")
	wantNull(t, v, "summary", "previous", "run.version")
}

func TestLogTextBeforeFirstEvent(t *testing.T) {
	srv := testServer(t, map[string]string{
		"run.json": runJSON("f2", "commit", "", strings.Repeat("4", 40), "", 4, "failed"),
		"log.txt":  "ci: job 42\n2026-02-04T00:00:01Z git fetch\n",
	})
	v := getJSON(t, srv, "/runs/f2")
	wantArray(t, v, 2, "log")
	wantNull(t, v, "log.0.source")
	if got := at(t, v, "log.0.message"); got != "ci: job 42" {
		t.Errorf("log.0.message = %v", got)
	}
	if got := at(t, v, "log.1.source"); got != "git" {
		t.Errorf("log.1.source = %v, want git", got)
	}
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

func TestComparePackageCounts(t *testing.T) {
	srv := testServer(t, profiledBundles(t)...)
	v := getJSON(t, srv, "/compare?base=0.3.0&head=main")
	for path, want := range map[string]float64{"packages.0.slower": 1, "packages.0.faster": 0, "packages.0.changed": 1, "summary.slower": 1} {
		if got := at(t, v, path); got != want {
			t.Errorf("%s = %v, want %v", path, got, want)
		}
	}
}

func TestWrongMethod(t *testing.T) {
	srv := testServer(t)
	for _, tt := range []struct{ method, path, allow string }{
		{http.MethodDelete, "/runs/0.2.0", "GET, HEAD"},
		{http.MethodPost, "/compare", "GET, HEAD"},
		{http.MethodPut, "/runs", "GET, HEAD, POST"},
		{http.MethodPut, "/suites/results", "GET, HEAD, POST"},
		{http.MethodGet, "/nothing", ""},
		{http.MethodPost, "/runs/0.2.0/nothing", ""},
	} {
		req, _ := http.NewRequest(tt.method, srv.URL+Prefix+tt.path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body APIError
		err = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		want := http.StatusMethodNotAllowed
		if tt.allow == "" {
			want = http.StatusNotFound
		}
		if resp.StatusCode != want || resp.Header.Get("Allow") != tt.allow || err != nil || body.Error == "" {
			t.Errorf("%s %s: %s, Allow %q, error %q; want %d, Allow %q", tt.method, tt.path, resp.Status, resp.Header.Get("Allow"), body.Error, want, tt.allow)
		}
	}
}

func TestRepositories(t *testing.T) {
	// A release of another repository with the version of r2, started later.
	other := strings.Replace(runJSON("o1", "release", "0.2.0", strings.Repeat("4", 40), "", 4, "ok"),
		`"module":"example.com/m","github":"o/m"`, `"module":"example.com/other","github":""`, 1)
	srv := testServer(t, map[string]string{
		"run.json":        other,
		"benchmarks.json": manifest,
		"raw/0001.txt":    "BenchmarkPhrase/phrase-8 100 3000 ns/op\nBenchmarkPhrase/phrase-8 100 3100 ns/op\n",
	})

	v := getJSON(t, srv, "/runs")
	wantArray(t, v, 2, "repositories", "shown")
	wantArray(t, v, 4, "runs")
	if got := at(t, v, "repositories.0.slug"); got != "example.com/other" {
		t.Errorf("most recently active repository %v, want example.com/other", got)
	}
	v = getJSON(t, srv, "/runs?repo=O/M")
	wantArray(t, v, 3, "runs")
	if got := at(t, v, "shown.0"); got != "o/m" {
		t.Errorf("shown %v, want o/m", got)
	}

	for path, want := range map[string]string{"/runs/0.2.0": "o1", "/runs/0.2.0?repo=o/m": "r2", "/runs/r2?repo=o/m": "r2"} {
		if got := at(t, getJSON(t, srv, path), "run.id"); got != want {
			t.Errorf("GET %s: run %v, want %s", path, got, want)
		}
	}
	for path, want := range map[string]int{
		"/runs/0.2.0?repo=nope":                   http.StatusNotFound,
		"/runs/r2?repo=example.com/other":         http.StatusNotFound,
		"/compare?base=0.1.0&head=0.2.0":          http.StatusBadRequest,
		"/compare?base=0.1.0&head=0.2.0&repo=o/m": http.StatusOK,
		"/search?q=phrase&repo=nope":              http.StatusNotFound,
	} {
		resp, err := http.Get(srv.URL + Prefix + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s: %s, want %d", path, resp.Status, want)
		}
	}

	v = getJSON(t, srv, "/search?q=phrase")
	wantArray(t, v, 2, "repositories", "runs", "benchmarks")
	repos := []any{at(t, v, "benchmarks.0.run.repo"), at(t, v, "benchmarks.1.run.repo")}
	if !slices.Contains(repos, "o/m") || !slices.Contains(repos, "example.com/other") {
		t.Errorf("benchmark hits in %v, want one in each repository", repos)
	}
	v = getJSON(t, srv, "/search?q=phrase+repo:OTHER&repo=o/m")
	wantArray(t, v, 1, "runs", "benchmarks")
	if got := at(t, v, "runs.0.id"); got != "o1" {
		t.Errorf("repo:other searched %v, want o1", got)
	}
}

func TestLinksWithoutGitHub(t *testing.T) {
	local := func(run string) map[string]string {
		return map[string]string{
			"run.json":        strings.Replace(run, `"module":"example.com/m","github":"o/m"`, `"module":"example.com/local","github":""`, 1),
			"benchmarks.json": manifest,
			"raw/0001.txt":    "BenchmarkPhrase/phrase-8 100 3000 ns/op\nBenchmarkPhrase/phrase-8 100 3100 ns/op\n",
		}
	}
	c5, c6 := strings.Repeat("5", 40), strings.Repeat("6", 40)
	srv := testServer(t, local(runJSON("l1", "release", "0.5.0", c5, "", 5, "ok")), local(runJSON("l2", "release", "0.6.0", c6, c5, 6, "ok")))

	wantNull(t, getJSON(t, srv, "/runs?repo=example.com/local"), "repositories.0.github", "repositories.0.url")
	wantNull(t, getJSON(t, srv, "/runs/0.6.0"), "repo.github", "repo.url", "run.commitUrl")
	wantNull(t, getJSON(t, srv, "/runs/0.6.0/benchmark?pkg=pkg/a&name=BenchmarkPhrase/phrase"), "githubSearchUrl")
	v := getJSON(t, srv, "/compare?base=0.5.0&head=0.6.0")
	wantArray(t, v, 1, "commits")
	wantNull(t, v, "rangeUrl", "commits.0.url")
}
