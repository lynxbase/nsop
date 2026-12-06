package suite

import (
	"cmp"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
)

var exampleQueries = []string{"q1", "q2", "q3", "q4", "q5"}

func exampleResult(t testing.TB, name string) *Result {
	t.Helper()
	b, err := os.ReadFile("../../docs/suites/examples/results/" + name + "/result.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseResult(b)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// fixtureResults converts the JSONBench runs of the Systems screen's
// fixture, web/src/lib/systems/fixture.ts, into results: every system at
// 1000m on m6i.8xlarge, LynxDB at four versions.
func fixtureResults(t testing.TB) []*Result {
	t.Helper()
	b, err := os.ReadFile("../../web/src/lib/systems/fixture.ts")
	if err != nil {
		t.Fatal(err)
	}
	field := func(block, name string) string {
		m := regexp.MustCompile(name + `: '([^']*)'`).FindStringSubmatch(block)
		if m == nil {
			return ""
		}
		return m[1]
	}
	num := func(s string) float64 {
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	measured := regexp.MustCompile(`measured\(([\d.]+), ([\d.]+), (\d+),`)
	query := regexp.MustCompile(`(q\d): q\(([\d.]+), \[([\d., ]+)\]`)
	var out []*Result
	for _, block := range strings.Split(string(b), "jsonbenchRun({")[1:] {
		r := &Result{
			Schema:      SchemaVersion,
			Repository:  "lynxbase/lynxdb",
			Suite:       "jsonbench",
			Scale:       Scale{Key: "1000m", Rows: 1e9},
			System:      System{Key: field(block, "system"), Version: field(block, "version")},
			Environment: model.Environment{MachineType: "m6i.8xlarge"},
			Date:        field(block, "date"),
			Status:      Status(cmp.Or(field(block, "status"), "ok")),
		}
		if r.System.Key == "lynxdb" {
			r.Revision = &Revision{Version: r.System.Version, Tag: "v" + r.System.Version}
		}
		if m := measured.FindStringSubmatch(block); m != nil {
			load, rows := num(m[1]), int64(num(m[3]))
			bytes := int64(num(m[2]) * (1 << 30))
			r.Load = &Load{Seconds: &load, Rows: &rows}
			r.Storage = &Storage{Bytes: &bytes}
			for _, q := range query.FindAllStringSubmatch(block, -1) {
				cold := num(q[2])
				qr := QueryResult{Key: q[1], Cold: []*float64{&cold}}
				for h := range strings.SplitSeq(q[3], ",") {
					v := num(h)
					qr.Hot = append(qr.Hot, &v)
				}
				r.Queries = append(r.Queries, qr)
			}
		} else if r.Status != StatusFailed {
			continue // queued: nsop has no such state
		}
		out = append(out, r)
	}
	return out
}

// rank scores own against the newest usable result of each other system
// and returns its combined score and place.
func rank(own *Result, others []*Result) (score float64, place, of int) {
	compared := []*Result{own}
	for _, r := range others {
		if r.Revision == nil && Usable(r) {
			compared = append(compared, r)
		}
	}
	scored, _ := Compare(compared, nil, exampleQueries)
	scores := make([]float64, len(scored))
	for i, s := range scored {
		scores[i] = s.Scores.Combined
	}
	return scores[0], Place(scores[0], scores), len(scored)
}

func TestExampleScores(t *testing.T) {
	own := exampleResult(t, "lynxdb-26.12.2.9")
	score, place, of := rank(own, []*Result{exampleResult(t, "clickhouse-25.11"), exampleResult(t, "victorialogs-1.38")})
	if got := fmt.Sprintf("×%.2f, %d of %d", score, place, of); got != "×1.80, 2 of 3" {
		t.Errorf("LynxDB 26.12.2.9 on the examples: %s, want ×1.80, 2 of 3", got)
	}
}

func TestFixtureScores(t *testing.T) {
	results := fixtureResults(t)
	var own *Result
	for _, r := range results {
		if r.System.Key == "lynxdb" && r.System.Version == "26.12.2.9" {
			own = r
		}
	}
	if own == nil || len(results) != 13 {
		t.Fatalf("read %d results of the fixture, want 13 with LynxDB 26.12.2.9", len(results))
	}
	score, place, of := rank(own, results)
	if got := fmt.Sprintf("×%.2f, %d of %d", score, place, of); got != "×1.83, 2 of 9" {
		t.Errorf("LynxDB 26.12.2.9 on the fixture: %s, want ×1.83, 2 of 9", got)
	}
}

func seconds(vs ...float64) []*float64 {
	out := make([]*float64, len(vs))
	for i := range vs {
		out[i] = &vs[i]
	}
	return out
}

func TestMissingTimes(t *testing.T) {
	full := &Result{Status: StatusOK, Queries: []QueryResult{
		{Key: "q1", Cold: seconds(2), Hot: seconds(1, 0.5)},
		{Key: "q2", Cold: seconds(4), Hot: seconds(3)},
		{Key: "q3", Cold: seconds(400), Hot: seconds(350)},
	}}
	// q2 failed and q3 was not reached: a partial result.
	partial := &Result{Status: StatusPartial, Queries: []QueryResult{
		{Key: "q1", Cold: seconds(1), Hot: seconds(0.2, 0.3)},
		{Key: "q2", Cold: []*float64{nil}, Hot: []*float64{nil, nil}, Error: "out of memory"},
	}}
	queries := []string{"q1", "q2", "q3"}
	scored, _ := Compare([]*Result{full, partial}, nil, queries)
	p := scored[1]
	// The largest time of the partial result is 1 s cold and 0.2 s hot,
	// so each missing time is 2 × 300 s.
	for i, want := range []Cell{
		{Value: 1, Ratio: 1, Best: true},
		{Value: 600, Ratio: TimeRatio(600, 4), Penalty: true},
		{Value: 600, Ratio: TimeRatio(600, 400), Penalty: true},
	} {
		if p.Cold[i] != want {
			t.Errorf("cold cell of %s: %+v, want %+v", queries[i], p.Cold[i], want)
		}
	}
	if c := scored[0].Hot[0]; c.Value != 0.5 || c.Best {
		t.Errorf("hot q1 of the full result: %+v, want 0.5 s and not the best", c)
	}
	// A penalty never sets the best value: q2's best stays the full result's.
	if c := scored[0].Hot[1]; !c.Best || c.Ratio != 1 {
		t.Errorf("hot q2 of the full result: %+v, want the best", c)
	}
	want := geomean([]float64{TimeRatio(0.2, 0.2), TimeRatio(600, 3), TimeRatio(600, 350)})
	if p.Scores.Hot != want || p.Scores.Combined != want || p.Load != nil {
		t.Errorf("scores of the partial result: %+v, want hot and combined %v without load", p.Scores, want)
	}
	// A result whose largest time exceeds 300 s doubles that.
	slow := &Result{Status: StatusOK, Queries: []QueryResult{{Key: "q1", Cold: seconds(500), Hot: seconds(450)}}}
	scored, _ = Compare([]*Result{slow}, nil, queries)
	if c := scored[0].Cold[1]; c.Value != 1000 || !c.Penalty {
		t.Errorf("missing cold q2 after a 500 s query: %+v, want a penalty of 1000 s", c)
	}
}

func TestSecondRow(t *testing.T) {
	a := &Result{Status: StatusOK, Queries: []QueryResult{{Key: "q1", Cold: seconds(2), Hot: seconds(1)}}}
	b := &Result{Status: StatusOK, Queries: []QueryResult{{Key: "q1", Cold: seconds(4), Hot: seconds(3)}}}
	second := &Result{Status: StatusOK, Queries: []QueryResult{{Key: "q1", Cold: seconds(0.5), Hot: seconds(0.5)}}}
	scored, extra := Compare([]*Result{a, b}, []*Result{second}, []string{"q1"})
	if !scored[0].Hot[0].Best || extra[0].Hot[0].Best || extra[0].Hot[0].Ratio >= 1 {
		t.Errorf("a faster second row: compared %+v, second %+v; want the best kept by the compared", scored[0].Hot[0], extra[0].Hot[0])
	}
}

func TestPick(t *testing.T) {
	result := func(id, date string, status Status) Stored {
		return Stored{ID: id, Result: &Result{Date: date, Status: status}}
	}
	for _, c := range []struct {
		name    string
		results []Stored
		want    string
	}{
		{"the newest", []Stored{result("a", "2026-12-01", StatusOK), result("b", "2026-12-03", StatusOK)}, "b"},
		{"partial counts", []Stored{result("a", "2026-12-01", StatusOK), result("b", "2026-12-03", StatusPartial)}, "b"},
		{"a newer failed result does not count", []Stored{result("a", "2026-12-01", StatusPartial), result("b", "2026-12-03", StatusFailed)}, "a"},
		{"failed only", []Stored{result("a", "2026-12-01", StatusFailed), result("b", "2026-12-03", StatusFailed)}, "b"},
		{"same date, greater id", []Stored{result("b", "2026-12-01", StatusOK), result("a", "2026-12-01", StatusOK)}, "b"},
	} {
		got, ok := Pick(c.results)
		if !ok || got.ID != c.want {
			t.Errorf("%s: picked %q, want %q", c.name, got.ID, c.want)
		}
	}
}
