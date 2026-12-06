package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// onC8g is the bundle of a run of runJSON in an environment of machine type
// c8g.4xlarge whose BenchmarkPhrase/phrase takes ns nanoseconds.
func onC8g(id, version, commit, parent string, date int, ns string) map[string]string {
	run := runJSON(id, "release", version, commit, parent, date, "ok")
	run = strings.Replace(run, `"go":`, `"environment":{"machineType":"c8g.4xlarge","os":"linux","arch":"arm64"},"go":`, 1)
	line := "BenchmarkPhrase/phrase-8 100 " + ns + " ns/op 0 B/op 0 allocs/op\n"
	return map[string]string{"run.json": run, "benchmarks.json": manifest, "raw/0001.txt": strings.Repeat(line, 3)}
}

func get(t *testing.T, srv interface{ Client() *http.Client }, url string) (int, string) {
	t.Helper()
	resp, err := srv.Client().Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

// TestRunsOfTwoEnvironments serves the releases of testServer and the same
// releases measured later in an environment of machine type c8g.4xlarge,
// where BenchmarkPhrase/phrase is four times slower and 0.2.0 does not
// change it.
func TestRunsOfTwoEnvironments(t *testing.T) {
	c1, c2 := strings.Repeat("1", 40), strings.Repeat("2", 40)
	srv := testServer(t, onC8g("s1", "0.1.0", c1, "", 4, "4000"), onC8g("s2", "0.2.0", c2, c1, 5, "4000"))

	list := getJSON(t, srv, "/runs")
	wantArray(t, list, 2, "repositories.0.environments")
	// The environments in the order they appeared: x of testServer, then y.
	x := at(t, list, "repositories.0.environments.0.id").(string)
	y := at(t, list, "repositories.0.environments.1.id").(string)
	if at(t, list, "repositories.0.environments.0.runs") != 3.0 || at(t, list, "repositories.0.environments.1.runs") != 2.0 ||
		at(t, list, "repositories.0.environments.0.environment.arch") != "amd64" ||
		at(t, list, "repositories.0.environments.1.environment.machineType") != "c8g.4xlarge" {
		t.Errorf("environments = %v", at(t, list, "repositories.0.environments"))
	}
	want := map[string]struct {
		previous any
		ref      string
		address  string
		env      string
	}{
		"r1": {nil, "0.1.0", "0.1.0@" + x, x},
		"r2": {"r1", "0.2.0", "0.2.0@" + x, x},
		"s1": {nil, "s1", "0.1.0@" + y, y},
		"s2": {"s1", "s2", "0.2.0@" + y, y},
	}
	for _, run := range at(t, list, "runs").([]any) {
		r := run.(map[string]any)
		w, ok := want[r["id"].(string)]
		if !ok {
			continue
		}
		var previous any
		if p, _ := r["previous"].(map[string]any); p != nil {
			previous = p["id"]
		}
		if previous != w.previous || r["ref"] != w.ref || r["address"] != w.address || r["environmentId"] != w.env {
			t.Errorf("%s: previous %v, ref %v, address %v, environment %v; want %v", r["id"], previous, r["ref"], r["address"], r["environmentId"], w)
		}
		if r["id"] == "s2" && (r["geomeanPct"] != 0.0 || r["slower"] != 0.0) {
			t.Errorf("s2 against %v: geomean %v, %v slower", previous, r["geomeanPct"], r["slower"])
		}
	}

	// A fixed ref names the run of the environment that measured it first,
	// latest the newest release of any; an address names the run of its
	// environment, which a prefix of six hex digits names too.
	for path, want := range map[string]string{
		"/runs/0.2.0":                    "r2",
		"/runs/latest":                   "s2",
		"/runs/0.2.0@" + y:               "s2",
		"/runs/0.2.0@" + y[:6]:           "s2",
		"/runs/latest@" + x:              "r2",
		"/runs/s2":                       "s2",
		"/runs/0.2.0@" + y + "?repo=o/m": "s2",
	} {
		if got := at(t, getJSON(t, srv, path), "run.id"); got != want {
			t.Errorf("GET %s: run %v, want %s", path, got, want)
		}
	}

	// Every run-scoped endpoint answers for an address as for the id.
	for _, path := range []string{
		"", "/benchmark?pkg=pkg/a&name=BenchmarkPhrase/phrase", "/raw", "/raw?pkg=pkg/a&name=BenchmarkPhrase/phrase",
		"/log", "/csv", "/results.json", "/run.json", "/profiles.zip", "/source?path=example.com/m/pkg/a/a_test.go",
		"/profile?pkg=pkg/a&name=BenchmarkPhrase/phrase&type=cpu", "/pprof?pkg=pkg/a&name=BenchmarkPhrase/phrase&type=cpu",
	} {
		p, q, _ := strings.Cut(path, "?")
		byID, byAddress := Prefix+"/runs/s2"+p+"?"+q, Prefix+"/runs/0.2.0@"+y[:8]+p+"?"+q
		s1, b1 := get(t, srv, srv.URL+byID)
		s2, b2 := get(t, srv, srv.URL+byAddress)
		if s1 != s2 || b1 != b2 || strings.Contains(b2, "unknown run") {
			t.Errorf("GET %s: %d %.80q, GET %s: %d %.80q", byID, s1, b1, byAddress, s2, b2)
		}
	}

	d := getJSON(t, srv, "/runs/0.2.0@"+y)
	wantArray(t, d, 2, "historyRuns")
	if at(t, d, "previous.address") != "0.1.0@"+y || at(t, d, "historyRuns.0.id") != "s1" || at(t, d, "run.environmentId") != y {
		t.Errorf("previous %v, historyRuns %v", at(t, d, "previous"), at(t, d, "historyRuns"))
	}
	b := getJSON(t, srv, "/runs/0.2.0@"+y+"/benchmark?pkg=pkg/a&name=BenchmarkPhrase/phrase")
	if at(t, b, "previous.id") != "s1" || len(at(t, b, "history").([]any)) != 2 || at(t, b, "history.0.run.id") != "s1" {
		t.Errorf("benchmark: previous %v, history %v", at(t, b, "previous.id"), at(t, b, "history"))
	}

	// The runs of one revision in two environments compare when asked for.
	c := getJSON(t, srv, "/compare?base=0.2.0@"+x+"&head=0.2.0@"+y)
	if at(t, c, "base.environmentId") != x || at(t, c, "head.environmentId") != y {
		t.Errorf("compare: base %v, head %v", at(t, c, "base"), at(t, c, "head"))
	}

	for path, want := range map[string]string{
		"/runs/0.2.0@abcdef":       "no environment abcdef",
		"/runs/r1@" + y:            `run \"r1\" is not in environment ` + y,
		"/runs/9.9.9@" + y:         `unknown run \"9.9.9\"`,
		"/runs/0.2.0?machine=" + x: "",
	} {
		status, body := get(t, srv, srv.URL+Prefix+path)
		if want == "" {
			// The machine parameter is gone: the bare ref resolves.
			if status != http.StatusOK || !strings.Contains(body, `"id":"r2"`) {
				t.Errorf("GET %s: %d %.120s", path, status, body)
			}
			continue
		}
		if status != http.StatusNotFound || !strings.Contains(body, want) {
			t.Errorf("GET %s: %d %s, want 404 %q", path, status, body, want)
		}
	}
}

// TestRunsOfOneEnvironment checks that a store of one environment lists it
// once and addresses its runs in it.
func TestRunsOfOneEnvironment(t *testing.T) {
	srv := testServer(t)
	d := getJSON(t, srv, "/runs/0.2.0")
	wantArray(t, d, 1, "repo.environments")
	id := at(t, d, "repo.environments.0.id")
	if at(t, d, "run.environmentId") != id || at(t, d, "run.address") != "0.2.0@"+id.(string) || at(t, d, "run.ref") != "0.2.0" {
		t.Errorf("run = %v", at(t, d, "run"))
	}
}

// TestRunPageRedirect checks that a page of a run whose address has no
// environment, or a prefix of it, redirects to the address with it.
func TestRunPageRedirect(t *testing.T) {
	c1, c2 := strings.Repeat("1", 40), strings.Repeat("2", 40)
	branch := runJSON("p1", "commit", "", strings.Repeat("4", 40), "", 6, "ok")
	branch = strings.Replace(branch, `"commit":`, `"branch":"perf/in-subquery","commit":`, 1)
	srv := testServer(t, onC8g("s1", "0.1.0", c1, "", 4, "4000"), onC8g("s2", "0.2.0", c2, c1, 5, "4000"),
		map[string]string{"run.json": branch, "benchmarks.json": manifest, "raw/0001.txt": "BenchmarkPhrase/phrase-8 100 1000 ns/op\n"})
	list := getJSON(t, srv, "/runs")
	x := at(t, list, "repositories.0.environments.0.id").(string)
	y := at(t, list, "repositories.0.environments.1.id").(string)

	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for path, want := range map[string]string{
		"/r/0.2.0":           "/r/0.2.0@" + x,
		"/r/latest?repo=o/m": "/r/latest@" + y + "?repo=o/m",
		"/r/0.2.0/b/pkg/a/BenchmarkPhrase/phrase?tab=profile&type=cpu": "/r/0.2.0@" + x + "/b/pkg/a/BenchmarkPhrase/phrase?tab=profile&type=cpu",
		"/r/0.2.0@" + y[:6] + "?tab=log":                               "/r/0.2.0@" + y + "?tab=log",
		"/r/perf%2Fin-subquery/b/pkg/a/BenchmarkPhrase/phrase":         "/r/perf%2Fin-subquery@" + x + "/b/pkg/a/BenchmarkPhrase/phrase",
		// Canonical, a run id, or no run: no redirect.
		"/r/0.2.0@" + y:   "",
		"/r/s2":           "",
		"/r/9.9.9":        "",
		"/r/0.2.0@abcdef": "",
	} {
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		got := resp.Header.Get("Location")
		if want == "" && resp.StatusCode == http.StatusFound || want != "" && (resp.StatusCode != http.StatusFound || got != want) {
			t.Errorf("GET %s: %s to %q, want %q", path, resp.Status, got, want)
		}
	}
}
