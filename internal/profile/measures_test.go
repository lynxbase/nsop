package profile

import (
	"reflect"
	"testing"

	"github.com/google/pprof/profile"
)

func TestMeasures(t *testing.T) {
	const pkg = module + "/a"
	f := newFakeProfile("cpu", "nanoseconds")
	for _, name := range []string{
		"runtime.gcBgMarkWorker", "testing.(*B).runN",
		pkg + ".BenchmarkX.func1", pkg + ".BenchmarkX.func1.1", pkg + ".BenchmarkXY",
		pkg + ".A", pkg + ".B", pkg + ".setup", "bytes.Index",
	} {
		f.fn(name, "", 1)
	}
	f.fn(pkg+".run", pkg+"/a_test.go", 1)
	loc := func(name string) *profile.Location { return f.loc(name + ":1") }
	runN, outer, inner := loc("testing.(*B).runN"), loc(pkg+".BenchmarkX.func1"), loc(pkg+".BenchmarkX.func1.1")
	a, b, run := loc(pkg+".A"), loc(pkg+".B"), loc(pkg+".run")
	f.sample(500, loc("runtime.gcBgMarkWorker"))
	f.sample(40, loc("bytes.Index"), b, a, run, inner, outer, runN)
	f.sample(10, b, a, run, inner, outer, runN)
	f.sample(40, a, run, inner, outer, runN)
	f.sample(10, loc(pkg+".setup"), outer, runN)
	f.sample(300, loc(pkg+".BenchmarkXY"), runN)
	tr, err := f.parse(t).Tree(CPU)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, i := range tr.Measures("BenchmarkX", pkg) {
		got = append(got, tr.Functions[i].Short)
	}
	// run is a helper of the test file; B holds 50 of A's 90; bytes.Index
	// under B is not in the module.
	if want := []string{"a.A", "a.B"}; !reflect.DeepEqual(got, want) {
		t.Errorf("measures %v, want %v", got, want)
	}
	if m := tr.Measures("BenchmarkZ", pkg); len(m) != 0 {
		t.Errorf("measures of an absent benchmark: %v", m)
	}
}
