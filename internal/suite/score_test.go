package suite

import (
	"encoding/json"
	"fmt"
	"math"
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
	scored, _ := Compare(compared, nil, exampleQueries, ScoringNsop)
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
	scored, _ := Compare([]*Result{full, partial}, nil, queries, ScoringNsop)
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
	scored, _ = Compare([]*Result{slow}, nil, queries, ScoringNsop)
	if c := scored[0].Cold[1]; c.Value != 1000 || !c.Penalty {
		t.Errorf("missing cold q2 after a 500 s query: %+v, want a penalty of 1000 s", c)
	}
}

// TestSearchBench checks that under ScoringSearchBench a missing time has
// no cell and no part in the scores, that there is no combined score, and
// that results place by the hot score with more completed queries first,
// ties sharing a place and a result without one coming last.
func TestSearchBench(t *testing.T) {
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

	scored, extra := Compare([]*Result{none, failedOne, all, lackingOne}, []*Result{second}, queries, ScoringSearchBench)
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
		if !equalScore(s.Scores.Hot, want.hot) || !equalScore(s.Score(), want.hot) || s.Scores.Combined != nil || s.Completed.Hot != want.done || s.Completed.Of != 3 || got != want.place {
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
	scored, extra := Compare([]*Result{a, b}, []*Result{second}, []string{"q1"}, ScoringNsop)
	if !scored[0].Hot[0].Best || extra[0].Hot[0].Best || extra[0].Hot[0].Ratio >= 1 {
		t.Errorf("a faster second row: compared %+v, second %+v; want the best kept by the compared", scored[0].Hot[0], extra[0].Hot[0])
	}

	// No compared result has a load time or a storage size to ratio the
	// second row's against: they are left out of its scores.
	load, bytes := 100.0, int64(1<<30)
	second.Load, second.Storage = &Load{Seconds: &load}, &Storage{Bytes: &bytes}
	_, extra = Compare([]*Result{a}, []*Result{second}, []string{"q1"}, ScoringNsop)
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

// TestClickBench checks ClickBench's rules on three results, by the
// formula of its README and index.html worked out by hand: hot times only
// where every hot attempt succeeded, best hot values from any successful
// attempt, a query no one answered left out, eligibility by tags and
// thresholds, and the weighted combined score over its own baselines.
func TestClickBench(t *testing.T) {
	q := func(key string, cold *float64, hot ...*float64) QueryResult {
		return QueryResult{Key: key, Cold: []*float64{cold}, Hot: hot}
	}
	s := func(v float64) *float64 { return &v }
	result := func(tags []string, load float64, bytes int64, qs ...QueryResult) *Result {
		return &Result{Status: StatusOK, System: System{Tags: tags}, Load: &Load{Seconds: &load}, Storage: &Storage{Bytes: &bytes}, Queries: qs}
	}
	a := result(nil, 100, 2e9, q("q1", s(2), s(1), s(1.2)), q("q2", s(4), s(3), nil))
	b := result([]string{"in-memory"}, 1, 4e9, q("q1", s(1), s(0.5), s(0.6)), q("q2", s(2), s(2), s(2)))
	c := result([]string{"no-cold"}, 50, 5e8, q("q1", s(3), s(2), s(2)))
	scored, _ := Compare([]*Result{a, b, c}, nil, []string{"q1", "q2", "q3"}, ScoringClickBench)
	sa, sb, sc := scored[0], scored[1], scored[2]
	near := func(x *float64, want float64) bool { return x != nil && math.Abs(*x-want) < 1e-12 }

	// a's q2 has a failed hot attempt: no hot time, a penalty of
	// 2 × max(300 s, 1 s). q3 has no time anywhere and is no term.
	if c := sa.Hot[1]; c == nil || !c.Penalty || !c.AttemptFailed || c.Value != 600 || sa.Hot[2] != nil {
		t.Errorf("a's hot q2 and q3: %+v, %+v; want a 600 s penalty after a failed attempt, and no cell", sa.Hot[1], sa.Hot[2])
	}
	// The best hot values are 0.5 s (b) and 2 s (b); the best cold values
	// are a's, the only result with a true cold run.
	if !near(sa.Scores.Hot, math.Sqrt(TimeRatio(1, 0.5)*TimeRatio(600, 2))) || !near(sa.Scores.Cold, 1) {
		t.Errorf("a: hot %v, cold %v", *sa.Scores.Hot, *sa.Scores.Cold)
	}
	// Combined compares a and c, b being in-memory: best hot 1 s for q1
	// and 3 s for q2, from a's attempt that succeeded; smallest load 50 s;
	// smallest size a's, c's being under 1e9 bytes.
	hotA := math.Sqrt(TimeRatio(1, 1) * TimeRatio(600, 3))
	if want := math.Pow(hotA, 0.6) * math.Pow(100.0/50, 0.1); !near(sa.Scores.Combined, want) {
		t.Errorf("a's combined: %v, want %v", *sa.Scores.Combined, want)
	}
	// c has no cold run, so its 20% goes to hot, and no size, so the rest
	// is divided by 0.9.
	hotC := math.Sqrt(TimeRatio(2, 1) * TimeRatio(600, 3))
	if want := math.Pow(hotC, 0.8/0.9); !near(sc.Scores.Combined, want) || sc.Scores.Cold != nil || sc.Scores.Storage != nil {
		t.Errorf("c: combined %v (want %v), cold %v, storage %v", *sc.Scores.Combined, want, sc.Scores.Cold, sc.Scores.Storage)
	}
	// b is ranked by hot run and size only, and comes last.
	if sb.Scores.Combined != nil || sb.Scores.Cold != nil || sb.Scores.Load != nil || !near(sb.Scores.Hot, 1) ||
		!near(sb.Scores.Storage, 2) || !sb.Cold[0].Unranked || !sb.Load.Unranked || !sb.Hot[0].Best {
		t.Errorf("b: %+v, cold cell %+v, load %+v", sb.Scores, sb.Cold[0], sb.Load)
	}
	if got := Places(scored); got[1] != 3 || got[0]+got[2] != 3 {
		t.Errorf("places %v, want b last", got)
	}
}

// TestJSONBench checks JSONBench's page rules where they differ from
// ClickBench's, worked out by hand: a 3600 s penalty floor, any load time
// and size above 0 ranked, and the combined score divided by the share of
// the rows loaded.
func TestJSONBench(t *testing.T) {
	s := func(v float64) *float64 { return &v }
	result := func(load float64, bytes, rows int64, qs ...QueryResult) *Result {
		return &Result{Status: StatusOK, Scale: Scale{Key: "1m", Rows: 1_000_000},
			Load: &Load{Seconds: &load, Rows: &rows}, Storage: &Storage{Bytes: &bytes}, Queries: qs}
	}
	// a loaded 80% of the rows into 0.1 GB in 2 s; b missed q2.
	a := result(2, 1e8, 800_000,
		QueryResult{Key: "q1", Cold: []*float64{s(2)}, Hot: []*float64{s(1), s(1)}},
		QueryResult{Key: "q2", Cold: []*float64{s(4)}, Hot: []*float64{s(3), s(3)}})
	b := result(4, 2e8, 1_000_000,
		QueryResult{Key: "q1", Cold: []*float64{s(1)}, Hot: []*float64{s(0.5), s(0.5)}})
	scored, _ := Compare([]*Result{a, b}, nil, []string{"q1", "q2"}, ScoringJSONBench)
	sa, sb := scored[0], scored[1]
	near := func(x *float64, want float64) bool { return x != nil && math.Abs(*x-want) < 1e-12 }

	if c := sb.Hot[1]; c == nil || !c.Penalty || c.Value != 7200 {
		t.Errorf("b's missing hot q2: %+v, want a penalty of 2 × 3600 s", c)
	}
	if !near(sa.Scores.Load, 1) || !near(sa.Scores.Storage, 1) || !near(sb.Scores.Storage, 2) {
		t.Errorf("load %v and sizes %v, %v: want a's 2 s and 0.1 GB ranked", sa.Scores.Load, sa.Scores.Storage, sb.Scores.Storage)
	}
	hotA := math.Sqrt(TimeRatio(1, 0.5) * TimeRatio(3, 3))
	coldA := math.Sqrt(TimeRatio(2, 1) * TimeRatio(4, 4))
	if want := math.Pow(hotA, 0.6) * math.Pow(coldA, 0.2) / 0.8; !near(sa.Scores.Combined, want) {
		t.Errorf("a's combined: %v, want %v", *sa.Scores.Combined, want)
	}
	hotB := math.Sqrt(TimeRatio(0.5, 0.5) * TimeRatio(7200, 3))
	coldB := math.Sqrt(TimeRatio(1, 1) * TimeRatio(7200, 4))
	if want := math.Pow(hotB, 0.6) * math.Pow(coldB, 0.2) * math.Pow(2, 0.1) * math.Pow(2, 0.1); !near(sb.Scores.Combined, want) {
		t.Errorf("b's combined: %v, want %v", *sb.Scores.Combined, want)
	}
}
