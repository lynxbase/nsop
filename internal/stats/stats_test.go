package stats

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"golang.org/x/perf/benchunit"

	"github.com/lynxbase/nsop/internal/model"
)

// Expected values below are copied from testdata/benchstat.txt and
// testdata/edge-benchstat.txt, the output of the benchstat command. Where
// benchstat prints "~", the percentage is checked only when the medians it
// prints give it exactly.

func pct(p *float64) string {
	if p == nil {
		return "nil"
	}
	return fmt.Sprintf("%+.2f%%", *p)
}

func TestSummarize(t *testing.T) {
	base, head := releases(t)
	for _, tc := range []struct {
		r          *model.Results
		pkg, name  string
		median, ci string
	}{
		{base, "pkg/colstore/tokenfilter", "BenchmarkPhrase/phrase", "268.5µ", "3%"},
		{head, "pkg/colstore/tokenfilter", "BenchmarkPhrase/short_words", "290.6µ", "26%"},
		{base, "pkg/query", "BenchmarkCompile/EvalSortHead", "44.62n", "15%"},
	} {
		s := Summarize(samples(t, tc.r, tc.pkg, tc.name, "sec/op"))
		if got := benchunit.Scale(s.Median, benchunit.Decimal); got != tc.median {
			t.Errorf("%s median = %s, want %s", tc.name, got, tc.median)
		}
		if s.CIPct == nil || fmt.Sprintf("%.0f%%", *s.CIPct) != tc.ci {
			t.Errorf("%s ± = %v, want %s", tc.name, s.CIPct, tc.ci)
		}
		if s.N != 10 || !(s.Lo <= s.Median && s.Median <= s.Hi) {
			t.Errorf("%s = %+v", tc.name, s)
		}
	}

	// Five samples are too few for a 95% interval: benchstat prints "± ∞".
	s := Summarize([]float64{1200e-9, 1210e-9, 1190e-9, 1205e-9, 1195e-9})
	if s.CIPct != nil || s.Lo != s.Median || s.Hi != s.Median || s.Median != 1200e-9 {
		t.Errorf("n=5: %+v, want no interval around 1.2µ", s)
	}

	// All zero: 0 ± 0%.
	if s := Summarize(make([]float64, 10)); s.CIPct == nil || *s.CIPct != 0 {
		t.Errorf("all zero: CIPct = %v, want 0", s.CIPct)
	}
}

func TestCompareSamples(t *testing.T) {
	base, head := releases(t)
	const tf = "pkg/colstore/tokenfilter"
	for _, tc := range []struct {
		name, unit  string
		pct, p      string
		significant bool
	}{
		{"BenchmarkPhrase/phrase", "sec/op", "+5.06%", "0.003", true},
		{"BenchmarkPhrase/short_words", "sec/op", "+8.52%", "0.000", true},
		{"BenchmarkPhrase/literal", "sec/op", "", "0.579", false},
		// Unchanged zeros: the U test cannot run, benchstat prints "~ (p=1.000 n=10)".
		{"BenchmarkPhrase/literal", "B/op", "+0.00%", "1.000", false},
		{"BenchmarkPhrase/regexp", "B/op", "-96.20%", "0.567", false},
	} {
		d := CompareSamples(samples(t, base, tf, tc.name, tc.unit), samples(t, head, tf, tc.name, tc.unit))
		if got := pct(d.Pct); tc.pct != "" && got != tc.pct {
			t.Errorf("%s %s pct = %s, want %s", tc.name, tc.unit, got, tc.pct)
		}
		if got := fmt.Sprintf("%.3f", d.P); got != tc.p || d.Significant != tc.significant || d.NBase != 10 || d.NHead != 10 {
			t.Errorf("%s %s = %+v, want p=%s significant=%v n=10", tc.name, tc.unit, d, tc.p, tc.significant)
		}
	}

	// From zero to 64 B/op: significant, no percentage ("? (p=0.008 n=5)").
	d := CompareSamples(make([]float64, 5), []float64{64, 64, 64, 64, 64})
	if d.Pct != nil || !d.Significant || fmt.Sprintf("%.3f", d.P) != "0.008" {
		t.Errorf("zero base: %+v, want nil pct, p=0.008, significant", d)
	}
}

func TestCompare(t *testing.T) {
	base, head := releases(t)
	c := Compare(base, head)

	if want := []string{"sec/op", "B/op", "allocs/op", "B/s", "values"}; !slices.Equal(c.Units, want) {
		t.Errorf("units = %v, want %v", c.Units, want)
	}

	sec := c.Unit("sec/op")
	var pkgs []string
	for _, p := range sec.Packages {
		pkgs = append(pkgs, fmt.Sprintf("%s %s %d/%d/%d", p.Package, pct(&p.Geomean.Pct), p.Faster, p.Slower, p.Unchanged))
	}
	want := []string{
		"pkg/colstore/tokenfilter +1.36% 0/3/11",
		"pkg/vec -0.18% 2/0/9",
		"pkg/query +2.16% 0/1/4",
	}
	if !slices.Equal(pkgs, want) {
		t.Errorf("packages = %q, want %q", pkgs, want)
	}
	if sec.Faster != 2 || sec.Slower != 4 || sec.Unchanged != 24 {
		t.Errorf("sec/op faster, slower, unchanged = %d, %d, %d", sec.Faster, sec.Slower, sec.Unchanged)
	}

	// B/s is better when higher: the slowdown of Phrase/phrase is a drop
	// in throughput, the speedup of Hash128 a rise.
	bps := c.Unit("B/s")
	for _, tc := range []struct {
		k    Key
		want Change
	}{
		{Key{"pkg/colstore/tokenfilter", "BenchmarkPhrase/phrase"}, Slower},
		{Key{"pkg/vec", "BenchmarkHash128"}, Faster},
	} {
		if got := bps.Row(tc.k).Change; got != tc.want {
			t.Errorf("B/s %s change = %v, want %v", tc.k.Name, got, tc.want)
		}
		if got := sec.Row(tc.k).Change; got != tc.want {
			t.Errorf("sec/op %s change = %v, want %v", tc.k.Name, got, tc.want)
		}
	}
}

func TestGeomeanWithZeros(t *testing.T) {
	base, head := releases(t)
	tf := Compare(base, head).Unit("B/op").Packages[0]
	g := tf.Geomean
	// benchstat: "geomean ² -20.88% ²", ratio 1 for the 12 rows with
	// 0 B/op on both sides, no geomean of the medians.
	if got := pct(&g.Pct); got != "-20.88%" {
		t.Errorf("pct = %s, want -20.88%%", got)
	}
	slop, regexp := tf.Rows[5], tf.Rows[6]
	wantBase := math.Sqrt(slop.Base.Median * regexp.Base.Median)
	wantHead := math.Sqrt(slop.Head.Median * regexp.Head.Median)
	if g.N != 2 || g.Skipped != 12 || math.Abs(g.Base/wantBase-1) > 1e-12 || math.Abs(g.Head/wantHead-1) > 1e-12 {
		t.Errorf("geomean = %+v, want base %g head %g over 2 rows, 12 skipped", g, wantBase, wantHead)
	}

	// A row from zero has no ratio and is left out of Pct.
	edge := Compare(readGoTest(t, "testdata/edge-base.txt", "example.com/m"), readGoTest(t, "testdata/edge-head.txt", "example.com/m"))
	if g := edge.Unit("B/op").Geomean; g != nil {
		t.Errorf("B/op from zero: geomean = %+v, want nil", g)
	}
	sec := edge.Unit("sec/op")
	if !slices.Equal(sec.OnlyBase, []Key{{"pkg/b", "BenchmarkGone"}}) || !slices.Equal(sec.OnlyHead, []Key{{"pkg/b", "BenchmarkNew"}}) {
		t.Errorf("only base %v, only head %v", sec.OnlyBase, sec.OnlyHead)
	}
	if o := edge.Overview(); o.BytesPerOp != nil || o.SecPerOp == nil || o.Faster != 1 {
		t.Errorf("overview = %+v", o)
	}
}

func TestSteps(t *testing.T) {
	run := func(v ...float64) *model.Results {
		return &model.Results{Benchmarks: []model.Benchmark{{
			Package: "pkg/a", Name: "BenchmarkX", Procs: 8,
			Metrics: []model.Metric{{Unit: "sec/op", Values: v}},
		}}}
	}
	same := []float64{10, 11, 9, 10, 10, 11, 9, 10}
	slower := []float64{20, 21, 19, 20, 20, 21, 19, 20}
	runs := []*model.Results{run(same...), run(same...), {}, run(slower...), run(slower...)}
	k := Key{"pkg/a", "BenchmarkX"}

	steps := Steps(runs, k, "sec/op")
	if len(steps) != 1 || steps[0].Index != 3 || steps[0].Pct != 100 {
		t.Errorf("steps = %+v, want one +100%% step at run 3", steps)
	}
	h := History(runs, k, "sec/op")
	if h[2] != nil || h[3] == nil || h[3].Median != 20 {
		t.Errorf("history = %v", h)
	}
}

func TestHigherIsBetter(t *testing.T) {
	for unit, want := range map[string]bool{
		"sec/op":      false,
		"B/op":        false,
		"allocs/op":   false,
		"ratio":       false,
		"ns/row":      false,
		"rows/cpu-op": false,
		"B/s":         true,
		"rows/sec":    true,
		"events/ms":   true,
		"ops/µs":      true,
		"Mrows/cpu-s": true,
		"B/wall-min":  true,
	} {
		if got := HigherIsBetter(unit); got != want {
			t.Errorf("HigherIsBetter(%q) = %v, want %v", unit, got, want)
		}
	}
}

func BenchmarkCompare(b *testing.B) {
	base, head := releases(b)
	// 150 benchmarks, as a LynxDB release has.
	grow := func(r *model.Results) *model.Results {
		out := new(model.Results)
		for i := 0; len(out.Benchmarks) < 150; i++ {
			bm := r.Benchmarks[i%len(r.Benchmarks)]
			bm.Package = fmt.Sprintf("%s/%d", bm.Package, i/len(r.Benchmarks))
			out.Benchmarks = append(out.Benchmarks, bm)
		}
		return out
	}
	base, head = grow(base), grow(head)
	for b.Loop() {
		Compare(base, head)
	}
}
