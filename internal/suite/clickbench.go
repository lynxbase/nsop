package suite

import (
	"math"
	"slices"
)

// pageRules are the rules of a benchmark's page that nsop reproduces: how
// ClickBench's index.html, and JSONBench's json/index.html, which shares
// its code, compute the summary. Each metric ranks only some results
// (metricExcludes), and the combined score is a weighted geometric mean.
type pageRules struct {
	scoring Scoring
	// penaltyFloor is the least time in seconds a missing time counts as,
	// before it is doubled.
	penaltyFloor float64
	// loadRanked and storageRanked say whether a load time in seconds or a
	// storage size in bytes is ranked.
	loadRanked, storageRanked func(float64) bool
	// quality divides the combined score by the share of the rows loaded.
	quality bool
}

// The shares of the combined score, the same on both pages.
const (
	pageLoadShare    = 0.1
	pageStorageShare = 0.1
	pageColdShare    = 0.2
	pageHotShare     = 0.6
)

var (
	// clickBenchRules: a load under 5 s is no real load step, a size
	// under 1e9 bytes is not reported.
	clickBenchRules = &pageRules{
		scoring:       ScoringClickBench,
		penaltyFloor:  300,
		loadRanked:    func(s float64) bool { return s >= 5 },
		storageRanked: func(b float64) bool { return b >= 1e9 },
	}
	// jsonBenchRules: some systems take hours for a query at the largest
	// scale, hence the larger floor; any known load time and size ranks.
	jsonBenchRules = &pageRules{
		scoring:       ScoringJSONBench,
		penaltyFloor:  3600,
		loadRanked:    func(s float64) bool { return s > 0 },
		storageRanked: func(b float64) bool { return b > 0 },
		quality:       true,
	}
)

// pageRulesOf returns the page rules of scoring; nil for nsop's own and
// SearchBench's.
func pageRulesOf(scoring Scoring) *pageRules {
	switch scoring {
	case ScoringClickBench:
		return clickBenchRules
	case ScoringJSONBench:
		return jsonBenchRules
	}
	return nil
}

type pageMetric int

const (
	pageCold pageMetric = iota
	pageHot
	pageLoad
	pageStorage
	pageCombined
)

// ranks reports whether the page ranks r by metric m: an in-memory system
// has no cold run, no load and no combined score, a lukewarm one (no-cold)
// no cold run, a stateless one no load.
func (p *pageRules) ranks(r *Result, m pageMetric) bool {
	inMemory := slices.Contains(r.System.Tags, "in-memory")
	switch m {
	case pageCold:
		return !inMemory && !slices.Contains(r.System.Tags, "no-cold")
	case pageLoad:
		v, ok := loadSeconds(r)
		return ok && p.loadRanked(v) && !inMemory && !slices.Contains(r.System.Tags, "stateless")
	case pageStorage:
		b, ok := storageBytes(r)
		return ok && p.storageRanked(b)
	case pageCombined:
		return !inMemory
	}
	return true
}

// pageBaseline holds the best values of one set of results: the best time of
// each query of each kind, infinite where no result has one, and the
// smallest load time and storage size.
type pageBaseline struct {
	cold, hot     []float64
	load, storage float64
}

// pageBaselineOf takes the best values over the results of all whose index
// in passes: a cold time of a result eligible for cold runs, any successful
// hot attempt, a load or a size of a result eligible for it.
func (p *pageRules) baselineOf(all []*Result, cold, hot []times, n int, in func(int) bool) pageBaseline {
	b := pageBaseline{cold: make([]float64, n), hot: make([]float64, n), load: math.Inf(1), storage: math.Inf(1)}
	for q := range n {
		b.cold[q], b.hot[q] = math.Inf(1), math.Inf(1)
	}
	for i, r := range all {
		if !in(i) {
			continue
		}
		for q := range n {
			if p.ranks(r, pageCold) && !cold[i].penalty[q] {
				b.cold[q] = min(b.cold[q], cold[i].value[q])
			}
			for _, a := range hot[i].attempts[q] {
				b.hot[q] = min(b.hot[q], a)
			}
		}
		if v, ok := loadSeconds(r); ok && p.ranks(r, pageLoad) {
			b.load = min(b.load, v)
		}
		if v, ok := storageBytes(r); ok && p.ranks(r, pageStorage) {
			b.storage = min(b.storage, v)
		}
	}
	return b
}

// pageScore is the geometric mean of the time ratios of t to best over the
// queries with a best value; nil when none has one.
func pageScore(t times, best []float64) *float64 {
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

// pageCells ratios t to best. A missing time is a penalty cell where it is a
// term of the score and has no cell elsewhere; a time of a result not
// eligible, or of a row without a best value, has no ratio.
func pageCells(t times, best []float64, eligible bool) []*Cell {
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

// pageValueCell is a load time or storage size cell: value over the smallest
// of the eligible results, without the 10 ms of a time ratio.
func pageValueCell(v, best float64, eligible bool) *Cell {
	if !eligible || math.IsInf(best, 1) {
		return &Cell{Value: v, Unranked: true}
	}
	return &Cell{Value: v, Ratio: v / best, Best: v == best}
}

func (p *pageRules) compare(compared, extra []*Result, cold, hot []times, n int) (scored, extraScored []Scored) {
	all := append(append([]*Result{}, compared...), extra...)
	isCompared := func(i int) bool { return i < len(compared) }
	// The matrix and the cold, hot, load and storage scores take their
	// best values over every compared result; the combined score over
	// those it ranks, as the page filters by the metric shown.
	general := p.baselineOf(all, cold, hot, n, isCompared)
	combinedSet := p.baselineOf(all, cold, hot, n, func(i int) bool { return isCompared(i) && p.ranks(all[i], pageCombined) })

	out := make([]Scored, len(all))
	for i, r := range all {
		s := &out[i]
		s.scoring = p.scoring
		s.Completed = Completed{Cold: completed(cold[i]), Hot: completed(hot[i]), Of: n}
		coldEligible := p.ranks(r, pageCold)
		s.Cold = pageCells(cold[i], general.cold, coldEligible)
		s.Hot = pageCells(hot[i], general.hot, true)
		if coldEligible {
			s.Scores.Cold = pageScore(cold[i], general.cold)
		}
		s.Scores.Hot = pageScore(hot[i], general.hot)
		if v, ok := loadSeconds(r); ok {
			s.Load = pageValueCell(v, general.load, p.ranks(r, pageLoad))
			if !s.Load.Unranked {
				s.Scores.Load = &s.Load.Ratio
			}
		}
		if v, ok := storageBytes(r); ok {
			s.Storage = pageValueCell(v, general.storage, p.ranks(r, pageStorage))
			if !s.Storage.Unranked {
				s.Scores.Storage = &s.Storage.Ratio
			}
		}
		if p.ranks(r, pageCombined) {
			s.Scores.Combined = p.combinedScore(r, cold[i], hot[i], combinedSet)
		}
	}
	return out[:len(compared)], out[len(compared):]
}

// combinedScore is the page's combined score of r against the best values
// b of the results it ranks: the weighted geometric mean of the hot and
// cold scores, the load ratio and the storage ratio. Without a cold run
// its share goes to hot; without a load or a size that term is left out
// and the rest is divided by the shares that remain. With quality, it is
// then divided by the share of the scale's rows loaded, when that is known
// and below 1. It is nil when r has no hot score, or no cold score where
// it has a cold run.
func (p *pageRules) combinedScore(r *Result, cold, hot times, b pageBaseline) *float64 {
	hotScore := pageScore(hot, b.hot)
	if hotScore == nil {
		return nil
	}
	hotShare := pageHotShare
	coldScore := (*float64)(nil)
	if p.ranks(r, pageCold) {
		if coldScore = pageScore(cold, b.cold); coldScore == nil {
			return nil
		}
	} else {
		hotShare += pageColdShare
	}
	sum := hotShare * math.Log(*hotScore)
	if coldScore != nil {
		sum += pageColdShare * math.Log(*coldScore)
	}
	dropped := 0.0
	if v, ok := loadSeconds(r); ok && p.ranks(r, pageLoad) && !math.IsInf(b.load, 1) {
		sum += pageLoadShare * math.Log(v/b.load)
	} else {
		dropped += pageLoadShare
	}
	if v, ok := storageBytes(r); ok && p.ranks(r, pageStorage) && !math.IsInf(b.storage, 1) {
		sum += pageStorageShare * math.Log(v/b.storage)
	} else {
		dropped += pageStorageShare
	}
	score := math.Exp(sum / (1 - dropped))
	if share, ok := loadedShare(r); p.quality && ok && share > 0 && share < 1 {
		score /= share
	}
	return ptr(score)
}

// loadedShare is the share of the scale's rows the result loaded; false
// when the result does not say how many.
func loadedShare(r *Result) (float64, bool) {
	if r.Load == nil || r.Load.Rows == nil || r.Scale.Rows <= 0 {
		return 0, false
	}
	return float64(*r.Load.Rows) / float64(r.Scale.Rows), true
}
