package suite

import (
	"cmp"
	"math"
	"strings"
)

// timeFloor is added to both times of a time ratio, so that a few
// milliseconds do not make a large ratio.
const timeFloor = 0.01

// minPenalty is the least time in seconds a missing time counts as, before
// it is doubled.
const minPenalty = 300

// TimeRatio is how many times slower t is than best, in seconds.
func TimeRatio(t, best float64) float64 { return (t + timeFloor) / (best + timeFloor) }

// Cell is a value of a result and its ratio to the best value of its row.
type Cell struct {
	Value float64
	Ratio float64
	// Best is set for the best value of the row.
	Best bool
	// Penalty is set when Value is the penalty of a missing time.
	Penalty bool
}

// Scores are the geometric means of a result's ratios. Load and Storage are
// nil when the result does not have the value.
type Scores struct {
	Combined, Cold, Hot float64
	Load, Storage       *float64
}

// Scored is a result's cells and scores in one comparison. Cold and Hot are
// in the order of the queries compared.
type Scored struct {
	Load, Storage *Cell
	Cold, Hot     []Cell
	Scores        Scores
}

// times holds a result's time of each query of one kind, the smallest
// successful attempt, with the penalty for a query that has none.
type times struct {
	value   []float64
	penalty []bool
}

// timesOf returns the times of a result whose query of each key of the
// compared queries is at the same position of qs, nil when absent.
func timesOf(qs []*QueryResult, hot bool) times {
	t := times{value: make([]float64, len(qs)), penalty: make([]bool, len(qs))}
	largest := 0.0
	for i, q := range qs {
		v, ok := 0.0, false
		if q != nil {
			v, ok = BestTime(q, hot)
		}
		if !ok {
			t.penalty[i] = true
			continue
		}
		t.value[i] = v
		largest = max(largest, v)
	}
	for i := range qs {
		if t.penalty[i] {
			t.value[i] = 2 * max(minPenalty, largest)
		}
	}
	return t
}

// BestTime returns the smallest successful attempt of q of one kind, and
// false when none succeeded.
func BestTime(q *QueryResult, hot bool) (float64, bool) {
	attempts := q.Cold
	if hot {
		attempts = q.Hot
	}
	best, ok := 0.0, false
	for _, a := range attempts {
		if a != nil && (!ok || *a < best) {
			best, ok = *a, true
		}
	}
	return best, ok
}

// Compare computes the figures of docs/suites.md, "Derived figures", for
// results compared with each other over queries: the best value of each row
// is the smallest among compared. The results of extra, such as a second
// row of the own system, are ratioed against the same best values and set
// none. Both are scored in their order.
func Compare(compared, extra []*Result, queries []string) (scored, extraScored []Scored) {
	all := append(append([]*Result{}, compared...), extra...)
	cold := make([]times, len(all))
	hot := make([]times, len(all))
	position := make(map[string]int, len(queries))
	for i, k := range queries {
		position[k] = i
	}
	for i, r := range all {
		qs := make([]*QueryResult, len(queries))
		for j := range r.Queries {
			if p, ok := position[r.Queries[j].Key]; ok {
				qs[p] = &r.Queries[j]
			}
		}
		cold[i], hot[i] = timesOf(qs, false), timesOf(qs, true)
	}

	bestCold, bestHot := bestTimes(cold[:len(compared)], len(queries)), bestTimes(hot[:len(compared)], len(queries))
	bestLoad, bestStorage := math.Inf(1), math.Inf(1)
	for _, r := range compared {
		if s, ok := loadSeconds(r); ok {
			bestLoad = min(bestLoad, s)
		}
		if b, ok := storageBytes(r); ok {
			bestStorage = min(bestStorage, b)
		}
	}

	out := make([]Scored, len(all))
	for i, r := range all {
		s := &out[i]
		s.Cold = cells(cold[i], bestCold)
		s.Hot = cells(hot[i], bestHot)
		var combined []float64
		// A best value is infinite when no compared result has one, which
		// leaves an extra result's value without a ratio.
		if v, ok := loadSeconds(r); ok && !math.IsInf(bestLoad, 1) {
			s.Load = &Cell{Value: v, Ratio: TimeRatio(v, bestLoad), Best: v == bestLoad}
			s.Scores.Load = &s.Load.Ratio
			combined = append(combined, s.Load.Ratio)
		}
		if v, ok := storageBytes(r); ok && !math.IsInf(bestStorage, 1) {
			s.Storage = &Cell{Value: v, Ratio: v / bestStorage, Best: v == bestStorage}
			s.Scores.Storage = &s.Storage.Ratio
			combined = append(combined, s.Storage.Ratio)
		}
		s.Scores.Cold = geomean(ratios(s.Cold, nil))
		hotRatios := ratios(s.Hot, nil)
		s.Scores.Hot = geomean(hotRatios)
		s.Scores.Combined = geomean(append(combined, hotRatios...))
	}
	return out[:len(compared)], out[len(compared):]
}

// bestTimes returns the smallest time of each query over ts, leaving out
// penalties unless every result has one.
func bestTimes(ts []times, n int) []float64 {
	best := make([]float64, n)
	for q := range n {
		measured, any := math.Inf(1), math.Inf(1)
		for _, t := range ts {
			any = min(any, t.value[q])
			if !t.penalty[q] {
				measured = min(measured, t.value[q])
			}
		}
		best[q] = measured
		if math.IsInf(measured, 1) {
			best[q] = any
		}
	}
	return best
}

func cells(t times, best []float64) []Cell {
	c := make([]Cell, len(t.value))
	for i, v := range t.value {
		c[i] = Cell{Value: v, Ratio: TimeRatio(v, best[i]), Best: !t.penalty[i] && v == best[i], Penalty: t.penalty[i]}
	}
	return c
}

func ratios(cs []Cell, dst []float64) []float64 {
	for _, c := range cs {
		dst = append(dst, c.Ratio)
	}
	return dst
}

// geomean is the geometric mean of xs, 1 for none.
func geomean(xs []float64) float64 {
	if len(xs) == 0 {
		return 1
	}
	sum := 0.0
	for _, x := range xs {
		sum += math.Log(x)
	}
	return math.Exp(sum / float64(len(xs)))
}

func loadSeconds(r *Result) (float64, bool) {
	if r.Load == nil || r.Load.Seconds == nil {
		return 0, false
	}
	return *r.Load.Seconds, true
}

// storageBytes returns the result's storage size; a size of 0 counts as
// absent, since no ratio can be taken to it.
func storageBytes(r *Result) (float64, bool) {
	if r.Storage == nil || r.Storage.Bytes == nil || *r.Storage.Bytes <= 0 {
		return 0, false
	}
	return float64(*r.Storage.Bytes), true
}

// Place returns the place of score among scores: 1 plus the number of
// smaller scores.
func Place(score float64, scores []float64) int {
	n := 1
	for _, s := range scores {
		if s < score {
			n++
		}
	}
	return n
}

// Usable reports whether a result is compared: it is ok or partial.
func Usable(r *Result) bool { return r.Status == StatusOK || r.Status == StatusPartial }

// Newer orders results newest first: by date, then by finishedAt (an
// absent one is oldest), then by ID.
func Newer(a, b Stored) int {
	return cmp.Or(
		-strings.Compare(a.Result.Date, b.Result.Date),
		-strings.Compare(timeText(a.Result.FinishedAt), timeText(b.Result.FinishedAt)),
		-strings.Compare(a.ID, b.ID),
	)
}

// Pick returns the result that counts among results of one slot, or of one
// system on one machine: the newest ok or partial result, else the newest
// failed one (docs/suites.md, "Which result counts"). It returns false for
// none.
func Pick(results []Stored) (Stored, bool) {
	if len(results) == 0 {
		return Stored{}, false
	}
	best := results[0]
	for _, s := range results[1:] {
		su, bu := Usable(s.Result), Usable(best.Result)
		if su && !bu || su == bu && Newer(s, best) < 0 {
			best = s
		}
	}
	return best, true
}
