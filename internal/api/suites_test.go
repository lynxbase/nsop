package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"github.com/lynxbase/nsop/internal/store"
)

// exampleResult is the result directory of docs/suites/examples whose ID is
// exampleResultID.
const (
	exampleResult   = "../../docs/suites/examples/results/lynxdb-26.12.2.9"
	exampleResultID = "20261205-jsonbench-lynxdb-1000m-fc37cc5e"
)

// exampleEnv is the environment of the example results.
const exampleEnv = `{"machineType":"m6i.8xlarge","cpu":"Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz","cores":32,` +
	`"memoryBytes":133984256000,"os":"linux","arch":"amd64"}`

// lynxdbRun is a bundle of a run of lynxbase/lynxdb in the environment of
// env on day date of December 2026: a release of version, or a commit run
// when version is empty.
func lynxdbRun(id, version, commit, env string, date int) map[string]string {
	release := `"kind":"commit",`
	if version != "" {
		release = fmt.Sprintf(`"kind":"release","version":%q,"tag":"v%s-stable","releaseDate":"2026-12-%02dT00:00:00Z",`, version, version, date)
	}
	return map[string]string{
		"run.json": fmt.Sprintf(`{"schema":1,"id":%q,%s"status":"ok","repo":{"module":"github.com/lynxbase/lynxdb","github":"lynxbase/lynxdb"},
"commit":%q,"startedAt":"2026-12-%02dT01:00:00Z","environment":%s,
"go":{"version":"go1.27.0","goos":"linux","goarch":"amd64"},"flags":{"benchtime":"1s","count":3,"packages":["./pkg/a"]}}`, id, release, commit, date, env),
		"benchmarks.json": manifest,
		"raw/0001.txt":    "BenchmarkPhrase/phrase-8 100 2000 ns/op\nBenchmarkPhrase/phrase-8 100 2100 ns/op\nBenchmarkPhrase/phrase-8 100 2050 ns/op\n",
	}
}

// olderResult writes the example LynxDB result as one of 26.12.1.106, a day
// earlier, with a CPU profile of q2, and returns its directory.
func olderResult(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	err := filepath.WalkDir(exampleResult, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(exampleResult, p)
		if rel == "result.json" {
			b = []byte(strings.NewReplacer(
				"26.12.2.9", "26.12.1.106",
				"e394d3ab395c9349a2d738b6d3d7fcd45acdf3be", strings.Repeat("b", 40),
				"2026-12-05", "2026-12-04",
				`"explain": "files/q2.explain.txt"`, `"explain": "files/q2.explain.txt", "profile": "files/q2.cpu.pprof"`,
			).Replace(string(b)))
		}
		out := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "files", "q2.cpu.pprof"), testProfile(t, "cpu", "nanoseconds"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// suitesServer serves the store of testServer with the three example suite
// results of lynxbase/lynxdb (LynxDB 26.12.2.9, ClickHouse 25.11 and
// VictoriaLogs 1.38 on JSONBench 1000m), the LynxDB result again as one of
// 26.12.1.106 with a profile (olderResult), the release runs that the two
// LynxDB results match, a commit run of 26.12.2.9's commit in another
// environment and a release without results.
func suitesServer(t *testing.T) *httptest.Server {
	t.Helper()
	return storeServer(t, suitesStore(t), "")
}

// suitesStore returns the store of suitesServer.
func suitesStore(t *testing.T) *store.Store {
	t.Helper()
	dir := filepath.Dir(exampleResult)
	return resultsStore(t,
		[]string{exampleResult, olderResult(t), filepath.Join(dir, "clickhouse-25.11"), filepath.Join(dir, "victorialogs-1.38")},
		lynxdbRun("l3", "26.12.2.9", "e394d3ab395c9349a2d738b6d3d7fcd45acdf3be", exampleEnv, 5),
		lynxdbRun("l2", "26.12.1.106", strings.Repeat("b", 40), exampleEnv, 4),
		lynxdbRun("l1", "26.11.1.896", strings.Repeat("a", 40), `{"machineType":"c7a.4xlarge"}`, 3),
		lynxdbRun("c1", "", "e394d3ab395c9349a2d738b6d3d7fcd45acdf3be", `{"machineType":"c7a.4xlarge"}`, 6),
	)
}

// resultArchive packs the files of the example result under top, a
// directory name or "", with the contents of replace instead of its own.
func resultArchive(t *testing.T, top string, replace map[string]string) []byte {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(exampleResult, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(exampleResult, p)
		b, err := os.ReadFile(p)
		files[filepath.ToSlash(filepath.Join(top, rel))] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range replace {
		files[filepath.ToSlash(filepath.Join(top, name))] = content
	}
	return bundleArchive(t, files)
}

// resultWith is the example's result.json with old replaced by new.
func resultWith(t *testing.T, old, new string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(exampleResult, "result.json"))
	if err != nil || !bytes.Contains(b, []byte(old)) {
		t.Fatalf("result.json without %s: %v", old, err)
	}
	return map[string]string{"result.json": strings.Replace(string(b), old, new, 1)}
}

func TestUploadResult(t *testing.T) {
	srv := newTestServer(t, "secret")
	for _, c := range []struct {
		name   string
		body   []byte
		status int
		want   string
	}{
		{"in a directory", resultArchive(t, "lynxdb", nil), http.StatusCreated, `{"id":"20261205-jsonbench-lynxdb-1000m-fc37cc5e","stored":true}`},
		{"no result.json", bundleArchive(t, map[string]string{"log.txt": "x"}), http.StatusBadRequest, "no result.json"},
		{"no result.json in the directory", bundleArchive(t, map[string]string{"result/log.txt": "x"}), http.StatusBadRequest, "no result.json"},
		{"invalid result", resultArchive(t, "", resultWith(t, `"status": "ok"`, `"status": "done"`)),
			http.StatusBadRequest, `status: \"done\" is not ok, partial or failed`},
		{"result.json not JSON", resultArchive(t, "", map[string]string{"result.json": "{"}), http.StatusBadRequest, "not valid JSON"},
		{"a file it does not name", resultArchive(t, "", map[string]string{"notes.md": "x"}),
			http.StatusBadRequest, "notes.md: is not a file of a result directory"},
	} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+Prefix+"/suites/results", bytes.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer secret")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.status || !strings.Contains(string(b), c.want) {
			t.Errorf("%s: %d %s, want %d with %s", c.name, resp.StatusCode, b, c.status, c.want)
		}
	}
}

// TestConcurrentUploads sends uploads of one result at once, and uploads
// of two results of one slot and date at once, to a directory store and
// to a bucket.
func TestConcurrentUploads(t *testing.T) {
	same := resultArchive(t, "", nil)
	a := resultArchive(t, "", resultWith(t, "0.316,", "0.317,"))
	b := resultArchive(t, "", resultWith(t, "0.316,", "0.318,"))
	for _, c := range []struct {
		name   string
		bodies [][]byte
		want   string
	}{
		{"one result four times", [][]byte{same, same, same, same}, "[200 200 200 201]"},
		{"two results of one slot", [][]byte{a, b}, "[201 409]"},
	} {
		for _, kind := range []string{"directory", "bucket"} {
			st := resultsStore(t, nil)
			if kind == "bucket" {
				st, _ = onBucket(t, st)
			}
			srv := storeServer(t, st, "secret")
			codes := make([]string, len(c.bodies))
			var wg sync.WaitGroup
			for i, body := range c.bodies {
				wg.Go(func() {
					req, _ := http.NewRequest(http.MethodPost, srv.URL+Prefix+"/suites/results", bytes.NewReader(body))
					req.Header.Set("Authorization", "Bearer secret")
					resp, err := http.DefaultClient.Do(req)
					if err != nil {
						t.Error(err)
						return
					}
					b, _ := io.ReadAll(resp.Body)
					resp.Body.Close()
					codes[i] = strconv.Itoa(resp.StatusCode)
					if resp.StatusCode == http.StatusOK && !strings.Contains(string(b), `"stored":false`) {
						t.Errorf("%s on a %s: 200 %s, want stored false", c.name, kind, b)
					}
				})
			}
			wg.Wait()
			slices.Sort(codes)
			if fmt.Sprint(codes) != c.want {
				t.Errorf("%s on a %s: %v, want %s", c.name, kind, codes, c.want)
			}
			if ids, _ := st.ResultIDs(); len(ids) != 1 {
				t.Errorf("%s on a %s: the store holds %v, want one result", c.name, kind, ids)
			}
		}
	}
}

// TestResultFileLinkOut asks for a file of a stored result that is a
// symbolic link out of the store.
func TestResultFileLinkOut(t *testing.T) {
	st := suitesStore(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(st.String(), "suites", exampleResultID, "files", "out.txt")); err != nil {
		t.Fatal(err)
	}
	srv := storeServer(t, st, "")
	resp, err := http.Get(srv.URL + Prefix + "/suites/jsonbench/results/" + exampleResultID + "/files/out.txt")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || strings.Contains(string(b), "secret") {
		t.Errorf("GET a link out of the store: %s %s, want 404", resp.Status, b)
	}
}

// TestUnscorableResultLeftOut serves a store holding a result whose load
// time no score can take, written there without the validation of nsop.
func TestUnscorableResultLeftOut(t *testing.T) {
	st := suitesStore(t)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(exampleResult), "clickhouse-25.11", "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.Replace(bytes.Replace(b, []byte(`"key": "clickhouse"`), []byte(`"key": "duckdb"`), 1), []byte(`"seconds": 5868`), []byte(`"seconds": -1`), 1)
	if err := st.AddResult("20261130-jsonbench-duckdb-1000m-00000000", t.TempDir(), b); err != nil {
		t.Fatal(err)
	}
	srv := storeServer(t, st, "")
	if systems := fmt.Sprint(at(t, getJSON(t, srv, "/suites/jsonbench"), "systems")); strings.Contains(systems, "duckdb") {
		t.Errorf("systems %s, want the result of duckdb left out", systems)
	}
}

func TestSuiteAnswers(t *testing.T) {
	srv := suitesServer(t)
	v := getJSON(t, srv, "/suites/jsonbench")
	var got []string
	for i := range 3 {
		r := at(t, v, "ranked."+strconv.Itoa(i))
		got = append(got, fmt.Sprintf("%v ×%.2f %v", at(t, r, "result.system"), at(t, r, "scores.combined"), at(t, r, "place")))
	}
	if want := "clickhouse ×1.54 1, lynxdb ×1.80 2, victorialogs ×2.99 3"; strings.Join(got, ", ") != want {
		t.Errorf("ranked: %s, want %s", strings.Join(got, ", "), want)
	}
	if run, matched := at(t, v, "ranked.1.result.revision.run.ref"), at(t, v, "ranked.1.result.revision.matched"); run != "26.12.2.9" || matched != true {
		t.Errorf("run of the LynxDB result: %v, matched %v; want 26.12.2.9, true", run, matched)
	}
	if spec := at(t, v, "machine.spec"); spec != "32 cores, 125 GiB, gp3 1.5 TB" {
		t.Errorf("machine spec %v", spec)
	}
	if got, want := at(t, v, "ranked.1.result.source.scripts"), "https://github.com/lynxbase/lynxdb/tree/e394d3ab395c9349a2d738b6d3d7fcd45acdf3be/bench/jsonbench"; got != want {
		t.Errorf("scripts of the LynxDB result %v, want %s", got, want)
	}
	// Without a run, the store does not know the repository's GitHub name.
	aloneSrv := storeServer(t, resultsStore(t, []string{exampleResult}), "")
	alone := getJSON(t, aloneSrv, "/suites/jsonbench")
	if got := at(t, alone, "ranked.0.result.source.scripts"); got != nil {
		t.Errorf("scripts of a result of a repository without runs %v, want null", got)
	}
	// ClickHouse has no result there, and its text is still in the language
	// and with the source that the suite declares.
	if got, want := fmt.Sprint(at(t, getJSON(t, aloneSrv, "/suites/jsonbench/queries/q2"), "texts.1")),
		"map[language:SQL source:https://github.com/ClickHouse/ClickBench/blob/main/json/clickhouse/queries.sql system:clickhouse"; !strings.HasPrefix(got, want) {
		t.Errorf("text of a declared system without results %s, want %s ...]", got, want)
	}

	q := getJSON(t, srv, "/suites/jsonbench/queries/q2")
	explain, _ := at(t, q, "insight.explain").(string)
	resp, err := http.Get(srv.URL + explain)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") || len(b) == 0 {
		t.Errorf("GET %s: %s %s", explain, resp.Status, resp.Header.Get("Content-Type"))
	}
	// One request names every system of the query, as the suite view does.
	if got, want := fmt.Sprint(at(t, q, "systems")), fmt.Sprint(at(t, v, "systems")); got != want || !strings.Contains(got, "name:ClickHouse") {
		t.Errorf("systems of the query %s, want those of the suite view %s", got, want)
	}
	if lang := at(t, q, "texts.0.language"); lang != "PPL" {
		t.Errorf("first text in %v, want the own system's PPL", lang)
	}
	if hot, cold := at(t, q, "fastestHot"), at(t, q, "fastestCold"); fmt.Sprint(hot, cold) != "map[system:clickhouse value:1.769] map[system:clickhouse value:5.318]" {
		t.Errorf("fastest hot %v, cold %v; want ClickHouse's 1.769 and 5.318", hot, cold)
	}
	if got, want := at(t, q, "texts.0.source"), "https://github.com/lynxbase/lynxdb/blob/e394d3ab395c9349a2d738b6d3d7fcd45acdf3be/bench/jsonbench/queries/lynxdb/q2.ppl"; got != want {
		t.Errorf("source of the own text %v, want %s", got, want)
	}
}

// TestSuiteFilesElsewhere checks the links of an own result whose
// source.scripts names the suite's directory in another repository, at a
// branch whose name holds a slash.
func TestSuiteFilesElsewhere(t *testing.T) {
	const scripts = "https://github.com/lynxbase/JSONBench/tree/feat/nsop-suite/bench/jsonbench"
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(exampleResult)); err != nil {
		t.Fatal(err)
	}
	b := resultWith(t, `"format": "nsop"`, `"format": "nsop", "scripts": "`+scripts+`"`)["result.json"]
	if err := os.WriteFile(filepath.Join(dir, "result.json"), []byte(b), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := storeServer(t, resultsStore(t, []string{dir},
		lynxdbRun("l3", "26.12.2.9", "e394d3ab395c9349a2d738b6d3d7fcd45acdf3be", exampleEnv, 5)), "")
	if got := at(t, getJSON(t, srv, "/suites/jsonbench"), "ranked.0.result.source.scripts"); got != scripts {
		t.Errorf("scripts %v, want %s", got, scripts)
	}
	q := getJSON(t, srv, "/suites/jsonbench/queries/q2")
	if got, want := at(t, q, "texts.0.source"), "https://github.com/lynxbase/JSONBench/blob/feat/nsop-suite/bench/jsonbench/queries/lynxdb/q2.ppl"; got != want {
		t.Errorf("source of the own text %v, want %s", got, want)
	}
}

func TestRunSuiteFigures(t *testing.T) {
	srv := suitesServer(t)
	figure := func(v any) string {
		f := v.(map[string]any)
		out := fmt.Sprintf("%v %v %v", f["title"], f["scale"], f["state"])
		if f["score"] != nil {
			out += fmt.Sprintf(" ×%.2f %v of %v", f["score"], f["place"], f["of"])
		}
		if m, ok := f["machine"].(map[string]any); ok {
			out += " on " + m["label"].(string)
		}
		return out
	}
	runs := getJSON(t, srv, "/runs?repo=lynxbase/lynxdb")
	if col := at(t, runs, "suites.0"); fmt.Sprint(col) != "map[repo:lynxbase/lynxdb scale:1000m suite:jsonbench title:JSONBench]" {
		t.Errorf("column %v", col)
	}
	got := map[string]string{}
	for _, r := range at(t, runs, "runs").([]any) {
		got[r.(map[string]any)["id"].(string)] = figure(at(t, r, "suites.0"))
	}
	want := map[string]string{
		"l3": "JSONBench 1000m ok ×1.80 2 of 3 on m6i.8xlarge",
		"c1": "JSONBench 1000m other-environment on m6i.8xlarge",
		"l2": "JSONBench 1000m ok ×1.80 2 of 3 on m6i.8xlarge",
		"l1": "JSONBench 1000m not-run",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("figures %v, want %v", got, want)
	}
	if f := figure(at(t, getJSON(t, srv, "/runs/c1?repo=lynxbase/lynxdb"), "suites.0")); f != want["c1"] {
		t.Errorf("run detail of c1: %s", f)
	}
	if _, ok := getJSON(t, srv, "/runs/26.11.1.896?repo=lynxbase/lynxdb")["suites"]; ok {
		t.Error("run detail without results has suites")
	}

	// A store without suite results answers without the field.
	plain := testServer(t)
	if _, ok := getJSON(t, plain, "/runs")["suites"]; ok {
		t.Error("runs of a store without suite results have suites")
	}
	for _, r := range at(t, getJSON(t, plain, "/runs"), "runs").([]any) {
		if _, ok := r.(map[string]any)["suites"]; ok {
			t.Error("a run of a store without suite results has suites")
		}
	}
	if _, ok := getJSON(t, plain, "/runs/0.2.0")["suites"]; ok {
		t.Error("run detail of a store without suite results has suites")
	}
}

func TestSearchQueries(t *testing.T) {
	srv := suitesServer(t)
	titles := func(v map[string]any) string {
		if _, ok := v["queries"]; !ok {
			return "absent"
		}
		var out []string
		for _, h := range at(t, v, "queries").([]any) {
			out = append(out, h.(map[string]any)["title"].(string))
		}
		return fmt.Sprintf("%v %v", at(t, v, "counts.queries"), out)
	}
	for _, tt := range []struct{ q, want string }{
		// A word matches a system name, a query title or a text.
		{"victorialogs", "5 [JSONBench Q1 JSONBench Q2 JSONBench Q3 JSONBench Q4 JSONBench Q5]"},
		{"longest", "1 [JSONBench Q5]"},
		{"toHour", "1 [JSONBench Q3]"},
		{"json q4", "1 [JSONBench Q4]"},
		{`re:"(first|three) users"`, "1 [JSONBench Q4]"},
		// re: has regard to case, as for benchmarks; words do not.
		{`re:"^Three users"`, "1 [JSONBench Q5]"},
		{`re:"^three users"`, "0 []"},
		{`re:"(?i)^three users"`, "1 [JSONBench Q5]"},
		{"THREE USERS", "2 [JSONBench Q4 JSONBench Q5]"},
		{"suite:JSONBench three", "2 [JSONBench Q4 JSONBench Q5]"},
		{"suite:clickbench", "0 []"},
		{"pkg:x collection", "0 []"},
		// No repository with suites in scope.
		{"repo:other collection", "absent"},
	} {
		v := getJSON(t, srv, "/search?scope=systems&q="+url.QueryEscape(tt.q))
		if got := titles(v); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.q, got, tt.want)
		}
	}

	v := getJSON(t, srv, "/search?q=json+q2")
	h := at(t, v, "queries.0").(map[string]any)
	if fmt.Sprint(h["matches"]) != "[[0 4] [10 12]]" || h["detail"] != "aggregation query · 1000m · m6i.8xlarge" ||
		!strings.HasPrefix(h["text"].(string), "source=bluesky | where kind = 'commit'") || len([]rune(h["text"].(string))) > 90 {
		t.Errorf("hit %v", h)
	}
	q := getJSON(t, srv, "/suites/jsonbench/queries/q2")
	for _, row := range at(t, q, "rows").([]any) {
		if at(t, row, "result.system") == "lynxdb" && at(t, row, "ratio") != h["ratio"] {
			t.Errorf("ratio %v, want the query view's %v", h["ratio"], at(t, row, "ratio"))
		}
	}
	if got := at(t, getJSON(t, srv, "/search?q=json&limit=2&scope=benchmarks"), "queries"); len(got.([]any)) != 0 {
		t.Errorf("scope benchmarks returns queries %v", got)
	}

	plain := getJSON(t, testServer(t), "/search?q=phrase")
	if _, ok := plain["queries"]; ok {
		t.Error("search of a store without suite results has queries")
	}
	if _, ok := at(t, plain, "counts").(map[string]any)["queries"]; ok {
		t.Error("search of a store without suite results counts queries")
	}
}

func TestQueryProfile(t *testing.T) {
	srv := suitesServer(t)
	in := getJSON(t, srv, "/suites/jsonbench/queries/q2")
	if p, types := at(t, in, "insight.profile"), at(t, in, "insight.profileTypes"); p != nil || fmt.Sprint(types) != "[]" {
		t.Errorf("26.12.2.9 has a profile of q2: %v %v", p, types)
	}
	q := getJSON(t, srv, "/suites/jsonbench/queries/q2?version=26.12.1.106")
	if types := at(t, q, "insight.profileTypes"); fmt.Sprint(types) != "[cpu]" {
		t.Errorf("sample types of the q2 profile of 26.12.1.106: %v, want [cpu]", types)
	}
	p := strings.TrimPrefix(at(t, q, "insight.profile").(string), Prefix)
	v := getJSON(t, srv, p)
	if v["type"] != "cpu" || v["total"] != float64(40_000_000) || at(t, v, "functions.0.name") != "example.com/m/pkg/a.match" {
		t.Errorf("profile %v %v %v", v["type"], v["total"], at(t, v, "functions.0.name"))
	}
	resp, err := http.Get(srv.URL + v["downloadUrl"].(string))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("GET %s: %s %s", v["downloadUrl"], resp.Status, resp.Header.Get("Content-Type"))
	}
}

// onBucket copies st to prefix data of bucket nsop on an in-process S3
// server and returns the bucket's store and the server's backend. The AWS
// environment points at throwaway credentials, so that no file or variable
// of the machine is used.
func onBucket(t *testing.T, st *store.Store) (*store.Store, *s3mem.Backend) {
	t.Helper()
	backend := s3mem.New()
	if err := backend.CreateBucket("nsop"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(srv.Close)
	none := filepath.Join(t.TempDir(), "none")
	for k, v := range map[string]string{
		"AWS_ACCESS_KEY_ID": "test", "AWS_SECRET_ACCESS_KEY": "test", "AWS_SESSION_TOKEN": "",
		"AWS_CONFIG_FILE": none, "AWS_SHARED_CREDENTIALS_FILE": none, "AWS_PROFILE": "",
		"AWS_REGION": "", "AWS_DEFAULT_REGION": "", "AWS_ENDPOINT_URL": "", "AWS_ENDPOINT_URL_S3": "",
	} {
		t.Setenv(k, v)
	}
	ctx := context.Background()
	bucket, err := store.Open(ctx, "s3://nsop/data?endpoint="+srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Sync(ctx, st, bucket, store.SyncOptions{Concurrency: 4}); err != nil {
		t.Fatal(err)
	}
	return bucket, backend
}

// TestSuitesOnBucket reads result files and query profiles from an object
// store, and from the catalogue's caches once read.
func TestSuitesOnBucket(t *testing.T) {
	bucket, backend := onBucket(t, suitesStore(t))
	srv := storeServer(t, bucket, "")
	in := at(t, getJSON(t, srv, "/suites/jsonbench/queries/q2?version=26.12.1.106"), "insight").(map[string]any)
	id := in["result"].(string)
	explain, err := os.ReadFile(filepath.Join(exampleResult, "files", "q2.explain.txt"))
	if err != nil {
		t.Fatal(err)
	}
	get := func(p string) (int, string, string) {
		t.Helper()
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header.Get("Content-Type"), string(b)
	}
	files := Prefix + "/suites/jsonbench/results/" + id + "/files/"
	check := func(when string) {
		t.Helper()
		if code, ct, body := get(in["explain"].(string)); code != http.StatusOK || ct != "text/plain; charset=utf-8" || body != string(explain) {
			t.Errorf("%s: explain: %d %s %q", when, code, ct, body)
		}
		if code, ct, _ := get(in["pprof"].(string)); code != http.StatusOK || ct != "application/octet-stream" {
			t.Errorf("%s: pprof: %d %s", when, code, ct)
		}
		v := getJSON(t, srv, strings.TrimPrefix(in["profile"].(string), Prefix))
		if v["type"] != "cpu" || v["total"] != float64(40_000_000) || at(t, v, "functions.0.name") != "example.com/m/pkg/a.match" {
			t.Errorf("%s: profile %v %v %v", when, v["type"], v["total"], at(t, v, "functions.0.name"))
		}
		for _, p := range []string{files + "none.txt", strings.TrimSuffix(files, "/")} {
			if code, _, body := get(p); code != http.StatusNotFound {
				t.Errorf("%s: GET %s: %d %s, want 404", when, p, code, body)
			}
		}
	}
	check("from the bucket")
	for _, f := range []string{"q2.explain.txt", "q2.cpu.pprof"} {
		if _, err := backend.DeleteObject("nsop", "data/suites/"+id+"/files/"+f); err != nil {
			t.Fatal(err)
		}
	}
	check("from the caches")
}
