package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pprof "github.com/google/pprof/profile"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
)

var (
	envA = model.Environment{MachineType: "m6i.8xlarge", CPU: "Intel Xeon", Cores: 32, MemoryBytes: 128 << 30, OS: "linux", Arch: "amd64", Disk: "gp3 1.5 TB"}
	// envB is another environment on the same machine.
	envB = model.Environment{MachineType: "m6i.8xlarge", Name: "noisy", CPU: "Intel Xeon", Cores: 32, MemoryBytes: 128 << 30, OS: "linux", Arch: "amd64"}
)

func secs(vs ...float64) []*float64 {
	out := make([]*float64, len(vs))
	for i := range vs {
		out[i] = &vs[i]
	}
	return out
}

// testResult makes a result of system at revision rev (nil for another
// system) on jsonbench 1000m with one query.
func testResult(id, system string, rev *suite.Revision, env model.Environment, date string, status suite.Status, hot float64) *resultData {
	r := &suite.Result{
		Schema: 1, Repository: "lynxbase/lynxdb", Suite: "jsonbench", Scale: suite.Scale{Key: "1000m", Rows: 1e9},
		System: suite.System{Key: system, Name: system}, Revision: rev, Environment: env, Date: date, Status: status,
	}
	if status != suite.StatusFailed {
		r.Queries = []suite.QueryResult{{Key: "q1", Cold: secs(hot * 3), Hot: secs(hot)}}
	} else {
		r.Failure = "load failed"
	}
	return &resultData{id: id, result: r}
}

func TestRunSuites(t *testing.T) {
	ok, partial, failed := suite.StatusOK, suite.StatusPartial, suite.StatusFailed
	rels := map[string]*model.Run{}
	var runs []*model.Run
	for i, v := range []string{"1.0", "1.1", "1.2", "1.3", "1.4", "1.5"} {
		r := release("r"+v, v, i+1, "c"+v, nil, model.StatusOK, nil)
		rels[v] = r
		runs = append(runs, r)
	}
	nightly := other("n1", model.KindNightly, "main", 20, "n1", rels["1.5"], model.StatusOK, nil)
	two := release("s1", "1.0", 9, "c1.0", nil, model.StatusOK, nil)
	runs = append(runs, nightly, two)
	for _, r := range runs {
		r.Repo = model.Repo{GitHub: "lynxbase/lynxdb"}
		r.Environment = &envA
	}
	two.Repo = model.Repo{GitHub: "acme/two"}
	var data []*runData
	for _, r := range runs {
		data = append(data, &runData{id: r.ID, token: "t", run: r})
	}
	s := newSnapshot("token", data)

	rev := func(v string) *suite.Revision { return &suite.Revision{Commit: sha("c" + v), Version: v} }
	s.indexSuites([]*resultData{
		testResult("ch", "clickhouse", nil, model.Environment{MachineType: "m6i.8xlarge"}, "2026-11-30", ok, 1),
		testResult("a1", "lynxdb", rev("1.0"), envA, "2026-12-01", ok, 2),
		// A newer failed result of the slot does not count.
		testResult("a2", "lynxdb", rev("1.0"), envA, "2026-12-02", failed, 0),
		testResult("b1", "lynxdb", rev("1.1"), envA, "2026-12-01", partial, 0.5),
		testResult("c1", "lynxdb", rev("1.2"), envA, "2026-12-01", failed, 0),
		testResult("d1", "lynxdb", rev("1.3"), envB, "2026-12-01", ok, 1),
		// A result imported by hand with only a tag.
		testResult("f1", "lynxdb", &suite.Revision{Tag: "v1.5"}, envA, "2026-12-01", ok, 1),
	})

	for _, c := range []struct {
		run  *model.Run
		want string
	}{
		{rels["1.0"], "ok a1 ×1.99, 2 of 2"},
		{rels["1.1"], "partial b1 ×1.00, 1 of 2"},
		{rels["1.2"], "failed c1"},
		{rels["1.3"], "other-environment d1"},
		{rels["1.4"], "not-run"},
		{rels["1.5"], "ok f1 ×1.00, 1 of 2"},
		{nightly, "not-run"},
	} {
		run := s.Resolve(c.run.ID)
		rs := s.RunSuites(run, false)
		if len(rs) != 1 {
			t.Fatalf("run %s: %d columns, want 1", c.run.ID, len(rs))
		}
		got := rs[0].State()
		if r := rs[0].Result; r != nil {
			got += " " + r.ID
			if rs[0].Matched && r.Figure != nil {
				got += fmt.Sprintf(" ×%.2f, %d of %d", *r.Figure.Score, r.Figure.Place, r.Figure.Of)
			}
		}
		if got != c.want {
			t.Errorf("run %s: %s, want %s", c.run.ID, got, c.want)
		}
	}
	if rs := s.RunSuites(s.Resolve("s1"), false); rs != nil {
		t.Errorf("a run of a repository without suite results: %v, want nil", rs)
	}
	if r := s.SuiteResult("d1"); r.Run == nil || r.Run.ID != "r1.3" || r.Matched {
		t.Errorf("the run of a result in another environment: %v, matched %v; want r1.3, false", r.Run, r.Matched)
	}
}

func exampleData(t testing.TB, names ...string) []*resultData {
	t.Helper()
	var out []*resultData
	for _, name := range names {
		dir := "../../docs/suites/examples/results/" + name
		b, err := os.ReadFile(dir + "/result.json")
		if err != nil {
			t.Fatal(err)
		}
		r, err := suite.ParseResult(b)
		if err != nil {
			t.Fatal(err)
		}
		d := &resultData{id: name, result: r}
		if b, err := os.ReadFile(dir + "/suite.json"); err == nil {
			d.def = new(suite.Definition)
			if err := json.Unmarshal(b, d.def); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, d)
	}
	return out
}

func TestSuiteView(t *testing.T) {
	s := newSnapshot("token", nil)
	s.indexSuites(exampleData(t, "lynxdb-26.12.2.9", "clickhouse-25.11", "victorialogs-1.38"))
	repo := s.SuiteRepository("LynxBase/LynxDB")
	st := repo.Suite("jsonbench")
	if st == nil || st.Title != "JSONBench" || st.DefaultScale != "1000m" || len(st.Queries) != 5 {
		t.Fatalf("suite: %+v", st)
	}
	m := st.DefaultMachine("1000m")
	if m == nil || m.Label != "m6i.8xlarge" || m.Spec != "32 cores, 125 GiB, gp3 1.5 TB" {
		t.Fatalf("default machine: %+v", m)
	}
	v, err := st.View(st.Field("1000m", m.Key), ViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range v.Ranked {
		got = append(got, fmt.Sprintf("%s ×%.2f %d", r.Result.System.Key, *r.Scores.Combined, r.Place))
	}
	if want := "clickhouse ×1.54 1, lynxdb ×1.80 2, victorialogs ×2.99 3"; strings.Join(got, ", ") != want {
		t.Errorf("ranked: %s, want %s", strings.Join(got, ", "), want)
	}
	if f := s.SuiteResult("lynxdb-26.12.2.9").Figure; f == nil || fmt.Sprintf("×%.2f, %d of %d", *f.Score, f.Place, f.Of) != "×1.80, 2 of 3" {
		t.Errorf("figure of LynxDB 26.12.2.9: %+v, want ×1.80, 2 of 3", f)
	}

	v, err = st.View(st.Field("1000m", m.Key), ViewOptions{Types: []string{"search"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Ranked) != 2 || v.Ranked[0].Place != 1 || len(v.Systems) != 3 {
		t.Errorf("with type search: %d ranked, first place %d, %d systems; want 2, 1, 3", len(v.Ranked), v.Ranked[0].Place, len(v.Systems))
	}
	if _, err := st.View(st.Field("1000m", m.Key), ViewOptions{Version: "9.9"}); err == nil {
		t.Error("an unknown version gave no error")
	}
}

func TestMachineLabel(t *testing.T) {
	laptop := model.Environment{CPU: "Apple M4 Pro", Cores: 12, MemoryBytes: 24 << 30, OS: "darwin", Arch: "arm64"}
	m := describeMachine(laptop.Machine(), []model.Environment{laptop})
	if m.Key != laptop.ID() || m.Label != "Apple M4 Pro, 12 cores, 24 GiB" || m.Spec != "12 cores, 24 GiB" {
		t.Errorf("machine without a type or name: %+v", m)
	}
	m = describeMachine("c6a.4xlarge", []model.Environment{{MachineType: "c6a.4xlarge"}})
	if m.Label != "c6a.4xlarge" || m.Spec != "" {
		t.Errorf("machine with only a type: %+v", m)
	}
}

// TestMachineSpec checks that the spec of a machine states each fact only
// when every result's environment states it alike, in any order.
func TestMachineSpec(t *testing.T) {
	own := model.Environment{Name: "32vcpu-128gb", Cores: 32, MemoryBytes: 124 << 30, Disk: "gp3 1000 GB, 16000 IOPS, 1000 MB/s", Note: "AWS m6i.8xlarge, eu-north-1"}
	imported := model.Environment{Name: "32vcpu-128gb", Cores: 32, MemoryBytes: 128 << 30, Note: "GCP n2-standard-32, 3 TB pd-ssd"}
	bare := model.Environment{Name: "32vcpu-128gb"}
	for _, c := range []struct {
		name string
		envs []model.Environment
		want string
	}{
		{"all equal", []model.Environment{own, own}, "32 cores, 124 GiB, gp3 1000 GB, 16000 IOPS, 1000 MB/s"},
		{"memory and disk differ", []model.Environment{own, imported, imported}, "32 cores"},
		{"memory and disk differ, other order", []model.Environment{imported, own, imported}, "32 cores"},
		{"none common", []model.Environment{own, bare}, ""},
	} {
		if m := describeMachine("32vcpu-128gb", c.envs); m.Spec != c.want || m.Label != "32vcpu-128gb" {
			t.Errorf("%s: label %q, spec %q; want spec %q", c.name, m.Label, m.Spec, c.want)
		}
	}
}

// BenchmarkSuiteView ranks a suite of 43 queries at one scale and machine
// with 20 other systems and 30 revisions of the own system, as GET
// /api/v1/suites/{suite} does on each request.
func BenchmarkSuiteView(b *testing.B) {
	const systems, queries, revisions = 20, 43, 30
	result := func(id, system string, rev *suite.Revision, seed float64) *resultData {
		load, rows, bytes := 1000+seed, int64(1e9), int64(1e11+seed*1e9)
		r := &suite.Result{
			Schema: 1, Repository: "lynxbase/lynxdb", Suite: "clickbench", Scale: suite.Scale{Key: "100m", Rows: 1e8},
			System: suite.System{Key: system, Name: system}, Revision: rev, Environment: model.Environment{MachineType: "c6a.4xlarge"},
			Date: "2026-12-01", Status: suite.StatusOK, Load: &suite.Load{Seconds: &load, Rows: &rows}, Storage: &suite.Storage{Bytes: &bytes},
		}
		for q := range queries {
			t := 0.05 + seed*float64(q%7)/10
			r.Queries = append(r.Queries, suite.QueryResult{Key: fmt.Sprintf("q%d", q), Cold: secs(t * 2), Hot: secs(t, t*1.1, t*0.9)})
		}
		return &resultData{id: id, result: r}
	}
	var data []*resultData
	for i := range systems {
		data = append(data, result(fmt.Sprintf("s%02d", i), fmt.Sprintf("system%02d", i), nil, float64(i+1)))
	}
	for i := range revisions {
		data = append(data, result(fmt.Sprintf("r%02d", i), "lynxdb", &suite.Revision{Commit: sha(fmt.Sprintf("c%02d", i)), Version: fmt.Sprintf("1.%d", i)}, 1.5))
	}
	s := newSnapshot("token", nil)
	s.indexSuites(data)
	st := s.SuiteRepositories()[0].Suite("clickbench")
	f := st.Field("100m", "c6a.4xlarge")
	opt := ViewOptions{Second: "1.3"}
	for b.Loop() {
		if _, err := st.View(f, opt); err != nil {
			b.Fatal(err)
		}
	}
}

// TestResultProfileModule reads a query profile of a result first without
// the module of its repository, as before a run of its revision is stored,
// then with it.
func TestResultProfileModule(t *testing.T) {
	fn := &pprof.Function{ID: 1, Name: "example.com/m/pkg/a.match", Filename: "example.com/m/pkg/a/a.go"}
	loc := &pprof.Location{ID: 1, Line: []pprof.Line{{Function: fn, Line: 3}}}
	p := &pprof.Profile{
		SampleType: []*pprof.ValueType{{Type: "samples", Unit: "count"}, {Type: "cpu", Unit: "nanoseconds"}},
		Function:   []*pprof.Function{fn}, Location: []*pprof.Location{loc},
		Sample: []*pprof.Sample{{Location: []*pprof.Location{loc}, Value: []int64{1, 10_000_000}}},
	}
	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "files", "q1.cpu.pprof"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const id = "20261205-jsonbench-lynxdb-1000m-00000000"
	if err := st.AddResult(id, dir, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	cat, err := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), 0)
	if err != nil {
		t.Fatal(err)
	}
	r := &SuiteResult{ID: id}
	for _, c := range []struct {
		module string
		want   profile.Origin
	}{{"", profile.OriginDep}, {"example.com/m", profile.OriginRepo}} {
		tree, err := cat.ResultTree(r, "files/q1.cpu.pprof", c.module, profile.CPU)
		if err != nil {
			t.Fatal(err)
		}
		if got := tree.Functions[0].Origin; got != c.want {
			t.Errorf("module %q: origin %s, want %s", c.module, got, c.want)
		}
	}
}

// TestSearchBenchScoring checks that a suite scored as SearchBench places
// results and gives its figure by the hot score, with no combined score.
func TestSearchBenchScoring(t *testing.T) {
	data := exampleData(t, "lynxdb-26.12.2.9", "clickhouse-25.11", "victorialogs-1.38")
	for _, d := range data {
		if d.def != nil {
			d.def.Scoring = suite.ScoringSearchBench
		}
	}
	s := newSnapshot("token", nil)
	s.indexSuites(data)
	st := s.SuiteRepository("LynxBase/LynxDB").Suite("jsonbench")
	v, err := st.View(st.Field("1000m", st.DefaultMachine("1000m").Key), ViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range v.Ranked {
		if r.Scores.Combined != nil {
			t.Errorf("%s has a combined score", r.Result.System.Key)
		}
		got = append(got, fmt.Sprintf("%s ×%.2f %d", r.Result.System.Key, *r.Scores.Hot, r.Place))
	}
	for i, r := range v.Ranked {
		if r.Place != i+1 || i > 0 && *r.Scores.Hot < *v.Ranked[i-1].Scores.Hot {
			t.Errorf("ranked by hot score: %s", strings.Join(got, ", "))
		}
		if r.Result.ID == "lynxdb-26.12.2.9" {
			if f := r.Result.Figure; f == nil || f.Score == nil || *f.Score != *r.Scores.Hot || f.Place != r.Place {
				t.Errorf("figure of LynxDB: %+v, want its hot score and place %d", f, r.Place)
			}
		}
	}
}

// TestReplaceSameID imports a stored result again with only its suite.json
// changed: skipped without --replace, rewritten in place with it, and the
// catalog then scores the suite by the new suite.json.
func TestReplaceSameID(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "result")
	if err := os.CopyFS(dir, os.DirFS("../../docs/suites/examples/results/lynxdb-26.12.2.9")); err != nil {
		t.Fatal(err)
	}
	first, err := suite.Add(st, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), 0)
	if err != nil {
		t.Fatal(err)
	}
	scoring := func() suite.Scoring {
		t.Helper()
		snap, err := cat.Reload()
		if err != nil {
			t.Fatal(err)
		}
		return snap.SuiteRepository("lynxbase/lynxdb").Suite("jsonbench").Scoring()
	}
	if s := scoring(); s != suite.ScoringNsop {
		t.Fatalf("scoring before = %q", s)
	}

	defPath := filepath.Join(dir, suite.DefinitionFile)
	var def map[string]any
	b, err := os.ReadFile(defPath)
	if err == nil {
		err = json.Unmarshal(b, &def)
	}
	if err != nil {
		t.Fatal(err)
	}
	def["scoring"] = "searchbench"
	if b, err = json.Marshal(def); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(defPath, b, 0o644); err != nil {
		t.Fatal(err)
	}

	a, err := suite.Add(st, dir, false)
	if err != nil || !a.Existed || a.ID != first.ID {
		t.Fatalf("Add without replace = %+v, %v; want %s skipped", a, err, first.ID)
	}
	if s := scoring(); s != suite.ScoringNsop {
		t.Errorf("scoring after Add without replace = %q", s)
	}
	a, err = suite.Add(st, dir, true)
	if err != nil || a.Existed || a.ID != first.ID || strings.Join(a.Rewritten, ",") != suite.DefinitionFile || len(a.Replaced) != 0 {
		t.Fatalf("Add with replace = %+v, %v; want %s rewritten for suite.json", a, err, first.ID)
	}
	if s := scoring(); s != suite.ScoringSearchBench {
		t.Errorf("scoring after the replace = %q, want searchbench", s)
	}
	if a, err := suite.Add(st, dir, true); err != nil || !a.Existed {
		t.Errorf("Add with replace of an equal result = %+v, %v; want it skipped", a, err)
	}
}
