package stats

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/aclements/go-moremath/stats"
	"golang.org/x/perf/benchmath"
	"golang.org/x/perf/benchunit"

	"github.com/lynxbase/nsop/internal/model"
)

// BenchstatRun is one side of WriteBenchstat.
type BenchstatRun struct {
	Label   string
	Results *model.Results
	// GOOS, GOARCH and CPU are the values of the goos, goarch and cpu lines
	// go test prints; empty when not known.
	GOOS, GOARCH, CPU string
}

// WriteBenchstat writes head against base as "benchstat base.txt head.txt"
// prints it when base.txt and head.txt hold the go test output of the two
// runs: the goos, goarch, pkg and cpu lines, then one table per unit with
// the labels of base and head as column headers, and a "pkg:" line before
// the tables of each further package.
//
// The text follows benchstat's defaults: packages in alphabetical order,
// units and rows in order of first appearance in base then head, rows
// named like go test without the "Benchmark" prefix ("Phrase/phrase-16"),
// footnotes for benchstat's warnings. module is prefixed to package paths
// in the "pkg:" lines. A goos, goarch or cpu line is written only when base
// and head have the same value: benchstat puts runs whose values differ in
// tables of their own, which this text does not have.
func WriteBenchstat(w io.Writer, base, head BenchstatRun, module string) error {
	labels := [2]string{base.Label, head.Label}
	shared := func(b, h string) string {
		if b != h {
			return ""
		}
		return b
	}
	goos, goarch, cpu := shared(base.GOOS, head.GOOS), shared(base.GOARCH, head.GOARCH), shared(base.CPU, head.CPU)
	unitOrder := make(map[string]int)
	nameOrder := make(map[string]int)
	tables := make(map[[2]string]*bsTable)
	for side, r := range [2]*model.Results{base.Results, head.Results} {
		for _, b := range r.Benchmarks {
			name := fullName(b)
			if _, ok := nameOrder[name]; !ok {
				nameOrder[name] = len(nameOrder)
			}
			for _, m := range b.Metrics {
				if len(m.Values) == 0 {
					continue
				}
				if _, ok := unitOrder[m.Unit]; !ok {
					unitOrder[m.Unit] = len(unitOrder)
				}
				tk := [2]string{b.Package, m.Unit}
				t := tables[tk]
				if t == nil {
					t = &bsTable{pkg: b.Package, unit: m.Unit, cells: make(map[bsKey]*bsCell)}
					tables[tk] = t
				}
				ck := bsKey{name, side}
				c := t.cells[ck]
				if c == nil {
					c = new(bsCell)
					t.cells[ck] = c
					if !slices.Contains(t.rows, name) {
						t.rows = append(t.rows, name)
					}
					if !slices.Contains(t.cols, side) {
						t.cols = append(t.cols, side)
					}
				}
				c.values = append(c.values, m.Values...)
			}
		}
	}

	sorted := make([]*bsTable, 0, len(tables))
	for _, t := range tables {
		slices.SortFunc(t.rows, func(a, b string) int { return nameOrder[a] - nameOrder[b] })
		slices.Sort(t.cols)
		t.summarize()
		sorted = append(sorted, t)
	}
	slices.SortFunc(sorted, func(a, b *bsTable) int {
		return cmp.Or(strings.Compare(a.pkg, b.pkg), unitOrder[a.unit]-unitOrder[b.unit])
	})

	for i, t := range sorted {
		if i > 0 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
		// benchstat prints the configuration of the first table and then
		// the values that change; only pkg changes between packages.
		var config [][2]string
		if i == 0 {
			config = append(config, [2]string{"goos", goos}, [2]string{"goarch", goarch})
		}
		if i == 0 || t.pkg != sorted[i-1].pkg {
			config = append(config, [2]string{"pkg", importPath(module, t.pkg)})
		}
		if i == 0 {
			config = append(config, [2]string{"cpu", cpu})
		}
		for _, kv := range config {
			if kv[1] == "" {
				continue
			}
			if _, err := fmt.Fprintf(w, "%s: %s\n", kv[0], kv[1]); err != nil {
				return err
			}
		}
		if err := t.write(w, labels); err != nil {
			return err
		}
	}
	return nil
}

// fullName is the row name benchstat gives a benchmark.
func fullName(b model.Benchmark) string {
	name := strings.TrimPrefix(b.Name, "Benchmark")
	if b.Procs != 1 {
		name += "-" + strconv.Itoa(b.Procs)
	}
	return name
}

// bsTable is one table of the text: a package and a unit.
type bsTable struct {
	pkg, unit string
	rows      []string // full names
	cols      []int    // sides with cells: 0 base, 1 head
	cells     map[bsKey]*bsCell
	summary   map[int]*bsSummary
}

type bsKey struct {
	row  string
	side int
}

type bsCell struct {
	values   []float64
	sample   *benchmath.Sample
	summary  benchmath.Summary
	baseline *bsCell
	cmp      benchmath.Comparison
}

type bsSummary struct {
	hasSummary bool
	summary    float64
	hasRatio   bool
	ratio      float64
	warnings   []error
}

// summarize computes the cells and the geomean row as benchstat's table
// builder does. The first column is the baseline of the others.
func (t *bsTable) summarize() {
	for _, c := range t.cells {
		c.sample = newSample(c.values)
		c.summary = benchmath.AssumeNothing.Summary(c.sample, Confidence)
	}
	baseCol := t.cols[0]
	for k, c := range t.cells {
		if k.side == baseCol {
			continue
		}
		if b, ok := t.cells[bsKey{k.row, baseCol}]; ok {
			c.baseline = b
			c.cmp = benchmath.AssumeNothing.Compare(b.sample, c.sample)
		}
	}

	nBase := 0
	for _, row := range t.rows {
		if _, ok := t.cells[bsKey{row, baseCol}]; ok {
			nBase++
		}
	}
	t.summary = make(map[int]*bsSummary)
	for i, col := range t.cols {
		s := new(bsSummary)
		t.summary[col] = s
		var summaries, ratios []float64
		badRatio := false
		for _, row := range t.rows {
			c, ok := t.cells[bsKey{row, col}]
			if !ok {
				continue
			}
			summaries = append(summaries, c.summary.Center)
			if c.baseline == nil {
				continue
			}
			a, b := c.summary.Center, c.baseline.summary.Center
			switch {
			case a == b:
				ratios = append(ratios, 1)
			case b == 0:
				badRatio = true
				ratios = append(ratios, 0)
			default:
				ratios = append(ratios, a/b)
			}
		}
		if i > 0 && nBase != len(ratios) {
			s.warnings = append(s.warnings, fmt.Errorf("benchmark set differs from baseline; geomeans may not be comparable"))
		}
		if gm := stats.GeoMean(summaries); math.IsNaN(gm) {
			s.warnings = append(s.warnings, fmt.Errorf("summaries must be >0 to compute geomean"))
		} else {
			s.hasSummary, s.summary = true, gm
		}
		if i > 0 && !badRatio {
			if gm := stats.GeoMean(ratios); math.IsNaN(gm) {
				s.warnings = append(s.warnings, fmt.Errorf("ratios must be >0 to compute geomean"))
			} else {
				s.hasRatio, s.ratio = true, gm
			}
		}
	}
}

// write renders the table as benchtab.Table.ToText does.
func (t *bsTable) write(w io.Writer, labels [2]string) error {
	var o textTable
	const labelCols = 1
	const centerCols = 3 // <center ±> <CI> <warnings>
	const deltaCols = 3  // <P%> <(p=0.PPP n=N)> <warnings>
	startCol := func(exp int) int {
		if exp == 0 {
			return labelCols
		}
		return labelCols + centerCols + (exp-1)*(centerCols+deltaCols)
	}

	var warningList []string
	warningSet := make(map[string]int)
	warn := func(msgs ...[]error) {
		var footnotes []string
		for _, msgs1 := range msgs {
			for _, msg := range msgs1 {
				s := msg.Error()
				i, ok := warningSet[s]
				if !ok {
					i = len(warningList)
					warningSet[s] = i
					warningList = append(warningList, s)
				}
				footnotes = append(footnotes, superscript(i+1))
			}
		}
		o.cell(strings.Join(footnotes, " "))
	}

	rEdge := startCol(len(t.cols) + 1)
	o.row()
	for i, side := range t.cols {
		l, r := startCol(i), startCol(i+1)
		o.col(l).span(r-l, labels[side], center, leftMargin(" │ "))
	}
	o.col(rEdge).cell("", leftMargin(" │"))

	o.row()
	for i := range t.cols {
		l := startCol(i)
		o.col(l)
		o.span(centerCols, t.unit, center, leftMargin(" │ "))
		if i > 0 {
			o.span(deltaCols, "vs base", left, leftMargin("  "))
		}
		for j := l + 1; j < o.curCol; j++ {
			o.setShrink(j)
		}
	}
	o.col(rEdge).cell("", leftMargin(" │"))

	unitClass := benchunit.ClassOf(t.unit)
	for _, row := range t.rows {
		o.row()
		o.cell(row)
		var centers []float64
		for _, col := range t.cols {
			if c, ok := t.cells[bsKey{row, col}]; ok {
				centers = append(centers, c.summary.Center)
			}
		}
		scaler := benchunit.CommonScale(centers, unitClass)
		for exp, col := range t.cols {
			c, ok := t.cells[bsKey{row, col}]
			if !ok {
				continue
			}
			o.col(startCol(exp))
			o.cell(scaler.Format(c.summary.Center), right)
			o.cell(c.summary.PctRangeString(), right, leftMargin(" ± "))
			warn(c.sample.Warnings, c.summary.Warnings)
			if exp > 0 && c.baseline != nil {
				o.cell(formatDelta(c.cmp, c.baseline.summary.Center, c.summary.Center), right)
				o.cell("(" + c.cmp.String() + ")")
				warn(c.cmp.Warnings)
			}
		}
	}

	if len(t.rows) > 1 {
		o.row()
		o.cell("geomean")
		for exp, col := range t.cols {
			s := t.summary[col]
			if s.hasSummary {
				o.col(startCol(exp))
				o.cell(benchunit.Scale(s.summary, unitClass), right)
			}
			if exp > 0 {
				o.col(startCol(exp) + centerCols)
				if s.hasRatio {
					o.cell(fmt.Sprintf("%+.2f%%", (s.ratio-1)*100), right)
				} else {
					o.cell("?")
				}
			}
			o.col(startCol(exp+1) - 1)
			warn(s.warnings)
		}
	}

	if err := o.format(w); err != nil {
		return err
	}
	for i, msg := range warningList {
		if _, err := fmt.Fprintf(w, "%s %s\n", superscript(i+1), msg); err != nil {
			return err
		}
	}
	return nil
}

// formatDelta is benchmath.Comparison.FormatDelta with the significance
// rule of Delta, P < Alpha, so that the text and the site agree at P == Alpha.
func formatDelta(c benchmath.Comparison, old, new float64) string {
	switch {
	case !(c.P < Alpha):
		return "~"
	case old == new:
		return "0.00%"
	case old == 0:
		return "?"
	}
	return fmt.Sprintf("%+.2f%%", (new/old-1)*100)
}

var superDigits = []rune("⁰¹²³⁴⁵⁶⁷⁸⁹")

func superscript(i int) string {
	if i == 0 {
		return string(superDigits[0])
	}
	var buf []rune
	for ; i > 0; i /= 10 {
		buf = append([]rune{superDigits[i%10]}, buf...)
	}
	return string(buf)
}

// importPath is the import path of package pkg of module as go test prints
// it after "pkg:"; the package at the module root, ".", is module itself.
func importPath(module, pkg string) string {
	if pkg == "." {
		return module
	}
	return strings.Trim(module+"/"+pkg, "/")
}
