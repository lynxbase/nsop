package api

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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

// lynxdbRun is a bundle of a release run of lynxbase/lynxdb in the
// environment of env.
func lynxdbRun(id, version, commit, env string, date int) map[string]string {
	return map[string]string{
		"run.json": `{"schema":1,"id":"` + id + `","kind":"release","status":"ok","version":"` + version + `","tag":"v` + version + `-stable",
"releaseDate":"2026-12-0` + strconv.Itoa(date) + `T00:00:00Z","repo":{"module":"github.com/lynxbase/lynxdb","github":"lynxbase/lynxdb"},
"commit":"` + commit + `","startedAt":"2026-12-0` + strconv.Itoa(date) + `T01:00:00Z","environment":` + env + `,
"go":{"version":"go1.27.0","goos":"linux","goarch":"amd64"},"flags":{"benchtime":"1s","count":3,"packages":["./pkg/a"]}}`,
		"benchmarks.json": manifest,
		"raw/0001.txt":    "BenchmarkPhrase/phrase-8 100 2000 ns/op\nBenchmarkPhrase/phrase-8 100 2100 ns/op\nBenchmarkPhrase/phrase-8 100 2050 ns/op\n",
	}
}

// suitesServer serves the store of testServer with the three example suite
// results of lynxbase/lynxdb (LynxDB 26.12.2.9, ClickHouse 25.11 and
// VictoriaLogs 1.38 on JSONBench 1000m), a release run that the LynxDB
// result matches, one in another environment and one without a result.
func suitesServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := filepath.Dir(exampleResult)
	return resultsServer(t, "",
		[]string{exampleResult, filepath.Join(dir, "clickhouse-25.11"), filepath.Join(dir, "victorialogs-1.38")},
		lynxdbRun("l3", "26.12.2.9", "e394d3ab395c9349a2d738b6d3d7fcd45acdf3be", exampleEnv, 5),
		lynxdbRun("l2", "26.12.1.106", strings.Repeat("b", 40), exampleEnv, 4),
		lynxdbRun("l1", "26.11.1.896", strings.Repeat("a", 40), `{"machineType":"c7a.4xlarge"}`, 3),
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
		{"invalid result", resultArchive(t, "", resultWith(t, `"status": "ok"`, `"status": "done"`)),
			http.StatusBadRequest, `status: \"done\" is not ok, partial or failed`},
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
	if lang := at(t, q, "texts.0.language"); lang != "PPL" {
		t.Errorf("first text in %v, want the own system's PPL", lang)
	}
}
