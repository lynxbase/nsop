package api

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/pprof/profile"

	"github.com/lynxbase/nsop"
)

// llmsExamples maps the repositories, refs and names that llms.txt takes
// from a real store, longest first, to those of the fixture of
// llmsServer. Placeholders of path templates map the same way.
var llmsExamples = []string{
	"github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter.CellMayContain", "example.com/m/pkg/a.find",
	"github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter/cells.go", "example.com/m/pkg/a/a.go",
	"pkg/colstore/tokenfilter", "pkg/a",
	"BenchmarkFilter/probe", "BenchmarkPhrase/phrase",
	"OrlovEvgeny/go-mcache", "o/m",
	"psviderski/uncloud", "o/m",
	"lynxbase/lynxdb", "o/m",
	// The own version of a suite page is that of the example result, which
	// keeps the real store's version.
	"version=26.12.2.9", "version=26.12.2.9",
	"26.12.1.106", "0.3.0",
	"26.12.2.9", "0.4.0",
	"e394d3a", "6666666",
	"0.22.0", "f1",
	"1.0.3", "0.3.0",
	"1.0.4", "0.4.0",
	"BenchmarkCacheSet", "BenchmarkRoot",
	"{ref}", "0.4.0",
	"{base}", "0.3.0",
	"{head}", "0.4.0",
	"{pkg}", "pkg/a",
	"{name}", "BenchmarkPhrase/phrase",
	"{path}", "example.com/m/pkg/a/a.go",
	"{id}", exampleResultID,
}

// llmsPath finds a server path in llms.txt: after the start of a line, a
// space, a backtick, a parenthesis or a quote, or after $NSOP in a shell
// example. A bare "/" is not a path.
var llmsPath = regexp.MustCompile("(?:^|[\\s`(\"])(?:\\$NSOP)?(/[^\\s`\"'()<>]+)")

// llmsStatus is the status the file gives a request on the same line, as
// in "GET /api/v1/... -> 404".
var llmsStatus = regexp.MustCompile(`-> (\d{3})`)

// TestLLMsPaths requests every server path that llms.txt names, with the
// examples mapped to the fixture, and expects 200 unless the line says
// otherwise. A path after POST is an upload, which TestOpenAPIResponses
// sends. Site pages are checked through the API call that loads their data.
func TestLLMsPaths(t *testing.T) {
	srv := llmsServer(t)
	// The environments of the real store are the fixture's one.
	env := at(t, getJSON(t, srv, "/runs"), "repositories.0.environments.0.id").(string)
	replacer := strings.NewReplacer(append(slices.Clone(llmsExamples), "dc4942fac865", env, "6ccec965df30", env)...)
	checked := 0
	for line := range strings.Lines(nsop.LLMs) {
		want := http.StatusOK
		if m := llmsStatus.FindStringSubmatch(line); m != nil {
			want, _ = strconv.Atoi(m[1])
		}
		for _, m := range llmsPath.FindAllStringSubmatchIndex(line, -1) {
			written := line[m[2]:m[3]]
			switch {
			case written == Prefix:
				continue // the prefix itself, not a request
			case strings.HasSuffix(strings.TrimRight(line[:m[2]], "`"), "POST "):
				continue
			}
			p := replacer.Replace(written)
			if strings.ContainsAny(p, "{}") {
				t.Errorf("%s: placeholder without a fixture value", written)
				continue
			}
			req, err := apiRequest(p)
			if err != nil {
				t.Errorf("%s: %v", written, err)
				continue
			}
			resp, err := http.Get(srv.URL + req)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != want {
				t.Errorf("%s: GET %s: %s %s, want %d", written, req, resp.Status, body, want)
			}
			checked++
		}
	}
	if checked < 30 {
		t.Errorf("checked %d paths of llms.txt, want the 30 or more it names", checked)
	}
}

// apiRequest returns the request that answers a path of llms.txt: the
// path itself for the API and /llms.txt, and for a page of the site the
// API call that loads its data.
func apiRequest(p string) (string, error) {
	u, err := url.Parse(p)
	if err != nil {
		return "", err
	}
	q := u.Query()
	switch {
	case strings.HasPrefix(u.Path, Prefix+"/"), u.Path == "/llms.txt":
		return p, nil
	case u.Path == "/":
		return Prefix + "/runs?" + u.RawQuery, nil
	case u.Path == "/compare", u.Path == "/search":
		return Prefix + u.Path + "?" + u.RawQuery, nil
	case strings.HasPrefix(u.Path, "/systems/"):
		// lang picks the query texts the page shows and type the profile's
		// sample type; neither changes the data the page loads.
		q.Del("lang")
		q.Del("type")
		suite, query, isQuery := strings.Cut(strings.TrimPrefix(u.Path, "/systems/"), "/")
		if isQuery {
			return Prefix + "/suites/" + suite + "/queries/" + query + "?" + q.Encode(), nil
		}
		return Prefix + "/suites/" + suite + "?" + q.Encode(), nil
	case strings.HasPrefix(u.Path, "/r/"):
		ref, rest, isBenchmark := strings.Cut(strings.TrimPrefix(u.Path, "/r/"), "/b/")
		if !isBenchmark {
			return Prefix + "/runs/" + ref + "?" + u.RawQuery, nil
		}
		segs := strings.Split(rest, "/")
		for i, s := range segs {
			if strings.HasPrefix(s, "Benchmark") {
				// A benchmark of the module's root package has no
				// package segment.
				q.Set("pkg", cmp.Or(strings.Join(segs[:i], "/"), "."))
				q.Set("name", strings.Join(segs[i:], "/"))
				return Prefix + "/runs/" + ref + "/benchmark?" + q.Encode(), nil
			}
		}
		return "", errNoBenchmark
	}
	return "", errUnknownPath
}

var (
	errNoBenchmark = errors.New("a Benchmark page path has no segment that starts with Benchmark")
	errUnknownPath = errors.New("not an API path, /llms.txt or a page of the site")
)

func TestLLMsServed(t *testing.T) {
	srv := testServer(t)
	resp, err := http.Get(srv.URL + "/llms.txt")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" || string(body) != nsop.LLMs {
		t.Fatalf("GET /llms.txt: %s, %s, %d bytes; want 200, text/plain, llms.txt", resp.Status, resp.Header.Get("Content-Type"), len(body))
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/llms.txt", nil)
	req.Header.Set("If-None-Match", resp.Header.Get("ETag"))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("GET /llms.txt with its ETag: %s, want 304", resp.Status)
	}
}

const llmsSource = `package a

func find(s string) int {
	return len(s)
}
`

// llmsServer is testServer with two more releases of o/m, 0.3.0 and
// 0.4.0 (commit 6666666), whose BenchmarkPhrase has CPU and heap profiles
// that name the function find of pkg/a/a.go, and which have a benchmark of
// the module's root package, and with the three example suite results of
// lynxbase/lynxdb.
func llmsServer(t *testing.T) *httptest.Server {
	t.Helper()
	cpu := fakeProfile(t, []*profile.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}})
	mem := fakeProfile(t, []*profile.ValueType{
		{Type: "alloc_objects", Unit: "count"}, {Type: "alloc_space", Unit: "bytes"},
		{Type: "inuse_objects", Unit: "count"}, {Type: "inuse_space", Unit: "bytes"},
	})
	release := func(id, version, commit, parent string, date int) map[string]string {
		return map[string]string{
			"run.json": runJSON(id, "release", version, commit, parent, date, "ok"),
			"benchmarks.json": `{"schema":1,"benchmarks":[{"package":"pkg/a","name":"BenchmarkPhrase","output":"raw/0001.txt",` +
				`"profiles":{"cpu":"profiles/0001.cpu.pprof","mem":"profiles/0001.mem.pprof"},"status":"ok"},` +
				`{"package":".","name":"BenchmarkRoot","output":"raw/0002.txt","status":"ok"}]}`,
			"log.txt": "2026-02-04T00:00:00Z runner start\n",
			"raw/0001.txt": "BenchmarkPhrase/phrase-8 100 1000 ns/op 0 B/op 0 allocs/op\n" +
				"BenchmarkPhrase/phrase-8 100 1100 ns/op 0 B/op 0 allocs/op\nBenchmarkPhrase/phrase-8 100 1050 ns/op 0 B/op 0 allocs/op\n",
			"raw/0002.txt":                          "BenchmarkRoot-8 100 500 ns/op\nBenchmarkRoot-8 100 510 ns/op\n",
			"profiles/0001.cpu.pprof":               string(cpu),
			"profiles/0001.mem.pprof":               string(mem),
			"sources/example.com/m/pkg/a/a_test.go": testSource,
			"sources/example.com/m/pkg/a/a.go":      llmsSource,
		}
	}
	c2, c5, c6 := strings.Repeat("2", 40), strings.Repeat("5", 40), strings.Repeat("6", 40)
	dir := filepath.Dir(exampleResult)
	return resultsServer(t, "",
		[]string{exampleResult, filepath.Join(dir, "clickhouse-25.11"), filepath.Join(dir, "victorialogs-1.38")},
		release("r3", "0.3.0", c5, c2, 4), release("r4", "0.4.0", c6, c5, 5))
}

// fakeProfile returns a profile file with the sample types types and one
// sample of each value in find, called by the benchmark.
func fakeProfile(t *testing.T, types []*profile.ValueType) []byte {
	t.Helper()
	find := &profile.Function{ID: 1, Name: "example.com/m/pkg/a.find", SystemName: "example.com/m/pkg/a.find", Filename: "example.com/m/pkg/a/a.go", StartLine: 3}
	bench := &profile.Function{ID: 2, Name: "example.com/m/pkg/a.BenchmarkPhrase.func1", SystemName: "example.com/m/pkg/a.BenchmarkPhrase.func1", Filename: "example.com/m/pkg/a/a_test.go", StartLine: 6}
	leaf := &profile.Location{ID: 1, Address: 0x1000, Line: []profile.Line{{Function: find, Line: 4}}}
	caller := &profile.Location{ID: 2, Address: 0x2000, Line: []profile.Line{{Function: bench, Line: 7}}}
	values := make([]int64, len(types))
	for i := range values {
		values[i] = 10_000_000
	}
	p := &profile.Profile{
		SampleType:    types,
		PeriodType:    &profile.ValueType{Type: "cpu", Unit: "nanoseconds"},
		Period:        10_000_000,
		DurationNanos: 1_000_000_000,
		Function:      []*profile.Function{find, bench},
		Location:      []*profile.Location{leaf, caller},
		Sample:        []*profile.Sample{{Location: []*profile.Location{leaf, caller}, Value: values}},
	}
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
