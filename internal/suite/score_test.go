package suite

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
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

// fixtureResults returns the JSONBench results that the Systems screen's
// fixture held before the screens read the API, one per line of
// testdata/fixture-jsonbench.json: every system at 1000m on m6i.8xlarge,
// LynxDB at four versions, Quickwit failed.
func fixtureResults(t testing.TB) []*Result {
	t.Helper()
	b, err := os.ReadFile("testdata/fixture-jsonbench.json")
	if err != nil {
		t.Fatal(err)
	}
	var out []*Result
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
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
	scored, _ := Compare(compared, nil, exampleQueries, MissingPenalty)
	return *scored[0].Scores.Combined, Places(scored)[0], len(scored)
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
	scored, _ := Compare([]*Result{full, partial}, nil, queries, MissingPenalty)
	p := scored[1]
	// The largest time of the partial result is 1 s cold and 0.2 s hot,
	// so each missing time is 2 × 300 s.
	for i, want := range []Cell{
		{Value: 1, Ratio: 1, Best: true},
		{Value: 600, Ratio: TimeRatio(600, 4), Penalty: true},
		{Value: 600, Ratio: TimeRatio(600, 400), Penalty: true},
	} {
		if *p.Cold[i] != want {
			t.Errorf("cold cell of %s: %+v, want %+v", queries[i], *p.Cold[i], want)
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
	if *p.Scores.Hot != want || *p.Scores.Combined != want || p.Load != nil || p.Completed != (Completed{Cold: 1, Hot: 1, Of: 3}) {
		t.Errorf("scores of the partial result: %+v, want hot and combined %v without load", p.Scores, want)
	}
	// A result whose largest time exceeds 300 s doubles that.
	slow := &Result{Status: StatusOK, Queries: []QueryResult{{Key: "q1", Cold: seconds(500), Hot: seconds(450)}}}
	scored, _ = Compare([]*Result{slow}, nil, queries, MissingPenalty)
	if c := scored[0].Cold[1]; c.Value != 1000 || !c.Penalty {
		t.Errorf("missing cold q2 after a 500 s query: %+v, want a penalty of 1000 s", c)
	}
}

// TestCoverage checks that under MissingCoverage a missing time has no
// cell and no part in the scores, and that more completed queries rank
// first, ties sharing a place and a result without one coming last.
func TestCoverage(t *testing.T) {
	q := func(key string, v float64) QueryResult {
		return QueryResult{Key: key, Cold: seconds(v), Hot: seconds(v)}
	}
	failed := QueryResult{Key: "q3", Cold: []*float64{nil}, Hot: []*float64{nil}, Error: "unsupported"}
	all := &Result{Status: StatusOK, Queries: []QueryResult{q("q1", 4), q("q2", 4), q("q3", 4)}}
	failedOne := &Result{Status: StatusPartial, Queries: []QueryResult{q("q1", 1), q("q2", 1), failed}}
	lackingOne := &Result{Status: StatusPartial, Queries: []QueryResult{q("q1", 1), q("q2", 1)}}
	none := &Result{Status: StatusPartial}
	second := &Result{Status: StatusPartial, Queries: []QueryResult{q("q1", 0.5)}}
	queries := []string{"q1", "q2", "q3"}

	scored, extra := Compare([]*Result{none, failedOne, all, lackingOne}, []*Result{second}, queries, MissingCoverage)
	slow := geomean([]float64{TimeRatio(4, 1), TimeRatio(4, 1), 1})
	for i, want := range []struct {
		hot   *float64
		done  int
		place int
	}{
		{nil, 0, 4},
		{ptr(1.0), 2, 2},
		{&slow, 3, 1},
		{ptr(1.0), 2, 2},
	} {
		s := scored[i]
		got := Places(scored)[i]
		if !equalScore(s.Scores.Hot, want.hot) || !equalScore(s.Scores.Combined, want.hot) || s.Completed.Hot != want.done || s.Completed.Of != 3 || got != want.place {
			t.Errorf("result %d: hot %v, combined %v, %d of %d completed, place %d; want %v, %d of 3, place %d",
				i, s.Scores.Hot, s.Scores.Combined, s.Completed.Hot, s.Completed.Of, got, want.hot, want.done, want.place)
		}
	}
	if scored[0].Scores.Cold != nil || scored[1].Hot[2] != nil || scored[3].Cold[2] != nil {
		t.Errorf("missing times have cells or scores: %+v, %+v, %+v", scored[0].Scores, scored[1].Hot[2], scored[3].Cold[2])
	}
	if c := scored[2].Hot[2]; c == nil || !c.Best || c.Penalty {
		t.Errorf("hot q3 of the only result with it: %+v, want the best", c)
	}
	// The second row is ratioed against the compared results and sets no
	// best value.
	s := extra[0]
	if s.Completed.Hot != 1 || s.Hot[1] != nil || s.Hot[0].Best || *s.Scores.Hot != TimeRatio(0.5, 1) {
		t.Errorf("second row: %d completed, cells %+v, hot %v", s.Completed.Hot, s.Hot, *s.Scores.Hot)
	}
}

func equalScore(a, b *float64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func TestSecondRow(t *testing.T) {
	a := &Result{Status: StatusOK, Queries: []QueryResult{{Key: "q1", Cold: seconds(2), Hot: seconds(1)}}}
	b := &Result{Status: StatusOK, Queries: []QueryResult{{Key: "q1", Cold: seconds(4), Hot: seconds(3)}}}
	second := &Result{Status: StatusOK, Queries: []QueryResult{{Key: "q1", Cold: seconds(0.5), Hot: seconds(0.5)}}}
	scored, extra := Compare([]*Result{a, b}, []*Result{second}, []string{"q1"}, MissingPenalty)
	if !scored[0].Hot[0].Best || extra[0].Hot[0].Best || extra[0].Hot[0].Ratio >= 1 {
		t.Errorf("a faster second row: compared %+v, second %+v; want the best kept by the compared", scored[0].Hot[0], extra[0].Hot[0])
	}

	// No compared result has a load time or a storage size to ratio the
	// second row's against: they are left out of its scores.
	load, bytes := 100.0, int64(1<<30)
	second.Load, second.Storage = &Load{Seconds: &load}, &Storage{Bytes: &bytes}
	_, extra = Compare([]*Result{a}, []*Result{second}, []string{"q1"}, MissingPenalty)
	s := extra[0]
	if want := TimeRatio(0.5, 1); s.Load != nil || s.Storage != nil || *s.Scores.Combined != want {
		t.Errorf("second row with the only load and storage: load %+v, storage %+v, combined %v; want neither and %v", s.Load, s.Storage, *s.Scores.Combined, want)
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
