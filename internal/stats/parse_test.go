package stats

import (
	"cmp"
	"os"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/perf/benchfmt"

	"github.com/lynxbase/nsop/internal/model"
)

// readGoTest parses go test output into model.Results the way the importer
// stores it: packages below module, names with the Benchmark prefix and
// without the -procs suffix, one metric per unit in line order.
func readGoTest(t testing.TB, path, module string) *model.Results {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	res := new(model.Results)
	index := make(map[Key]int)
	r := benchfmt.NewReader(f, path)
	for r.Scan() {
		rec, ok := r.Result().(*benchfmt.Result)
		if !ok {
			continue
		}
		// The store names the package at the module root ".".
		pkg := cmp.Or(strings.TrimPrefix(strings.TrimPrefix(string(rec.GetConfig("pkg")), module), "/"), ".")
		name, procs := splitProcs(rec.Name.String())
		k := Key{pkg, "Benchmark" + name}
		i, ok := index[k]
		if !ok {
			i = len(res.Benchmarks)
			index[k] = i
			res.Benchmarks = append(res.Benchmarks, model.Benchmark{Package: pkg, Name: k.Name, Procs: procs})
		}
		b := &res.Benchmarks[i]
		b.Iterations = append(b.Iterations, int64(rec.Iters))
	values:
		for _, v := range rec.Values {
			for j := range b.Metrics {
				if b.Metrics[j].Unit == v.Unit {
					b.Metrics[j].Values = append(b.Metrics[j].Values, v.Value)
					continue values
				}
			}
			b.Metrics = append(b.Metrics, model.Metric{Unit: v.Unit, Values: []float64{v.Value}})
		}
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return res
}

func splitProcs(name string) (string, int) {
	if i := strings.LastIndexByte(name, '-'); i >= 0 {
		if n, err := strconv.Atoi(name[i+1:]); err == nil {
			return name[:i], n
		}
	}
	return name, 1
}

const lynxdb = "github.com/lynxbase/lynxdb"

// releases returns the outputs of 26.12.1.106 and 26.12.2.9 in testdata.
func releases(t testing.TB) (base, head *model.Results) {
	return readGoTest(t, "testdata/old.txt", lynxdb), readGoTest(t, "testdata/new.txt", lynxdb)
}

func samples(t *testing.T, r *model.Results, pkg, name, unit string) []float64 {
	t.Helper()
	b := find(r, Key{pkg, name})
	if b == nil {
		t.Fatalf("no %s %s", pkg, name)
	}
	v := values(b, unit)
	if v == nil {
		t.Fatalf("no %s in %s %s", unit, pkg, name)
	}
	return v
}
