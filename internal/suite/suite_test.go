package suite

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/model"
)

// The examples of docs/suites.md are the test data: every result there
// validates, every import of an original file equals the conversion next to
// it, and the suite.json of the own result is what the declaration gives.
const examples = "../../docs/suites/examples"

var update = flag.Bool("update", false, "rewrite the conversions and suite.json of the examples")

func encode(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// golden compares got with the file at path, or writes it with -update.
func golden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from what the code gives; run go test ./internal/suite -update and check the diff\ngot:\n%s", path, got)
	}
}

func TestDeclarationExample(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(examples, DeclarationFile))
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseDeclaration(data)
	if err != nil {
		t.Fatal(err)
	}
	def, err := d.Definition("jsonbench", os.DirFS(examples))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(def.Texts); n != 15 {
		t.Errorf("%d texts, want 5 queries of 3 systems", n)
	}
	golden(t, filepath.Join(examples, "results/lynxdb-26.12.2.9/suite.json"), encode(t, def))
}

func TestResultExamples(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(examples, "results/*/result.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no example results: %v", err)
	}
	for _, f := range files {
		if *update && hasOriginal(f) {
			continue // TestImports writes it
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		r, err := ParseResult(data)
		if err != nil {
			t.Errorf("%s:\n%v", f, err)
			continue
		}
		// nsop stores a result in this encoding; its ID hashes these bytes.
		golden(t, f, encode(t, r))
	}
}

func hasOriginal(result string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(result), OriginalFile))
	return err == nil
}

func TestImports(t *testing.T) {
	for _, c := range []struct {
		dir    string
		format func([]byte, ImportOptions) (*Result, error)
		url    string
	}{
		{"clickbench-clickhouse", ImportClickBench,
			"https://github.com/ClickHouse/ClickBench/blob/main/clickhouse/results/20261205/c6a.4xlarge.json"},
		{"jsonbench-clickhouse", ImportJSONBench,
			"https://github.com/ClickHouse/ClickBench/blob/main/json/clickhouse/results/20261130/m6i.8xlarge_bluesky_1000m.json"},
		{"jsonbench-legacy-clickhouse", ImportJSONBench,
			"https://github.com/ClickHouse/JSONBench/blob/main/clickhouse/results/m6i.8xlarge_bluesky_1000m.json"},
	} {
		t.Run(c.dir, func(t *testing.T) {
			dir := filepath.Join(examples, "results", c.dir)
			data, err := os.ReadFile(filepath.Join(dir, OriginalFile))
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.format(data, ImportOptions{Repository: "lynxbase/lynxdb", URL: c.url})
			if err != nil {
				t.Fatal(err)
			}
			got := encode(t, r)
			if _, err := ParseResult(got); err != nil {
				t.Fatalf("the conversion does not parse back: %v", err)
			}
			golden(t, filepath.Join(dir, "result.json"), got)
		})
	}
}

func TestImportFailuresAndNulls(t *testing.T) {
	r, err := ImportClickBench([]byte(`{"system": "SQLite", "date": "2025-07-12", "machine": "c6a.large",
		"result": [[1.5, 0.5, null], [null, null, null]], "future_field": 1}`),
		ImportOptions{Repository: "lynxbase/lynxdb"})
	if err != nil {
		t.Fatal(err)
	}
	if r.System.Key != "sqlite" || r.Status != StatusOK || len(r.Queries) != 2 {
		t.Fatalf("got %s %s with %d queries", r.System.Key, r.Status, len(r.Queries))
	}
	if q := r.Queries[0]; q.Error != "" || q.Hot[1] != nil || *q.Hot[0] != 0.5 {
		t.Errorf("q1 = %+v, want hot [0.5 null] without error", q)
	}
	if q := r.Queries[1]; q.Error == "" {
		t.Errorf("q2 has no successful attempt but no error")
	}
	if got := strings.Join(r.Source.Ignored, ","); got != "future_field" {
		t.Errorf("ignored = %q, want future_field", got)
	}

	r, err = ImportJSONBench([]byte(`{"system": "Quickwit", "date": "2026-11-02", "machine": "m6i.8xlarge",
		"dataset_size": 1000000000, "error": "out of memory in the indexer"}`),
		ImportOptions{Repository: "lynxbase/lynxdb"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != StatusFailed || r.Failure != "out of memory in the indexer" || r.Scale.Key != "1000m" {
		t.Errorf("got %s %q at %s, want a failed result at 1000m", r.Status, r.Failure, r.Scale.Key)
	}

	_, err = ImportClickBench([]byte(`{"system": "X", "date": "2026-01-02", "result": [[1, 2, 3]]}`),
		ImportOptions{Repository: "lynxbase/lynxdb", QueryKeys: []string{"q1", "q2"}})
	if err == nil || !strings.Contains(err.Error(), "result: has 1 queries; 2 query keys are given") {
		t.Errorf("err = %v, want a count mismatch", err)
	}
}

// validResult is the smallest valid own result.
func validResult() string {
	return `{
  "schema": 1,
  "repository": "lynxbase/lynxdb",
  "suite": "jsonbench",
  "scale": {"key": "1m", "rows": 1000000},
  "system": {"key": "lynxdb", "name": "LynxDB", "version": "26.12.2.9"},
  "revision": {"commit": "e394d3ab395c9349a2d738b6d3d7fcd45acdf3be"},
  "environment": {"machineType": "m6i.8xlarge"},
  "date": "2026-12-05",
  "status": "ok",
  "source": {"kind": "run", "format": "nsop"},
  "queries": [{"key": "q1", "cold": [0.1], "hot": [0.05]}]
}`
}

func TestResultErrors(t *testing.T) {
	if _, err := ParseResult([]byte(validResult())); err != nil {
		t.Fatalf("the valid result: %v", err)
	}
	for _, c := range []struct{ old, new, want string }{
		{`"hot": [0.05]`, `"hot": [0.05], "colds": [1]`, "queries[0].colds: unknown field"},
		{`"rows": 1000000`, `"rows": "many"`, "scale.rows: is a JSON string, want a whole number"},
		{`"e394d3ab395c9349a2d738b6d3d7fcd45acdf3be"`, `"e394d3a"`, `revision.commit: "e394d3a" is not a full lowercase commit hash`},
		{`"hot": [0.05]`, `"hot": [-1]`, "queries[0].hot[0]: -1 is not a time in seconds"},
		{`"cold": [0.1], "hot": [0.05]`, `"cold": [null]`, "queries[0]: no attempt succeeded and error is empty"},
		{`"status": "ok"`, `"status": "partial"`, "failure: a partial result says why it stopped"},
		{`"hot": [0.05]`, `"hot": [0.05], "values": {"memory": 1}`, `queries[0].values.memory: measure "memory" is not defined in measures`},
		{`"schema": 1`, `"schema": 2`, "schema: 2 is newer than this nsop reads (1); upgrade nsop"},
		{`"date": "2026-12-05"`, `"date": "2026-02-30"`, `date: "2026-02-30" is not a day of the calendar`},
		{`"repository": "lynxbase/lynxdb"`, `"repository": "lynxdb"`, `repository: "lynxdb" is not a repository slug`},
		{`"source": {"kind": "run", "format": "nsop"}`, `"source": {"kind": "run", "format": "nsop", "original": "../x.json"}`, `source.original: "../x.json" is not a file of the result directory`},
	} {
		data := strings.Replace(validResult(), c.old, c.new, 1)
		_, err := ParseResult([]byte(data))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("with %s: err = %v, want %q", c.new, err, c.want)
		}
	}
}

func TestDeclarationErrors(t *testing.T) {
	valid := `schema: 1
system:
  key: lynxdb
  name: LynxDB
suites:
  - key: jsonbench
    title: JSONBench
    dir: bench/jsonbench
    command: [./run.sh]
    scales:
      - { key: 1m, rows: 1000000 }
`
	if _, err := ParseDeclaration([]byte(valid)); err != nil {
		t.Fatalf("the valid declaration: %v", err)
	}
	for _, c := range []struct{ old, new, want string }{
		{"title: JSONBench", "titel: JSONBench", "suites[0].titel: unknown key"},
		{"title: JSONBench", "title: JSONBench\n    title: again", "suites[0].title: is written twice, on lines 7 and 8"},
		{"dir: bench/jsonbench", "dir: ../elsewhere", `suites[0].dir: "../elsewhere" is not a directory inside the repository`},
		{"command: [./run.sh]", "command: ./run.sh", `suites[0].command: is "./run.sh", want a list`},
		{"command: [./run.sh]", "command: [./run.sh]\n    default-scale: 1000m", `suites[0].default-scale: "1000m" is not a declared scale`},
		{"{ key: 1m, rows: 1000000 }", "{ key: 1m, rows: 1 }\n      - { key: 1m, rows: 2 }", `suites[0].scales[1].key: "1m" is declared twice`},
		{"rows: 1000000", "rows: a million", `suites[0].scales[0].rows: is "a million", want a whole number`},
		{"command: [./run.sh]", "command: [./run.sh]\n    timeout: soon", `suites[0].timeout: "soon" is not a duration`},
		{"schema: 1\n", "", "schema: missing; write schema: 1"},
		{"  name: LynxDB", "\tname: LynxDB", "line 4: a tab in the indentation"},
		{"schema: 1", "schema: 1\n---\nschema: 1", "line 2: a second document starts here"},
		{"schema: 1", "schema: [1", "line"},
	} {
		data := strings.Replace(valid, c.old, c.new, 1)
		_, err := ParseDeclaration([]byte(data))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("with %q: err = %v, want %q", c.new, err, c.want)
		}
	}
	for data, want := range map[string]string{
		"":           "the file is empty",
		"- a\n- b\n": "the document is a list, want a mapping",
		// 100 suites, each the same suite of 120 queries.
		"schema: 1\nsuites:\n  - &s {key: s, queries: [" + strings.Repeat("{key: q}, ", 120) + "]}\n" +
			strings.Repeat("  - *s\n", 99): "expand to more than 10000 values",
	} {
		if _, err := ParseDeclaration([]byte(data)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("with %q: err = %v, want %q", data, err, want)
		}
	}
}

// YAML resolves unquoted 1.10 to a number and, in its older version, on and
// no to booleans. Keys, versions and durations must arrive as written.
func TestDeclarationKeepsLiteralText(t *testing.T) {
	d, err := ParseDeclaration([]byte(`schema: 1
system: {key: lynxdb, name: LynxDB, tags: [1.10, 25.11, on, no, 0x1F]}
suites:
  - key: 1.10
    title: 25.11
    dir: bench
    command: [./run.sh, 1.10]
    timeout: 12h
    default-scale: 1000m
    scales: [{key: 1000m, rows: 1e9}, {key: 1.10, rows: 10}]
    queries: [{key: on}, {key: no}, {key: 007}]
`))
	if err != nil {
		t.Fatal(err)
	}
	s := d.Suites[0]
	got := []string{s.Key, s.Title, s.Command[1], s.DefaultScale, s.Scales[0].Key, s.Scales[1].Key,
		s.Queries[0].Key, s.Queries[1].Key, s.Queries[2].Key}
	want := []string{"1.10", "25.11", "1.10", "1000m", "1000m", "1.10", "on", "no", "007"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if !slices.Equal(d.System.Tags, []string{"1.10", "25.11", "on", "no", "0x1F"}) {
		t.Errorf("tags = %q", d.System.Tags)
	}
	if s.Timeout.Duration != 12*time.Hour || s.Scales[0].Rows != 1e9 {
		t.Errorf("timeout %v, rows %d", s.Timeout.Duration, s.Scales[0].Rows)
	}
}

func TestEnvironmentID(t *testing.T) {
	e := Environment{MachineType: "m6i.8xlarge", CPU: "Intel(R) Xeon(R) Platinum 8375C CPU @ 2.90GHz",
		Cores: 32, MemoryBytes: 133_984_256_000, OS: "linux", Arch: "amd64"}
	same := e
	same.CPU = "  intel(r) xeon(r)  platinum 8375c cpu @ 2.90ghz"
	same.MemoryBytes += 50 << 20 // another kernel reserves 50 MiB less
	same.OSVersion, same.Kernel, same.Note = "Ubuntu 24.04", "6.8.0-1021-aws", "dedicated"
	same.Nodes = 1
	// The ID appears in URLs and in the logs of stored results, so its
	// canonical form must not change.
	if id := e.ID(); id != "7004ce3f6e02" {
		t.Errorf("ID() = %s, want 7004ce3f6e02", id)
	}
	if e.ID() != same.ID() {
		t.Errorf("IDs differ for the same facts: %s, %s", e.ID(), same.ID())
	}
	for name, change := range map[string]func(*Environment){
		"name":    func(e *Environment) { e.Name = "lab-a" },
		"cores":   func(e *Environment) { e.Cores = 16 },
		"memory":  func(e *Environment) { e.MemoryBytes /= 2 },
		"arch":    func(e *Environment) { e.Arch = "arm64" },
		"no cpu":  func(e *Environment) { e.CPU = "" },
		"cluster": func(e *Environment) { e.Nodes = 3 },
	} {
		other := e
		change(&other)
		if other.ID() == e.ID() {
			t.Errorf("%s: the ID did not change", name)
		}
	}
	if m := e.Machine(); m != "m6i.8xlarge" {
		t.Errorf("Machine() = %q", m)
	}
	if m := (Environment{MachineType: "c6a.4xlarge", Nodes: 3}).Machine(); m != "c6a.4xlarge-x3" {
		t.Errorf("Machine() of a cluster = %q", m)
	}
	if bare := (Environment{CPU: "Apple M4 Pro"}); bare.Machine() != bare.ID() {
		t.Errorf("Machine() without type or name = %q, want the ID", bare.Machine())
	}
}

// laptopRun is a run.json as nsop run writes it before environments have
// names: what the store holds today.
func laptopRun() *model.Run {
	return &model.Run{
		Commit:  "e394d3ab395c9349a2d738b6d3d7fcd45acdf3be",
		Tag:     "v26.12.2.9-stable",
		Version: "26.12.2.9",
		Machine: model.Machine{CPU: "Apple M4 Pro", Cores: 12, MemoryBytes: 25_769_803_776},
		Go:      model.GoEnv{GOOS: "darwin", GOARCH: "arm64"},
	}
}

func TestMatchRun(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(examples, "results/lynxdb-26.12.2.9/result.json"))
	if err != nil {
		t.Fatal(err)
	}
	own, err := ParseResult(data)
	if err != nil {
		t.Fatal(err)
	}
	m6i := &model.Run{
		Commit: own.Revision.Commit, Tag: own.Revision.Tag, Version: own.Revision.Version,
		Machine: model.Machine{Type: "m6i.8xlarge", CPU: own.Environment.CPU, Cores: 32, MemoryBytes: 133_984_100_352},
		Go:      model.GoEnv{GOOS: "linux", GOARCH: "amd64"},
	}
	withRevision := func(rev Revision) *Result {
		r := *own
		r.Revision = &rev
		return &r
	}
	withEnv := func(e Environment) *Result {
		r := *own
		r.Environment = e
		return &r
	}
	other := *own
	other.Revision = nil
	other.System = System{Key: "clickhouse", Name: "ClickHouse"}

	for _, c := range []struct {
		name string
		r    *Result
		run  *model.Run
		repo string
		want Match
	}{
		{"same commit and environment", own, m6i, "lynxbase/lynxdb", Matched},
		{"slug in another case", own, m6i, "LynxBase/LynxDB", Matched},
		{"another system", &other, m6i, "lynxbase/lynxdb", NotOwn},
		{"another repository", own, m6i, "lynxbase/filetrace", OtherRepository},
		{"another commit", withRevision(Revision{Commit: "ee2880531a688111b91395b79a20afa1d498b8dd"}), m6i, "lynxbase/lynxdb", OtherRevision},
		{"same commit on the laptop", own, laptopRun(), "lynxbase/lynxdb", OtherEnvironment},
		{"another commit on the laptop", withRevision(Revision{Commit: "ee2880531a688111b91395b79a20afa1d498b8dd"}), laptopRun(), "lynxbase/lynxdb", OtherRevision},
		{"tag only", withRevision(Revision{Tag: "v26.12.2.9-stable"}), m6i, "lynxbase/lynxdb", Matched},
		{"tag written as the version", withRevision(Revision{Tag: "26.12.2.9"}), m6i, "lynxbase/lynxdb", Matched},
		{"tag of another release", withRevision(Revision{Tag: "v26.12.1.106-stable"}), m6i, "lynxbase/lynxdb", OtherRevision},
		{"named environment against an unnamed run", withEnv(func() Environment { e := own.Environment; e.Name = "bench-a"; return e }()), m6i, "lynxbase/lynxdb", OtherEnvironment},
		{"machine type only, as imports record it", withEnv(Environment{MachineType: "m6i.8xlarge", OS: "linux"}), m6i, "lynxbase/lynxdb", OtherEnvironment},
		{"result on the laptop, run on the laptop", withEnv(EnvironmentOfRun(laptopRun())), laptopRun(), "lynxbase/lynxdb", Matched},
	} {
		got := MatchRun(c.r, FactsOfRun(c.run, c.repo))
		if got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
