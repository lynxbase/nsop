package profile

import (
	"path"
	"slices"
	"strings"

	"github.com/lynxbase/nsop/internal/model"
)

// maxMeasures bounds the chain of functions under test.
const maxMeasures = 4

// helperDirs are path elements of the benchmarked module whose functions,
// such as data generators, serve benchmarks rather than being measured by
// them.
var helperDirs = []string{"internal/benchdata", "testdata", "testutil", "benchutil"}

// Measures returns the functions under test of a benchmark as indexes into
// t.Functions, outermost first. parent is the Benchmark function
// ("BenchmarkPhrase"), pkgPath the import path of its package.
//
// The chain starts below the deepest frame of the Benchmark function or one
// of its closures on the heaviest path, and follows the heaviest child as
// Chain does. It is empty when the profile has no frame of the benchmark.
//
// The heaviest path below the Benchmark function often runs through setup
// code; TimedTree with the benchmark's loops avoids it.
func (t *Tree) Measures(parent, pkgPath string) []int {
	bench := make([]bool, len(t.Functions))
	for i, f := range t.Functions {
		bench[i] = isBenchFrame(f.Name, parent, pkgPath)
	}
	isBench := func(n *Node) bool { return n.F >= 0 && bench[n.F] }

	// weight is the value under the outermost benchmark frames of a subtree.
	weight := make(map[*Node]int64)
	var measure func(n *Node) int64
	measure = func(n *Node) int64 {
		var w int64
		for _, c := range n.C {
			w += measure(c)
		}
		if isBench(n) {
			w = n.V
		}
		weight[n] = w
		return w
	}
	if measure(t.Root) == 0 {
		return nil
	}

	n := t.Root
	for !isBench(n) {
		var next *Node
		for _, c := range n.C {
			if next == nil || weight[c] > weight[next] {
				next = c
			}
		}
		n = next
	}
	// Closures may be called through helpers: keep the deepest benchmark
	// frame on the heaviest path below the first one.
	for m := n; len(m.C) > 0; {
		m = m.C[0]
		if isBench(m) {
			n = m
		}
	}
	return t.chain(n)
}

// Chain returns the functions under test below the root of a tree from
// TimedTree, as Measures does.
func (t *Tree) Chain() []int {
	return t.chain(t.Root)
}

// chain follows the heaviest child from n while it is a repo function
// holding at least half of its parent's value. Functions declared in
// _test.go files, such as helpers that run the loop, and functions under a
// path element internal/benchdata, testdata, testutil or benchutil
// (helperDirs), such as data generators, are passed through but never part
// of the chain. So is a function the chain holds already, which a recursive
// call repeats.
func (t *Tree) chain(n *Node) []int {
	var chain []int
	for len(chain) < maxMeasures && len(n.C) > 0 {
		c := n.C[0]
		f := &t.Functions[c.F]
		if f.Origin != OriginRepo || 2*c.V < n.V {
			break
		}
		if !strings.HasSuffix(f.File, "_test.go") && !inHelperDir(f.File) && !slices.Contains(chain, c.F) {
			chain = append(chain, c.F)
		}
		n = c
	}
	return chain
}

func inHelperDir(file string) bool {
	dir := "/" + path.Dir(file) + "/"
	for _, d := range helperDirs {
		if strings.Contains(dir, "/"+d+"/") {
			return true
		}
	}
	return false
}

// isBenchFrame reports whether name is the Benchmark function parent of the
// package or one of its closures, in the package or its external test
// package.
func isBenchFrame(name, parent, pkgPath string) bool {
	for _, p := range []string{pkgPath, pkgPath + "_test"} {
		rest, ok := strings.CutPrefix(name, p+"."+parent)
		if ok && (rest == "" || rest[0] == '.') {
			return true
		}
	}
	return false
}

// TimedTree aggregates the cpu samples that run inside loops, the line
// ranges of a benchmark's timed loops from bench.TimedLoops. Each sample
// counts with the frames below its innermost frame at a line of loops, so
// the root's children are the calls the loops make. It returns nil when no
// sample has such a frame.
func (p *Profile) TimedTree(loops []model.Location) (*Tree, error) {
	idx, err := p.mustValueIndex(CPU)
	if err != nil {
		return nil, err
	}
	inLoop := func(fr frame) bool {
		for _, l := range loops {
			if fr.file == l.File && fr.line >= l.Line && fr.line <= l.EndLine {
				return true
			}
		}
		return false
	}
	b := newBuilder(p.module)
	b.add(p, idx, false, func(frames []frame) ([]frame, bool) {
		for i := len(frames) - 1; i >= 0; i-- {
			if inLoop(frames[i]) {
				return frames[i+1:], true
			}
		}
		return nil, false
	})
	if b.root.V == 0 {
		return nil, nil
	}
	return b.finish(p, CPU), nil
}
