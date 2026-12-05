package profile

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
)

func TestIndexFunctions(t *testing.T) {
	const pkg = module + "/a"
	// Profile of benchmark 0: BenchmarkRun.func1 -> Run -> (*Set[go.shape.int]).Add.
	p0 := newFakeProfile("cpu", "nanoseconds")
	p0.fn(pkg+".BenchmarkRun.func1", pkg+"/a_test.go", 7)
	p0.fn(pkg+".Run", pkg+"/a.go", 5)
	p0.fn(pkg+".(*Set[go.shape.int]).Add", pkg+"/a.go", 12)
	p0.fn("runtime.memmove", "runtime/memmove.s", 1)
	bench, run := p0.loc(pkg+".BenchmarkRun.func1:8"), p0.loc(pkg+".Run:6")
	p0.sample(9990, p0.loc(pkg+".(*Set[go.shape.int]).Add:13"), run, bench)
	p0.sample(9, run, bench)
	p0.sample(1, p0.loc("runtime.memmove:2"), run, bench) // 0.01%: dropped from uses
	// Profile of benchmark 2: only Run.
	p2 := newFakeProfile("cpu", "nanoseconds")
	p2.fn(pkg+".Run", pkg+"/a.go", 5)
	p2.sample(4, p2.loc(pkg+".Run:6"))

	files := map[string][]byte{
		"0.cpu.pprof": p0.bytes(t),
		"2.cpu.pprof": p2.bytes(t),
		pkg + "/a.go": []byte(`package a

type Set[T comparable] map[T]bool

func Run() {}

func (s *Set[T]) Add(v T) { (*s)[v] = true }

func (s Set[T]) Has(v T) bool { return s[v] }

type T struct{}

func (T) Value() {}

func (*T) Pointer() {}

func Map[K comparable](k K) {}

func init() {}
`),
		pkg + "/a_test.go": []byte(`package a_test

import "testing"

func BenchmarkRun(b *testing.B) {}
`),
	}
	open := func(path string) (io.ReadCloser, error) {
		b, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return io.NopCloser(bytes.NewReader(b)), nil
	}
	source := func(path string) ([]byte, error) {
		b, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return b, nil
	}
	run0 := &model.Run{Repo: model.Repo{Module: module}}
	results := &model.Results{Benchmarks: []model.Benchmark{
		{Package: "a", Name: "BenchmarkRun/small", Profiles: map[string]string{"cpu": "0.cpu.pprof"}, Test: &model.Location{File: pkg + "/a_test.go", Line: 5}},
		{Package: "a", Name: "BenchmarkRun/missing", Profiles: map[string]string{"cpu": "1.cpu.pprof"}},
		{Package: "a", Name: "BenchmarkRun/other", Profiles: map[string]string{"cpu": "2.cpu.pprof"}},
	}}
	index, err := IndexFunctions(run0, results, open, source)
	if err != nil {
		t.Fatal(err)
	}

	want := []model.FunctionEntry{
		{Name: pkg + ".(*Set[go.shape.int]).Add", File: pkg + "/a.go", Line: 12, Uses: []model.FunctionUse{{Benchmark: 0, FlatPct: 99.9, CumPct: 99.9}}},
		{Name: pkg + ".(*T).Pointer", File: pkg + "/a.go", Line: 15},
		{Name: pkg + ".BenchmarkRun.func1", File: pkg + "/a_test.go", Line: 7, Uses: []model.FunctionUse{{Benchmark: 0, FlatPct: 0, CumPct: 100}}},
		{Name: pkg + ".Map[...]", File: pkg + "/a.go", Line: 17},
		{Name: pkg + ".Run", File: pkg + "/a.go", Line: 5, Uses: []model.FunctionUse{{Benchmark: 0, FlatPct: 0.09, CumPct: 100}, {Benchmark: 2, FlatPct: 100, CumPct: 100}}},
		{Name: pkg + ".Set[...].Has", File: pkg + "/a.go", Line: 9},
		{Name: pkg + ".T.Value", File: pkg + "/a.go", Line: 13},
		{Name: pkg + "_test.BenchmarkRun", File: pkg + "/a_test.go", Line: 5},
		{Name: "runtime.memmove", File: "runtime/memmove.s", Line: 1},
	}
	if !reflect.DeepEqual(index.Functions, want) {
		got, _ := json.MarshalIndent(index.Functions, "", "  ")
		t.Errorf("functions:\n%s", got)
	}
	// Run holds all of func1 and Add 99.9% of Run.
	if want := [][]int{{4, 0}, {}, {}}; !reflect.DeepEqual(index.Measures, want) {
		t.Errorf("measures %v, want %v", index.Measures, want)
	}
}
