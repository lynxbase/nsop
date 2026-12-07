package suite

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// timeFloor is added to both times of a time ratio, so that a few
// milliseconds do not make a large ratio.
const timeFloor = 0.01

// minPenalty is the least time in seconds a missing time counts as, before
// it is doubled, unless a page's rules say otherwise.
const minPenalty = 300

// TimeRatio is how many times slower t is than best, in seconds.
func TimeRatio(t, best float64) float64 { return (t + timeFloor) / (best + timeFloor) }

// Cell is a value of a result and its ratio to the best value of its row.
type Cell struct {
	Value float64
	// Ratio is meaningless when Unranked is set.
	Ratio float64
	// Best is set for the best value of the row.
	Best bool
	// Penalty is set when Value is the penalty of a missing time.
	Penalty bool
	// Unranked is set when the value has no ratio: under a page's rules
	// the result is not eligible for the metric, or no eligible result has
	// a value in the row.
	Unranked bool
	// AttemptFailed is set, under a page's rules, on the penalty of a hot
	// time that is missing because one hot attempt failed while another
	// succeeded.
	AttemptFailed bool
}

// Scores are the geometric means of a result's ratios; nil where the
// result has none (docs/suites.md, "Derived figures").
type Scores struct {
	Combined, Cold, Hot *float64
	Load, Storage       *float64
}

// Completed counts the queries of a result with a time of each kind, of
// the queries compared.
type Completed struct {
	Cold, Hot, Of int
}

// Scored is a result's cells and scores in one comparison. Cold and Hot are
// in the order of the queries compared; a missing time that is no term of
// a score has a nil cell.
type Scored struct {
	Load, Storage *Cell
	Cold, Hot     []*Cell
	Scores        Scores
	Completed     Completed
	scoring       Scoring
}

// Score is the score that places the result: the hot score under
// ScoringSearchBench, which has no combined score, else the combined one.
func (s *Scored) Score() *float64 {
	if s.scoring == ScoringSearchBench {
		return s.Scores.Hot
	}
	return s.Scores.Combined
}

// times holds a result's time of each query of one kind, with the penalty
// for a query that has none.
type times struct {
	value   []float64
	penalty []bool
	// failed is set on a missing ClickBench hot time of a query with a
	// successful hot attempt.
	failed []bool
	// attempts are the successful attempts of each query, for the best
	// value of a ClickBench hot row.
	attempts [][]float64
}

// timesOf returns the times of a result whose query of each key of the
// compared queries is at the same position of qs, nil when absent.
func timesOf(qs []*QueryResult, hot bool, scoring Scoring) times {
	n := len(qs)
	t := times{value: make([]float64, n), penalty: make([]bool, n), failed: make([]bool, n), attempts: make([][]float64, n)}
	largest, floor := 0.0, float64(minPenalty)
	if p := pageRulesOf(scoring); p != nil {
		floor = p.penaltyFloor
	}
	for i, q := range qs {
		v, ok := 0.0, false
		if q != nil {
			attempts := q.Cold
			if hot {
				attempts = q.Hot
			}
			for _, a := range attempts {
				if a != nil {
					t.attempts[i] = append(t.attempts[i], *a)
				}
			}
			v, ok = timeOf(attempts, hot, scoring)
			t.failed[i] = !ok && hot && len(t.attempts[i]) > 0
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
			t.value[i] = 2 * max(floor, largest)
		}
	}
	return t
}

// timeOf is the time of a query from its attempts of one kind: the
// smallest successful one, or under a page's rules the first cold
// attempt and the smallest hot one when every hot attempt succeeded.
func timeOf(attempts []*float64, hot bool, scoring Scoring) (float64, bool) {
	if pageRulesOf(scoring) == nil {
		return bestAttempt(attempts)
	}
	if !hot {
		if len(attempts) == 0 || attempts[0] == nil {
			return 0, false
		}
		return *attempts[0], true
	}
	if slices.Contains(attempts, nil) {
		return 0, false
	}
	return bestAttempt(attempts)
}

// BestTime returns the smallest successful attempt of q of one kind, and
// false when none succeeded.
func BestTime(q *QueryResult, hot bool) (float64, bool) {
	if hot {
		return bestAttempt(q.Hot)
	}
	return bestAttempt(q.Cold)
}

func bestAttempt(attempts []*float64) (float64, bool) {
	best, ok := 0.0, false
	for _, a := range attempts {
		if a != nil && (!ok || *a < best) {
			best, ok = *a, true
		}
	}
	return best, ok
}

// Compare computes the figures of docs/suites.md, "Derived figures", for
// results compared with each other over queries, by the rules of scoring:
// the best value of each row is the smallest among compared. The results of
// extra, such as a second row of the own system, are ratioed against the
// same best values and set none. Both are scored in their order.
func Compare(compared, extra []*Result, queries []string, scoring Scoring) (scored, extraScored []Scored) {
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
		cold[i], hot[i] = timesOf(qs, false, scoring), timesOf(qs, true, scoring)
	}
	if p := pageRulesOf(scoring); p != nil {
		return p.compare(compared, extra, cold, hot, len(queries))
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

	coverage := scoring == ScoringSearchBench
	out := make([]Scored, len(all))
	for i, r := range all {
		s := &out[i]
		s.scoring = scoring
		s.Cold = cells(cold[i], bestCold, coverage)
		s.Hot = cells(hot[i], bestHot, coverage)
		s.Completed = Completed{Cold: completed(cold[i]), Hot: completed(hot[i]), Of: len(queries)}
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
		coldRatios, hotRatios := ratios(s.Cold, nil), ratios(s.Hot, nil)
		if !coverage || len(coldRatios) > 0 {
			s.Scores.Cold = ptr(geomean(coldRatios))
		}
		if !coverage || len(hotRatios) > 0 {
			s.Scores.Hot = ptr(geomean(hotRatios))
		}
		if !coverage {
			s.Scores.Combined = ptr(geomean(append(combined, hotRatios...)))
		}
	}
	return out[:len(compared)], out[len(compared):]
}

func ptr[T any](v T) *T { return &v }

func completed(t times) int {
	n := 0
	for _, p := range t.penalty {
		if !p {
			n++
		}
	}
	return n
}

// Order compares two results of one comparison by the score that places
// them (Scored.Score): negative when a ranks before b. Under
// ScoringSearchBench more completed hot queries rank first; then the
// smaller score, and a result without a score last.
func Order(a, b *Scored) int {
	if a.scoring == ScoringSearchBench {
		if c := cmp.Compare(b.Completed.Hot, a.Completed.Hot); c != 0 {
			return c
		}
	}
	switch x, y := a.Score(), b.Score(); {
	case x == nil || y == nil:
		return cmp.Compare(boolInt(x == nil), boolInt(y == nil))
	default:
		return cmp.Compare(*x, *y)
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Places returns the place of each result of a comparison: 1 plus the
// number of results that rank strictly before it (Order).
func Places(scored []Scored) []int {
	places := make([]int, len(scored))
	for i := range scored {
		places[i] = 1
		for j := range scored {
			if Order(&scored[j], &scored[i]) < 0 {
				places[i]++
			}
		}
	}
	return places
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

// cells ratios t to best; under coverage a missing time has no cell.
func cells(t times, best []float64, coverage bool) []*Cell {
	c := make([]*Cell, len(t.value))
	for i, v := range t.value {
		if t.penalty[i] && coverage {
			continue
		}
		c[i] = &Cell{Value: v, Ratio: TimeRatio(v, best[i]), Best: !t.penalty[i] && v == best[i], Penalty: t.penalty[i]}
	}
	return c
}

func ratios(cs []*Cell, dst []float64) []float64 {
	for _, c := range cs {
		if c != nil && !c.Unranked {
			dst = append(dst, c.Ratio)
		}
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
