package profile

import (
	"reflect"
	"testing"

	"github.com/google/pprof/profile"

	"github.com/lynxbase/nsop/internal/model"
)

// timedProfile is a benchmark whose setup, outside the loop of lines 10 to
// 14 of its test file, outweighs the loop:
//
//	BenchmarkX.func1:5  -> a.Setup                     200
//	BenchmarkX.func1:6  -> benchdata.Append -> a.Encode 500
//	BenchmarkX.func1:11 -> a.Work -> a.inner             80
//	BenchmarkX.func1:11 -> a.Work                        20
//	BenchmarkX.func1:12 -> a.verify (test file)          30
func timedProfile() *fakeProfile {
	const pkg = module + "/a"
	f := newFakeProfile("cpu", "nanoseconds")
	f.fn("testing.(*B).runN", "testing/benchmark.go", 1)
	f.fn(pkg+".BenchmarkX.func1", pkg+"/a_test.go", 4)
	f.fn(pkg+".verify", pkg+"/a_test.go", 30)
	f.fn(pkg+".Setup", pkg+"/setup.go", 1)
	f.fn(pkg+".Encode", pkg+"/encode.go", 1)
	f.fn(pkg+".Work", pkg+"/work.go", 1)
	f.fn(pkg+".inner", pkg+"/work.go", 20)
	f.fn(module+"/internal/benchdata.Append", module+"/internal/benchdata/gen.go", 1)
	runN := f.loc("testing.(*B).runN:10")
	at := func(line string) *profile.Location { return f.loc(pkg + ".BenchmarkX.func1:" + line) }
	work := f.loc(pkg + ".Work:3")
	f.sample(200, f.loc(pkg+".Setup:2"), at("5"), runN)
	f.sample(500, f.loc(pkg+".Encode:2"), f.loc(module+"/internal/benchdata.Append:2"), at("6"), runN)
	f.sample(80, f.loc(pkg+".inner:21"), work, at("11"), runN)
	f.sample(20, work, at("11"), runN)
	f.sample(30, f.loc(pkg+".verify:31"), at("12"), runN)
	return f
}

func TestTimedTree(t *testing.T) {
	p := timedProfile().parse(t)
	loops := []model.Location{{File: module + "/a/a_test.go", Line: 10, EndLine: 14}}
	tr, err := p.TimedTree(loops)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Total != 130 {
		t.Errorf("timed total %d, want the 130 of the samples in the loop", tr.Total)
	}
	if got, want := shorts(tr, tr.Chain()), []string{"a.Work", "a.inner"}; !reflect.DeepEqual(got, want) {
		t.Errorf("chain %v, want %v", got, want)
	}

	outside := []model.Location{{File: module + "/a/a_test.go", Line: 20, EndLine: 25}}
	if tr, err := p.TimedTree(outside); err != nil || tr != nil {
		t.Errorf("TimedTree of a loop without samples = %v, %v; want nil", tr, err)
	}
}

// Without the loop, the heaviest path runs through the data generator,
// which is passed through.
func TestMeasuresPassesHelperDirs(t *testing.T) {
	tr, err := timedProfile().parse(t).Tree(CPU)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := shorts(tr, tr.Measures("BenchmarkX", module+"/a")), []string{"a.Encode"}; !reflect.DeepEqual(got, want) {
		t.Errorf("measures %v, want %v", got, want)
	}
}

// A recursive function is in the chain once, and the chain goes on below
// its recursive calls.
func TestMeasuresRecursion(t *testing.T) {
	const pkg = module + "/a"
	f := newFakeProfile("cpu", "nanoseconds")
	for _, name := range []string{"testing.(*B).runN", pkg + ".BenchmarkX", pkg + ".Optimize", pkg + ".prune", pkg + ".scan"} {
		f.fn(name, "", 1)
	}
	loc := func(name string) *profile.Location { return f.loc(name + ":1") }
	runN, bench, optimize, prune, scan := loc("testing.(*B).runN"), loc(pkg+".BenchmarkX"), loc(pkg+".Optimize"), loc(pkg+".prune"), loc(pkg+".scan")
	f.sample(80, scan, prune, prune, prune, optimize, bench, runN)
	f.sample(20, prune, prune, optimize, bench, runN)
	tr, err := f.parse(t).Tree(CPU)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := shorts(tr, tr.Measures("BenchmarkX", pkg)), []string{"a.Optimize", "a.prune", "a.scan"}; !reflect.DeepEqual(got, want) {
		t.Errorf("measures %v, want %v", got, want)
	}
}

func shorts(tr *Tree, chain []int) []string {
	var s []string
	for _, i := range chain {
		s = append(s, tr.Functions[i].Short)
	}
	return s
}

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
