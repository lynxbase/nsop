package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// onMachine is the bundle of a run of runJSON on machine type c8g.4xlarge
// whose BenchmarkPhrase/phrase takes ns nanoseconds.
func onMachine(id, version, commit, parent string, date int, ns string) map[string]string {
	run := runJSON(id, "release", version, commit, parent, date, "ok")
	run = strings.Replace(run, `"go":`, `"environment":{"machineType":"c8g.4xlarge","os":"linux","arch":"arm64"},"go":`, 1)
	line := "BenchmarkPhrase/phrase-8 100 " + ns + " ns/op 0 B/op 0 allocs/op\n"
	return map[string]string{"run.json": run, "benchmarks.json": manifest, "raw/0001.txt": strings.Repeat(line, 3)}
}

// TestRunsOfTwoMachines serves the releases of testServer, measured on one
// machine, and the same releases measured later on c8g.4xlarge, where
// BenchmarkPhrase/phrase is four times slower and 0.2.0 does not change it.
func TestRunsOfTwoMachines(t *testing.T) {
	c1, c2 := strings.Repeat("1", 40), strings.Repeat("2", 40)
	srv := testServer(t, onMachine("s1", "0.1.0", c1, "", 4, "4000"), onMachine("s2", "0.2.0", c2, c1, 5, "4000"))

	list := getJSON(t, srv, "/runs")
	if got := at(t, list, "repositories.0.defaultMachine"); got != "c8g.4xlarge" {
		t.Errorf("defaultMachine = %v, want the machine of the newest run", got)
	}
	wantArray(t, list, 2, "repositories.0.machines")
	// The first machine records no type: its key is the environment's ID.
	first := at(t, list, "repositories.0.machines.1.key").(string)
	if at(t, list, "repositories.0.machines.0.key") != "c8g.4xlarge" || at(t, list, "repositories.0.machines.0.runs") != 2.0 ||
		at(t, list, "repositories.0.machines.1.runs") != 3.0 {
		t.Errorf("machines = %v", at(t, list, "repositories.0.machines"))
	}
	if at(t, list, "repositories.0.machines.0.environment.arch") != "arm64" || at(t, list, "repositories.0.machines.1.environment.arch") != "amd64" {
		t.Errorf("machine environments = %v", at(t, list, "repositories.0.machines"))
	}
	previous := map[string]any{"s2": "s1", "s1": nil, "r2": "r1", "r1": nil}
	for _, run := range at(t, list, "runs").([]any) {
		r := run.(map[string]any)
		want, ok := previous[r["id"].(string)]
		if !ok {
			continue
		}
		var got any
		if p, _ := r["previous"].(map[string]any); p != nil {
			got = p["id"]
		}
		if got != want {
			t.Errorf("previous of %s = %v, want %v", r["id"], got, want)
		}
		if r["id"] == "s2" && (r["geomeanPct"] != 0.0 || r["slower"] != 0.0) {
			t.Errorf("s2 against %v: geomean %v, %v slower", got, r["geomeanPct"], r["slower"])
		}
	}
	onC8g := getJSON(t, srv, "/runs?machine=c8g.4xlarge")
	wantArray(t, onC8g, 2, "runs")

	// A ref names the run on the default machine, unless machine names another.
	for path, want := range map[string]string{
		"/runs/0.2.0":                     "s2",
		"/runs/latest":                    "s2",
		"/runs/0.2.0?machine=" + first:    "r2",
		"/runs/latest?machine=" + first:   "r2",
		"/runs/r2":                        "r2",
		"/runs/0.2.0?machine=c8g.4xlarge": "s2",
		"/runs/0.2.0/benchmark?pkg=pkg/a&name=BenchmarkPhrase/phrase&machine=" + first: "r2",
	} {
		d := getJSON(t, srv, path)
		if got := at(t, d, "run.id"); got != want {
			t.Errorf("GET %s: run %v, want %s", path, got, want)
		}
	}

	d := getJSON(t, srv, "/runs/0.2.0")
	if got := at(t, d, "previous.id"); got != "s1" {
		t.Errorf("previous = %v, want s1", got)
	}
	wantArray(t, d, 2, "historyRuns", "machines")
	if at(t, d, "historyRuns.0.id") != "s1" || at(t, d, "run.machineKey") != "c8g.4xlarge" {
		t.Errorf("historyRuns = %v", at(t, d, "historyRuns"))
	}
	if at(t, d, "machines.0.run.id") != "s2" || at(t, d, "machines.0.machine.label") != "c8g.4xlarge" ||
		at(t, d, "machines.1.run.id") != "r2" || at(t, d, "machines.1.machine.key") != first {
		t.Errorf("machines = %v", at(t, d, "machines"))
	}
	b := getJSON(t, srv, "/runs/0.2.0/benchmark?pkg=pkg/a&name=BenchmarkPhrase/phrase")
	if at(t, b, "previous.id") != "s1" || len(at(t, b, "history").([]any)) != 2 || at(t, b, "history.0.run.id") != "s1" {
		t.Errorf("benchmark: previous %v, history %v", at(t, b, "previous.id"), at(t, b, "history"))
	}

	// The runs of one revision on two machines compare when asked for.
	c := getJSON(t, srv, "/compare?base=r2&head=s2")
	if at(t, c, "base.machineKey") != first || at(t, c, "head.machineKey") != "c8g.4xlarge" {
		t.Errorf("compare: base %v, head %v", at(t, c, "base.machineKey"), at(t, c, "head.machineKey"))
	}

	resp, err := http.Get(srv.URL + Prefix + "/runs/r2?machine=c8g.4xlarge")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if want := `no run \"r2\" on machine c8g.4xlarge`; resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), want) {
		t.Errorf("GET /runs/r2?machine=c8g.4xlarge: %s %s, want 404 %q", resp.Status, body, want)
	}
}

// TestRunsOfOneMachine checks that a store of one machine lists it once.
func TestRunsOfOneMachine(t *testing.T) {
	srv := testServer(t)
	d := getJSON(t, srv, "/runs/0.2.0")
	wantArray(t, d, 1, "repo.machines", "machines")
	if at(t, d, "machines.0.run.id") != "r2" || at(t, d, "repo.defaultMachine") != at(t, d, "run.machineKey") {
		t.Errorf("machines = %v, default %v", at(t, d, "machines"), at(t, d, "repo.defaultMachine"))
	}
}
