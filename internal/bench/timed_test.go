package bench

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
)

const timedA = `package a

import (
	"fmt"
	"testing"
)

func BenchmarkPlain(b *testing.B) {
	setup()
	for i := 0; i < b.N; i++ { // plain
		work()
	} // plain end
}

func BenchmarkTimer(b *testing.B) {
	for b.Loop() { // timer
		b.StopTimer() // stop
		prepare()
		b.StartTimer() // start
		work()
	} // timer end
}

func BenchmarkCases(b *testing.B) {
	b.Run("one case", func(b *testing.B) {
		for range b.N { // case
			work()
		} // case end
	})
	for _, n := range []int{1, 2} {
		b.Run(fmt.Sprintf("n=%d/parallel", n), func(b *testing.B) {
			b.RunParallel(func(pb *testing.PB) { // parallel
				for pb.Next() {
					work()
				}
			}) // parallel end
		})
	}
}

func BenchmarkHelper(b *testing.B) {
	for _, name := range names {
		run(b, name)
	}
}
`

const timedB = `package a

import "testing"

func run(b *testing.B, name string) {
	b.Run(name, func(b *testing.B) {
		b.Run("query", func(b *testing.B) { timed(b) })
	})
}

func timed(b *testing.B) {
	setup()
	for b.Loop() { // helper
		work()
	} // helper end
}
`

func TestTimedLoops(t *testing.T) {
	files := map[string][]byte{"m/a/a_test.go": []byte(timedA), "m/a/b_test.go": []byte(timedB)}
	at := func(file, from, to string) model.Location {
		src := string(files[file])
		return model.Location{File: file, Line: lineOf(t, src, from), EndLine: lineOf(t, src, to)}
	}
	plain := at("m/a/a_test.go", "// plain", "// plain end")
	stopped := at("m/a/a_test.go", "// timer", "// stop")
	started := at("m/a/a_test.go", "// start", "// timer end")
	oneCase := at("m/a/a_test.go", "// case", "// case end")
	parallel := at("m/a/a_test.go", "// parallel", "// parallel end")
	helper := at("m/a/b_test.go", "// helper", "// helper end")

	for _, tc := range []struct {
		parent, sub string
		want        []model.Location
	}{
		{"BenchmarkPlain", "", []model.Location{plain}},
		{"BenchmarkTimer", "", []model.Location{stopped, started}},
		{"BenchmarkCases", "one_case", []model.Location{oneCase}},
		{"BenchmarkCases", "n=2/parallel", []model.Location{parallel}},
		// A case no b.Run can name gets every loop.
		{"BenchmarkCases", "other", []model.Location{oneCase, parallel}},
		{"BenchmarkHelper", "first/query", []model.Location{helper}},
	} {
		got, err := TimedLoops(files, tc.parent, tc.sub)
		if err != nil {
			t.Fatalf("TimedLoops(%s, %q): %v", tc.parent, tc.sub, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("TimedLoops(%s, %q) = %v, want %v", tc.parent, tc.sub, got, tc.want)
		}
	}
	if _, err := TimedLoops(files, "BenchmarkMissing", ""); err == nil {
		t.Error("TimedLoops of a missing function: no error")
	}
}

func lineOf(t *testing.T, src, marker string) int {
	t.Helper()
	for i, l := range strings.Split(src, "\n") {
		if strings.HasSuffix(l, marker) {
			return i + 1
		}
	}
	t.Fatalf("no line ends with %q", marker)
	return 0
}
