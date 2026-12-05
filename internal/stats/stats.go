// Package stats computes the statistics of the site the way benchstat does
// (golang.org/x/perf/benchmath): the center of a sample is its median with a
// 95% confidence interval, two samples differ when the Mann-Whitney U test
// gives p < Alpha, and a summary over benchmarks is a geometric mean.
//
// No value this package returns for JSON is NaN or infinite: where benchstat
// prints "∞", "?" or nothing, the field is a nil pointer or a nil result.
package stats

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"golang.org/x/perf/benchmath"

	"github.com/lynxbase/nsop/internal/model"
)

const (
	// Alpha is the significance level of comparisons.
	Alpha = 0.05
	// Confidence is the level of the interval around a median.
	Confidence = 0.95
)

var thresholds = benchmath.Thresholds{CompareAlpha: Alpha}

// Key names a benchmark across runs.
type Key struct {
	Package string // "pkg/colstore/tokenfilter"
	Name    string // "BenchmarkPhrase/phrase", no -procs suffix
}

// Summary is the center of one sample.
type Summary struct {
	Median float64
	// Lo and Hi bound the confidence interval of the median. When the
	// sample is too small for an interval at Confidence (fewer than 6
	// values), both equal Median and CIPct is nil.
	Lo, Hi float64
	N      int
	// CIPct is what benchstat prints after "±": the larger distance from
	// Median to a bound, in percent of Median. It is nil without an
	// interval and when a bound has another sign than Median (benchstat
	// prints "∞" and "?"). A zero Median with zero bounds gives 0.
	CIPct *float64
}

// Summarize returns the median of values and its confidence interval.
// values must not be empty; it is not modified.
func Summarize(values []float64) Summary {
	return summarize(newSample(values))
}

func newSample(values []float64) *benchmath.Sample {
	// NewSample sorts in place; the caller's values keep sample order.
	return benchmath.NewSample(slices.Clone(values), &thresholds)
}

func summarize(s *benchmath.Sample) Summary {
	bs := benchmath.AssumeNothing.Summary(s, Confidence)
	sum := Summary{Median: bs.Center, Lo: bs.Lo, Hi: bs.Hi, N: len(s.Values)}
	if math.IsInf(bs.Lo, 0) || math.IsInf(bs.Hi, 0) {
		sum.Lo, sum.Hi = bs.Center, bs.Center
		return sum
	}
	sum.CIPct = ciPct(bs.Center, bs.Lo, bs.Hi)
	return sum
}

// ciPct follows benchmath.Summary.PctRangeString.
func ciPct(center, lo, hi float64) *float64 {
	sign := func(x float64) int { return cmp.Compare(x, 0) }
	if sign(center) != sign(lo) || sign(center) != sign(hi) {
		return nil
	}
	if center == 0 {
		return new(0.0)
	}
	return new(100 * math.Max(hi/center-1, 1-lo/center))
}

// Delta is the change from a base sample to a head sample.
type Delta struct {
	// Pct is (head/base - 1) * 100 of the medians. It is 0 when the
	// medians are equal, zeros included, and nil when only the base
	// median is zero (benchstat prints "?").
	Pct *float64
	// P is the p-value of the Mann-Whitney U test. It is 1 when the test
	// cannot run: when all values of both samples are equal.
	P            float64
	NBase, NHead int
	// Significant is P < Alpha. benchstat prints "~" when it is false.
	Significant bool
}

// CompareSamples compares head with base. Neither may be empty.
func CompareSamples(base, head []float64) Delta {
	bs, hs := newSample(base), newSample(head)
	return compare(bs, hs, summarize(bs).Median, summarize(hs).Median)
}

func compare(base, head *benchmath.Sample, baseMedian, headMedian float64) Delta {
	c := benchmath.AssumeNothing.Compare(base, head)
	d := Delta{P: c.P, NBase: c.N1, NHead: c.N2, Significant: c.P < Alpha}
	switch {
	case baseMedian == headMedian:
		d.Pct = new(0.0)
	case baseMedian != 0:
		d.Pct = new((headMedian/baseMedian - 1) * 100)
	}
	return d
}

// HigherIsBetter reports whether a larger value of unit is the better one.
// It is true for rates, units whose denominator (the part after the last
// "/") is a unit of time, alone or after a hyphenated qualifier: "B/s",
// "rows/ms", "Mrows/cpu-s", "ops/wall-min". Every other unit, such as
// "sec/op", "B/op", "allocs/op" or one without a "/", is a cost.
func HigherIsBetter(unit string) bool {
	i := strings.LastIndexByte(unit, '/')
	if i < 0 {
		return false
	}
	denom := unit[i+1:]
	if j := strings.LastIndexByte(denom, '-'); j >= 0 {
		denom = denom[j+1:]
	}
	return timeUnits[denom]
}

// timeUnits are the units of time a rate may be per. Both the micro sign
// and the Greek mu spell microseconds.
var timeUnits = map[string]bool{
	"s": true, "sec": true, "ms": true, "us": true, "\u00b5s": true, "\u03bcs": true,
	"ns": true, "min": true, "h": true,
}

// standardUnits come first in tab order, before custom units.
var standardUnits = []string{"sec/op", "B/op", "allocs/op", "B/s"}

// Units returns the units present in any of runs in tab order: sec/op, B/op,
// allocs/op, B/s, then custom units sorted by name.
func Units(runs ...*model.Results) []string {
	seen := make(map[string]bool)
	for _, r := range runs {
		for _, b := range r.Benchmarks {
			for _, m := range b.Metrics {
				seen[m.Unit] = true
			}
		}
	}
	var units, custom []string
	for _, u := range standardUnits {
		if seen[u] {
			units = append(units, u)
			delete(seen, u)
		}
	}
	for u := range seen {
		custom = append(custom, u)
	}
	slices.Sort(custom)
	return append(units, custom...)
}

// values returns the samples of unit in b, or nil when b lacks the unit.
func values(b *model.Benchmark, unit string) []float64 {
	for _, m := range b.Metrics {
		if m.Unit == unit && len(m.Values) > 0 {
			return m.Values
		}
	}
	return nil
}

func find(r *model.Results, k Key) *model.Benchmark {
	for i := range r.Benchmarks {
		b := &r.Benchmarks[i]
		if b.Package == k.Package && b.Name == k.Name {
			return b
		}
	}
	return nil
}
