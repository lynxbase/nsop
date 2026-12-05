package stats

import "github.com/lynxbase/nsop/internal/model"

// History returns the summary of unit for k in each of runs, in the order
// given; the entry is nil where the run lacks the benchmark or the unit.
func History(runs []*model.Results, k Key, unit string) []*Summary {
	out := make([]*Summary, len(runs))
	for i, r := range runs {
		if b := find(r, k); b != nil {
			if v := values(b, unit); v != nil {
				s := Summarize(v)
				out[i] = &s
			}
		}
	}
	return out
}

// Step is a significant change in a history.
type Step struct {
	// Index is the run where the new level starts.
	Index int
	// Pct is the change of the median from the previous run that has the
	// benchmark, in percent.
	Pct float64
}

// Steps returns the significant changes of unit for k between neighbouring
// runs that have it, runs oldest first. Runs without the benchmark are
// skipped, so a step can span them. A significant change with equal medians,
// or from a zero median, has no percentage to show and is left out.
func Steps(runs []*model.Results, k Key, unit string) []Step {
	var steps []Step
	var prev []float64
	for i, r := range runs {
		b := find(r, k)
		if b == nil {
			continue
		}
		cur := values(b, unit)
		if cur == nil {
			continue
		}
		if prev != nil {
			if d := CompareSamples(prev, cur); d.Significant && d.Pct != nil && *d.Pct != 0 {
				steps = append(steps, Step{Index: i, Pct: *d.Pct})
			}
		}
		prev = cur
	}
	return steps
}
