// Package bench reads go test benchmark output into model.Benchmark values,
// finds Benchmark functions in test files and describes how they are written.
package bench

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/perf/benchfmt"

	"github.com/lynxbase/nsop/internal/model"
)

// Parse reads go test output and returns one Benchmark per benchmark name
// and GOMAXPROCS, in order of first appearance, with one value per sample
// for each unit. Units and values are tidied as benchstat does: ns/op
// becomes sec/op in seconds, MB/s becomes B/s in bytes.
//
// Lines that are not benchmark results are ignored, and so are malformed
// result lines. A unit missing from some samples of a benchmark is dropped
// for that benchmark, so every Metric stays aligned with Iterations.
//
// Package, Test, Output and Profiles are left for the caller to set.
func Parse(r io.Reader) ([]model.Benchmark, error) {
	type key struct {
		name  string
		procs int
	}
	type sample struct {
		iters  int64
		values map[string]float64
	}
	type acc struct {
		units   []string // in order of first appearance
		samples []sample
	}
	var order []key
	accs := make(map[key]*acc)

	rd := benchfmt.NewReader(r, "")
	for rd.Scan() {
		res, ok := rd.Result().(*benchfmt.Result)
		if !ok {
			continue
		}
		name, procs := splitProcs(res.Name)
		k := key{name, procs}
		a := accs[k]
		if a == nil {
			a = &acc{}
			accs[k] = a
			order = append(order, k)
		}
		smp := sample{iters: int64(res.Iters), values: make(map[string]float64, len(res.Values))}
		for _, v := range res.Values {
			if _, dup := smp.values[v.Unit]; dup {
				continue
			}
			smp.values[v.Unit] = v.Value
			if !slices.Contains(a.units, v.Unit) {
				a.units = append(a.units, v.Unit)
			}
		}
		a.samples = append(a.samples, smp)
	}
	if err := rd.Err(); err != nil {
		return nil, fmt.Errorf("read benchmark output: %w", err)
	}

	out := make([]model.Benchmark, 0, len(order))
	for _, k := range order {
		a := accs[k]
		b := model.Benchmark{Name: k.name, Procs: k.procs}
		for _, s := range a.samples {
			b.Iterations = append(b.Iterations, s.iters)
		}
	units:
		for _, u := range a.units {
			m := model.Metric{Unit: u, Values: make([]float64, 0, len(a.samples))}
			for _, s := range a.samples {
				v, ok := s.values[u]
				if !ok {
					continue units
				}
				m.Values = append(m.Values, v)
			}
			b.Metrics = append(b.Metrics, m)
		}
		out = append(out, b)
	}
	return out, nil
}

// splitProcs returns the benchmark name with its "Benchmark" prefix and
// without the GOMAXPROCS suffix, and the GOMAXPROCS (1 without a suffix).
// benchfmt strips the prefix and treats a trailing "-<digits>" as the
// suffix, as go test writes it.
func splitProcs(n benchfmt.Name) (string, int) {
	base, parts := n.Parts()
	procs := 1
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		if last[0] == '-' {
			if p, err := strconv.Atoi(string(last[1:])); err == nil {
				procs = p
				parts = parts[:len(parts)-1]
			}
		}
	}
	var sb strings.Builder
	sb.WriteString("Benchmark")
	sb.Write(base)
	for _, p := range parts {
		sb.Write(p)
	}
	return sb.String(), procs
}

// SplitName splits a benchmark name into its Benchmark function and the
// sub-benchmark path: "BenchmarkPhrase/phrase/n=3" gives "BenchmarkPhrase"
// and "phrase/n=3". sub is empty for a benchmark without sub-benchmarks.
func SplitName(name string) (parent, sub string) {
	parent, sub, _ = strings.Cut(name, "/")
	return parent, sub
}
