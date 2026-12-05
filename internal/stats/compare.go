package stats

import (
	"math"

	"github.com/aclements/go-moremath/stats"

	"github.com/lynxbase/nsop/internal/model"
)

// Change classifies a row of a comparison.
type Change int

const (
	Unchanged Change = iota
	// Faster means better: lower for costs such as sec/op and B/op,
	// higher for throughput such as B/s.
	Faster
	Slower
)

// Comparison is head against base over every unit either run has. It is
// immutable once built, so one value can be cached and shared.
type Comparison struct {
	// Units are the units either run has, in tab order.
	Units []string
	units map[string]*UnitComparison
}

// UnitComparison is the comparison of two runs in one unit.
type UnitComparison struct {
	Unit           string
	HigherIsBetter bool
	// Packages hold the benchmarks both runs have in this unit, packages in
	// order of first appearance in head, benchmarks in head's order.
	Packages []PackageComparison
	// Faster, Slower and Unchanged count the rows of all packages.
	Faster, Slower, Unchanged int
	// Geomean summarizes all rows; nil when no row has a ratio.
	Geomean *Geomean
	// OnlyBase and OnlyHead are the benchmarks with this unit in one run
	// only, in that run's order.
	OnlyBase, OnlyHead []Key

	rows map[Key]*Row
}

// PackageComparison holds the rows of one package.
type PackageComparison struct {
	Package                   string
	Rows                      []*Row
	Faster, Slower, Unchanged int
	// Geomean is nil when no row has a ratio.
	Geomean *Geomean
}

// Row is one benchmark both runs have.
type Row struct {
	Key
	// Procs is head's GOMAXPROCS suffix.
	Procs      int
	Base, Head Summary
	// BaseValues and HeadValues are the samples in run order. They share
	// memory with the model.Results the comparison was built from.
	BaseValues, HeadValues []float64
	Delta                  Delta
	Change                 Change
}

// Geomean is benchstat's geomean row over a set of rows.
type Geomean struct {
	// Base and Head are the geometric means of the medians over the rows
	// whose medians are both positive; 0 when there is none.
	Base, Head float64
	// Pct is the geometric mean of the per-row ratios head/base, minus 1,
	// in percent. As in benchstat, a row with equal medians has ratio 1
	// even when both are zero, so Pct can differ from Head/Base - 1 when
	// Skipped > 0. Rows with unequal medians of which one is zero or
	// negative have no ratio and are left out of Pct; benchstat prints
	// "?" or no geomean then.
	Pct float64
	// N counts the rows in Base and Head; Skipped the rows left out of
	// them because a median is zero or negative.
	N, Skipped int
}

// Compare compares head with base for every unit either has. Benchmarks are
// matched by package and name; each run holds a benchmark at most once.
func Compare(base, head *model.Results) *Comparison {
	c := &Comparison{Units: Units(base, head), units: make(map[string]*UnitComparison)}
	for _, unit := range c.Units {
		c.units[unit] = compareUnit(base, head, unit)
	}
	return c
}

// Unit returns the comparison in unit, or nil when neither run has it.
func (c *Comparison) Unit(unit string) *UnitComparison {
	return c.units[unit]
}

// Row returns the row of k, or nil when one of the runs lacks k in this unit.
func (u *UnitComparison) Row(k Key) *Row {
	return u.rows[k]
}

func compareUnit(base, head *model.Results, unit string) *UnitComparison {
	u := &UnitComparison{Unit: unit, HigherIsBetter: HigherIsBetter(unit), rows: make(map[Key]*Row)}

	baseByKey := make(map[Key]*model.Benchmark)
	for i := range base.Benchmarks {
		b := &base.Benchmarks[i]
		if values(b, unit) != nil {
			baseByKey[Key{b.Package, b.Name}] = b
		}
	}

	pkgIndex := make(map[string]int)
	inHead := make(map[Key]bool)
	for i := range head.Benchmarks {
		h := &head.Benchmarks[i]
		hv := values(h, unit)
		if hv == nil {
			continue
		}
		k := Key{h.Package, h.Name}
		inHead[k] = true
		b, ok := baseByKey[k]
		if !ok {
			u.OnlyHead = append(u.OnlyHead, k)
			continue
		}
		bv := values(b, unit)
		bs, hs := newSample(bv), newSample(hv)
		row := &Row{Key: k, Procs: h.Procs, Base: summarize(bs), Head: summarize(hs), BaseValues: bv, HeadValues: hv}
		row.Delta = compare(bs, hs, row.Base.Median, row.Head.Median)
		row.Change = classify(row, u.HigherIsBetter)
		u.rows[k] = row

		pi, ok := pkgIndex[k.Package]
		if !ok {
			pi = len(u.Packages)
			pkgIndex[k.Package] = pi
			u.Packages = append(u.Packages, PackageComparison{Package: k.Package})
		}
		u.Packages[pi].Rows = append(u.Packages[pi].Rows, row)
	}
	for i := range base.Benchmarks {
		b := &base.Benchmarks[i]
		k := Key{b.Package, b.Name}
		if baseByKey[k] == b && !inHead[k] {
			u.OnlyBase = append(u.OnlyBase, k)
		}
	}

	var all []*Row
	for i := range u.Packages {
		p := &u.Packages[i]
		p.Faster, p.Slower, p.Unchanged = count(p.Rows)
		p.Geomean = geomean(p.Rows)
		u.Faster += p.Faster
		u.Slower += p.Slower
		u.Unchanged += p.Unchanged
		all = append(all, p.Rows...)
	}
	u.Geomean = geomean(all)
	return u
}

// classify counts a significant change of the medians as faster or slower.
// A significant result with equal medians counts as unchanged.
func classify(r *Row, higherIsBetter bool) Change {
	if !r.Delta.Significant || r.Head.Median == r.Base.Median {
		return Unchanged
	}
	if (r.Head.Median > r.Base.Median) == higherIsBetter {
		return Faster
	}
	return Slower
}

func count(rows []*Row) (faster, slower, unchanged int) {
	for _, r := range rows {
		switch r.Change {
		case Faster:
			faster++
		case Slower:
			slower++
		default:
			unchanged++
		}
	}
	return
}

func geomean(rows []*Row) *Geomean {
	var bases, heads, ratios []float64
	skipped := 0
	for _, r := range rows {
		b, h := r.Base.Median, r.Head.Median
		switch {
		case b > 0 && h > 0:
			bases = append(bases, b)
			heads = append(heads, h)
			ratios = append(ratios, h/b)
		case b == h:
			ratios = append(ratios, 1)
			skipped++
		default:
			skipped++
		}
	}
	if len(ratios) == 0 {
		return nil
	}
	g := &Geomean{Pct: (stats.GeoMean(ratios) - 1) * 100, N: len(bases), Skipped: skipped}
	if len(bases) > 0 {
		g.Base, g.Head = stats.GeoMean(bases), stats.GeoMean(heads)
	}
	// A ratio of extreme medians can overflow to +Inf or underflow to 0.
	if math.IsNaN(g.Pct) || math.IsInf(g.Pct, 0) {
		return nil
	}
	return g
}

// Overview is a run against its previous run, as the Releases list and the
// Release page summarize it.
type Overview struct {
	// Geomean change in percent per unit; nil when the unit is absent or
	// no benchmark has a ratio in it.
	SecPerOp, BytesPerOp, AllocsPerOp *float64
	// Benchmarks by their sec/op change.
	Faster, Slower, Unchanged int
}

// Overview summarizes c by sec/op, B/op and allocs/op.
func (c *Comparison) Overview() Overview {
	pct := func(unit string) *float64 {
		if u := c.Unit(unit); u != nil && u.Geomean != nil {
			return new(u.Geomean.Pct)
		}
		return nil
	}
	o := Overview{SecPerOp: pct("sec/op"), BytesPerOp: pct("B/op"), AllocsPerOp: pct("allocs/op")}
	if u := c.Unit("sec/op"); u != nil {
		o.Faster, o.Slower, o.Unchanged = u.Faster, u.Slower, u.Unchanged
	}
	return o
}
