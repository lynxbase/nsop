package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDownloadName(t *testing.T) {
	for _, c := range []struct {
		slug    string
		several bool
		base    string
		want    string
	}{
		{"lynxbase/lynxdb", false, "nsop-26.12.2.9-raw.txt", "nsop-26.12.2.9-raw.txt"},
		{"lynxbase/lynxdb", true, "nsop-26.12.2.9-raw.txt", "nsop-lynxbase-lynxdb-26.12.2.9-raw.txt"},
		{"lynxbase/lynxdb", false, "BenchmarkFilter__probe.cpu.pprof", "BenchmarkFilter__probe.cpu.pprof"},
		{"lynxbase/lynxdb", true, "BenchmarkFilter__probe.cpu.pprof", "nsop-lynxbase-lynxdb-BenchmarkFilter__probe.cpu.pprof"},
		{"gitlab.com/group/sub/project", true, "nsop-1.0.0-vs-1.1.0-sec-op.csv", "nsop-gitlab.com-group-sub-project-1.0.0-vs-1.1.0-sec-op.csv"},
		{"acme/pq", false, `BenchmarkRe__automaton_\d{5}|x?.cpu.pprof`, "BenchmarkRe__automaton__d{5}_x_.cpu.pprof"},
		{`a:b/c*d`, true, "nsop-0.1.0-log.txt", "nsop-a_b-c_d-0.1.0-log.txt"},
	} {
		if got := downloadName(c.slug, c.several, c.base); got != c.want {
			t.Errorf("downloadName(%q, %v, %q) = %q, want %q", c.slug, c.several, c.base, got, c.want)
		}
	}
}

// TestDownloadNamesRepository checks that the names of a store of two
// repositories carry the repository and those of one do not.
func TestDownloadNamesRepository(t *testing.T) {
	other := strings.Replace(runJSON("o1", "release", "0.2.0", strings.Repeat("4", 40), "", 4, "ok"),
		`"module":"example.com/m","github":"o/m"`, `"module":"example.com/other","github":""`, 1)
	two := testServer(t, map[string]string{
		"run.json":        other,
		"benchmarks.json": manifest,
		"raw/0001.txt":    "BenchmarkPhrase/phrase-8 100 3000 ns/op\nBenchmarkPhrase/phrase-8 100 3100 ns/op\n",
	})
	for srv, want := range map[string]string{
		testServer(t).URL: `attachment; filename=nsop-0.2.0-raw.txt`,
		two.URL:           `attachment; filename=nsop-o-m-0.2.0-raw.txt`,
	} {
		resp, err := http.Get(srv + Prefix + "/runs/0.2.0/raw?repo=o/m")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Content-Disposition"); got != want {
			t.Errorf("Content-Disposition %q, want %q", got, want)
		}
	}
}

func TestBenchmarkRaw(t *testing.T) {
	srv := testServer(t)
	resp, err := http.Get(srv.URL + Prefix + "/runs/0.2.0/raw?pkg=pkg/a&name=BenchmarkWords")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	want := at(t, getJSON(t, srv, "/runs/0.2.0/benchmark?pkg=pkg/a&name=BenchmarkWords"), "output")
	if resp.StatusCode != http.StatusOK || string(body) != want {
		t.Errorf("raw of BenchmarkWords: %s %q, want the output %q", resp.Status, body, want)
	}
	if got := resp.Header.Get("Content-Disposition"); got != "attachment; filename=nsop-0.2.0-BenchmarkWords-raw.txt" {
		t.Errorf("Content-Disposition %q", got)
	}
	resp, err = http.Get(srv.URL + Prefix + "/runs/0.2.0/raw?pkg=pkg/a&name=BenchmarkNope")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("raw of an unknown benchmark: %s, want 404", resp.Status)
	}
}

// TestNoRunWithResults checks the 404 of latest and of a branch in a
// repository whose only run failed.
func TestNoRunWithResults(t *testing.T) {
	srv := testServer(t, failedRepository())
	for path, want := range map[string]string{
		"/runs/latest?repo=example.com/other": "repository example.com/other has no release with results",
		"/runs/main?repo=example.com/other":   "repository example.com/other has no run with results on branch main",
		"/runs/nope?repo=example.com/other":   `unknown run \"nope\" in repository example.com/other`,
	} {
		resp, err := http.Get(srv.URL + Prefix + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), want) {
			t.Errorf("GET %s: %s %s, want 404 %q", path, resp.Status, body, want)
		}
	}
	// Search looks in the failed run, and says so in runs.
	v := getJSON(t, srv, "/search?q=phrase&repo=example.com/other")
	if got := at(t, v, "runs.0.status"); got != "failed" {
		t.Errorf("search ran in a run of status %v, want failed", got)
	}
	wantArray(t, v, 0, "benchmarks")
}

// failedRepository is a bundle of repository example.com/other whose
// release run failed.
func failedRepository() map[string]string {
	return map[string]string{"run.json": strings.Replace(runJSON("o1", "release", "0.9.0", strings.Repeat("4", 40), "", 4, "failed"),
		`"module":"example.com/m","github":"o/m"`, `"module":"example.com/other","github":""`, 1)}
}

// TestStoredFiles checks that results.json and run.json are the store's
// files and that a failed run has run.json only.
func TestStoredFiles(t *testing.T) {
	srv := testServer(t)
	v := getJSON(t, srv, "/runs/0.2.0/results.json")
	wantArray(t, v, 2, "benchmarks")
	wantArray(t, v, 3, "benchmarks.0.iterations")
	if got := at(t, getJSON(t, srv, "/runs/f1/run.json"), "status"); got != "failed" {
		t.Errorf("run.json of f1: status %v, want failed", got)
	}
	for path, want := range map[string]int{
		"/runs/f1/results.json": http.StatusNotFound,
		"/runs/0.2.0/run.json":  http.StatusOK,
	} {
		resp, err := http.Get(srv.URL + Prefix + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s: %s, want %d", path, resp.Status, want)
		}
		if want == http.StatusOK && resp.Header.Get("Content-Disposition") != "attachment; filename=nsop-0.2.0-run.json" {
			t.Errorf("GET %s: Content-Disposition %q", path, resp.Header.Get("Content-Disposition"))
		}
	}
}

// TestProfileFileTypes checks that /pprof takes the sample types of /profile
// for the file they read, and that both routes list what they take.
func TestProfileFileTypes(t *testing.T) {
	srv := testServer(t, profiledBundles(t)...)
	get := func(path string) (int, string) {
		resp, err := http.Get(srv.URL + Prefix + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	const bench = "/runs/main/pprof?pkg=pkg/a&name=BenchmarkPhrase/phrase&type="
	_, mem := get(bench + "mem")
	for _, typ := range []string{"alloc_space", "alloc_objects", "inuse_space"} {
		if status, body := get(bench + typ); status != http.StatusOK || body != mem {
			t.Errorf("type=%s: %d, %d bytes; want 200 and the mem file", typ, status, len(body))
		}
	}
	for path, want := range map[string]string{
		bench + "heap": `{"error":"bad parameter type: \"heap\" is not one of cpu, alloc_space, alloc_objects, inuse_space, mutex, mem"}`,
		"/runs/main/profile?pkg=pkg/a&name=BenchmarkPhrase/phrase&type=heap": `{"error":"bad parameter type: \"heap\" is not one of cpu, alloc_space, alloc_objects, inuse_space, mutex"}`,
	} {
		if status, body := get(path); status != http.StatusBadRequest || body != want {
			t.Errorf("GET %s: %d %s, want 400 %s", path, status, body, want)
		}
	}
}
