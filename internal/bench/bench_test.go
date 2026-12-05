package bench

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
)

const output = `goos: darwin
goarch: arm64
pkg: github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter
cpu: Apple M3 Max
BenchmarkPhrase/phrase-16         	   21534	      5570 ns/op	 183.81 MB/s	    1024 B/op	       3 allocs/op
BenchmarkPhrase/phrase-16         	   21000	      5600 ns/op	 182.83 MB/s	    1024 B/op	       3 allocs/op
BenchmarkPhrase/phrase-16         	   20000	      5500 ns/op	 186.15 MB/s	    1024 B/op	       3 allocs/op
BenchmarkFilter/size=1k/kind=and-16 	  100000	     10200 ns/op	        42.5 tokens/op	       0 B/op	       0 allocs/op
BenchmarkFilter/size=1k/kind=and-16 	  100000	     10300 ns/op	        42.5 tokens/op	       0 B/op	       0 allocs/op
BenchmarkFilter/size=1k/kind=and-16 	  100000	     10100 ns/op	        42.5 tokens/op	       0 B/op	       0 allocs/op
--- BENCH: BenchmarkFilter
    tokenfilter_test.go:44: some log line
BenchmarkPhrase/phrase-16         	   garbage	      5500 ns/op
BenchmarkWords 	    3000	    400000 ns/op
BenchmarkWords 	    3100	    410000 ns/op	      12 B/op
BenchmarkWords 	    3200	    390000 ns/op
PASS
ok  	github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter	3.912s
`

func TestParse(t *testing.T) {
	got, err := Parse(strings.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	want := []model.Benchmark{{
		Name:       "BenchmarkPhrase/phrase",
		Procs:      16,
		Iterations: []int64{21534, 21000, 20000},
		Metrics: []model.Metric{
			{Unit: "sec/op", Values: []float64{5570e-9, 5600e-9, 5500e-9}},
			{Unit: "B/s", Values: []float64{183.81e6, 182.83e6, 186.15e6}},
			{Unit: "B/op", Values: []float64{1024, 1024, 1024}},
			{Unit: "allocs/op", Values: []float64{3, 3, 3}},
		},
	}, {
		Name:       "BenchmarkFilter/size=1k/kind=and",
		Procs:      16,
		Iterations: []int64{100000, 100000, 100000},
		Metrics: []model.Metric{
			{Unit: "sec/op", Values: []float64{10200e-9, 10300e-9, 10100e-9}},
			{Unit: "tokens/op", Values: []float64{42.5, 42.5, 42.5}},
			{Unit: "B/op", Values: []float64{0, 0, 0}},
			{Unit: "allocs/op", Values: []float64{0, 0, 0}},
		},
	}, {
		// B/op is in one sample only and is dropped.
		Name:       "BenchmarkWords",
		Procs:      1,
		Iterations: []int64{3000, 3100, 3200},
		Metrics: []model.Metric{
			{Unit: "sec/op", Values: []float64{400000e-9, 410000e-9, 390000e-9}},
		},
	}}
	if len(got) != len(want) {
		t.Fatalf("got %d benchmarks, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.Name != w.Name || g.Procs != w.Procs || !reflect.DeepEqual(g.Iterations, w.Iterations) {
			t.Errorf("benchmark %d: got %s procs %d iterations %v, want %s procs %d iterations %v",
				i, g.Name, g.Procs, g.Iterations, w.Name, w.Procs, w.Iterations)
		}
		if len(g.Metrics) != len(w.Metrics) {
			t.Errorf("%s: got metrics %+v, want %+v", w.Name, g.Metrics, w.Metrics)
			continue
		}
		for j, wm := range w.Metrics {
			gm := g.Metrics[j]
			if gm.Unit != wm.Unit || len(gm.Values) != len(wm.Values) {
				t.Errorf("%s: metric %d: got %+v, want %+v", w.Name, j, gm, wm)
				continue
			}
			for k := range wm.Values {
				if d := gm.Values[k] - wm.Values[k]; d > 1e-9*wm.Values[k] || d < -1e-9*wm.Values[k] {
					t.Errorf("%s %s sample %d: got %g, want %g", w.Name, wm.Unit, k, gm.Values[k], wm.Values[k])
				}
			}
		}
	}
}

func TestSplitName(t *testing.T) {
	for _, tc := range []struct{ name, parent, sub string }{
		{"BenchmarkPhrase/phrase", "BenchmarkPhrase", "phrase"},
		{"BenchmarkFilter/size=1k/kind=and", "BenchmarkFilter", "size=1k/kind=and"},
		{"BenchmarkWords", "BenchmarkWords", ""},
	} {
		if p, s := SplitName(tc.name); p != tc.parent || s != tc.sub {
			t.Errorf("SplitName(%q) = %q, %q; want %q, %q", tc.name, p, s, tc.parent, tc.sub)
		}
	}
}

func TestFuncs(t *testing.T) {
	const src = `package tokenfilter

import (
	"fmt"
	tt "testing"
)

// BenchmarkPhrase measures phrase matching.
func BenchmarkPhrase(b *tt.B) {
	for b.Loop() {
		fmt.Sprint()
	}
}

func Benchmark(b *tt.B) {}

func Benchmarkhelper(b *tt.B) {}

func BenchmarkTwoArgs(b *tt.B, n int) {}

func BenchmarkReturns(b *tt.B) error { return nil }

func TestPhrase(t *tt.T) {}

type s struct{}

func (s) BenchmarkMethod(b *tt.B) {}

func BenchmarkWords(b *tt.B) {
	b.Run("x", func(b *tt.B) {})
}
`
	const file = "github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter/phrase_test.go"
	got, err := Funcs(file, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []Func{
		{"BenchmarkPhrase", model.Location{File: file, Line: 9, EndLine: 13}},
		{"Benchmark", model.Location{File: file, Line: 15, EndLine: 15}},
		{"BenchmarkWords", model.Location{File: file, Line: 29, EndLine: 31}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
