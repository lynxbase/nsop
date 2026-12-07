package suite

import (
	"math"
	"slices"
)

// ClickBench's scoring, as its index.html computes the summary: which
// results each metric ranks (metricExcludes) and the weights of the
// combined score.
const (
	cbMinLoad    = 5   // seconds; a faster load is no real load step
	cbMinStorage = 1e9 // bytes; a smaller size is not reported

	cbLoadShare    = 0.1
	cbStorageShare = 0.1
	cbColdShare    = 0.2
	cbHotShare     = 0.6
)

type cbMetric int

const (
	cbCold cbMetric = iota
	cbHot
	cbLoad
	cbStorage
	cbCombined
)

// cbEligible reports whether ClickBench ranks r by metric m: an in-memory
// system has no cold run, no load and no combined score, a lukewarm one
// (no-cold) no cold run, a stateless one no load.
func cbEligible(r *Result, m cbMetric) bool {
	inMemory := slices.Contains(r.System.Tags, "in-memory")
	switch m {
	case cbCold:
		return !inMemory && !slices.Contains(r.System.Tags, "no-cold")
	case cbLoad:
		v, ok := loadSeconds(r)
		return ok && v >= cbMinLoad && !inMemory && !slices.Contains(r.System.Tags, "stateless")
	case cbStorage:
		b, ok := storageBytes(r)
		return ok && b >= cbMinStorage
	case cbCombined:
		return !inMemory
	}
	return true
}

// cbBaseline holds the best values of one set of results: the best time of
// each query of each kind, infinite where no result has one, and the
// smallest load time and storage size.
type cbBaseline struct {
	cold, hot     []float64
	load, storage float64
}

// cbBaselineOf takes the best values over the results of all whose index
// in passes: a cold time of a result eligible for cold runs, any successful
// hot attempt, a load or a size of a result eligible for it.
func cbBaselineOf(all []*Result, cold, hot []times, n int, in func(int) bool) cbBaseline {
	b := cbBaseline{cold: make([]float64, n), hot: make([]float64, n), load: math.Inf(1), storage: math.Inf(1)}
	for q := range n {
		b.cold[q], b.hot[q] = math.Inf(1), math.Inf(1)
	}
	for i, r := range all {
		if !in(i) {
			continue
		}
		for q := range n {
			if cbEligible(r, cbCold) && !cold[i].penalty[q] {
				b.cold[q] = min(b.cold[q], cold[i].value[q])
			}
			for _, a := range hot[i].attempts[q] {
				b.hot[q] = min(b.hot[q], a)
			}
		}
		if v, ok := loadSeconds(r); ok && cbEligible(r, cbLoad) {
			b.load = min(b.load, v)
		}
		if v, ok := storageBytes(r); ok && cbEligible(r, cbStorage) {
			b.storage = min(b.storage, v)
		}
	}
	return b
}

// cbScore is the geometric mean of the time ratios of t to best over the
// queries with a best value; nil when none has one.
func cbScore(t times, best []float64) *float64 {
	var rs []float64
	for q, b := range best {
		if !math.IsInf(b, 1) {
			rs = append(rs, TimeRatio(t.value[q], b))
		}
	}
	if len(rs) == 0 {
		return nil
	}
	return ptr(geomean(rs))
}

// cbCells ratios t to best. A missing time is a penalty cell where it is a
// term of the score and has no cell elsewhere; a time of a result not
// eligible, or of a row without a best value, has no ratio.
func cbCells(t times, best []float64, eligible bool) []*Cell {
	c := make([]*Cell, len(t.value))
	for q, v := range t.value {
		ranked := eligible && !math.IsInf(best[q], 1)
		switch {
		case !t.penalty[q] && ranked:
			c[q] = &Cell{Value: v, Ratio: TimeRatio(v, best[q]), Best: v == best[q]}
		case !t.penalty[q]:
			c[q] = &Cell{Value: v, Unranked: true}
		case ranked:
			c[q] = &Cell{Value: v, Ratio: TimeRatio(v, best[q]), Penalty: true, AttemptFailed: t.failed[q]}
		}
	}
	return c
}

// cbValueCell is a load time or storage size cell: value over the smallest
// of the eligible results, without the 10 ms of a time ratio.
func cbValueCell(v, best float64, eligible bool) *Cell {
	if !eligible || math.IsInf(best, 1) {
		return &Cell{Value: v, Unranked: true}
	}
	return &Cell{Value: v, Ratio: v / best, Best: v == best}
}

func compareClickBench(compared, extra []*Result, cold, hot []times, n int) (scored, extraScored []Scored) {
	all := append(append([]*Result{}, compared...), extra...)
	isCompared := func(i int) bool { return i < len(compared) }
	// The matrix and the cold, hot, load and storage scores take their
	// best values over every compared result; the combined score over
	// those it ranks, as ClickBench's page filters by the metric shown.
	general := cbBaselineOf(all, cold, hot, n, isCompared)
	combinedSet := cbBaselineOf(all, cold, hot, n, func(i int) bool { return isCompared(i) && cbEligible(all[i], cbCombined) })

	out := make([]Scored, len(all))
	for i, r := range all {
		s := &out[i]
		s.scoring = ScoringClickBench
		s.Completed = Completed{Cold: completed(cold[i]), Hot: completed(hot[i]), Of: n}
		coldEligible := cbEligible(r, cbCold)
		s.Cold = cbCells(cold[i], general.cold, coldEligible)
		s.Hot = cbCells(hot[i], general.hot, true)
		if coldEligible {
			s.Scores.Cold = cbScore(cold[i], general.cold)
		}
		s.Scores.Hot = cbScore(hot[i], general.hot)
		if v, ok := loadSeconds(r); ok {
			s.Load = cbValueCell(v, general.load, cbEligible(r, cbLoad))
			if !s.Load.Unranked {
				s.Scores.Load = &s.Load.Ratio
			}
		}
		if v, ok := storageBytes(r); ok {
			s.Storage = cbValueCell(v, general.storage, cbEligible(r, cbStorage))
			if !s.Storage.Unranked {
				s.Scores.Storage = &s.Storage.Ratio
			}
		}
		if cbEligible(r, cbCombined) {
			s.Scores.Combined = cbCombinedScore(r, cold[i], hot[i], combinedSet)
		}
	}
	return out[:len(compared)], out[len(compared):]
}

// cbCombinedScore is ClickBench's combined score of r against the best
// values b of the results it ranks: the weighted geometric mean of the hot
// and cold scores, the load ratio and the storage ratio. Without a cold
// run its share goes to hot; without a load or a size that term is left
// out and the rest is divided by the shares that remain. It is nil when r
// has no hot score, or no cold score where it has a cold run.
func cbCombinedScore(r *Result, cold, hot times, b cbBaseline) *float64 {
	hotScore := cbScore(hot, b.hot)
	if hotScore == nil {
		return nil
	}
	share := cbHotShare
	coldScore := (*float64)(nil)
	if cbEligible(r, cbCold) {
		if coldScore = cbScore(cold, b.cold); coldScore == nil {
			return nil
		}
	} else {
		share += cbColdShare
	}
	sum := share * math.Log(*hotScore)
	if coldScore != nil {
		sum += cbColdShare * math.Log(*coldScore)
	}
	dropped := 0.0
	if v, ok := loadSeconds(r); ok && cbEligible(r, cbLoad) && !math.IsInf(b.load, 1) {
		sum += cbLoadShare * math.Log(v/b.load)
	} else {
		dropped += cbLoadShare
	}
	if v, ok := storageBytes(r); ok && cbEligible(r, cbStorage) && !math.IsInf(b.storage, 1) {
		sum += cbStorageShare * math.Log(v/b.storage)
	} else {
		dropped += cbStorageShare
	}
	return ptr(math.Exp(sum / (1 - dropped)))
}
