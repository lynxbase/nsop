package profile

import "strings"

// maxMeasures bounds the chain of functions under test.
const maxMeasures = 4

// Measures returns the functions under test of a benchmark as indexes into
// t.Functions, outermost first. parent is the Benchmark function
// ("BenchmarkPhrase"), pkgPath the import path of its package.
//
// The chain starts below the deepest frame of the Benchmark function or one
// of its closures on the heaviest path, and follows the heaviest child while
// it is a repo function holding at least half of its parent's value.
// Functions declared in _test.go files, such as helpers that run the loop,
// are passed through but never part of the chain. It is empty when the
// profile has no frame of the benchmark.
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

	var chain []int
	for len(chain) < maxMeasures && len(n.C) > 0 {
		c := n.C[0]
		f := &t.Functions[c.F]
		if f.Origin != OriginRepo || 2*c.V < n.V {
			break
		}
		if !strings.HasSuffix(f.File, "_test.go") {
			chain = append(chain, c.F)
		}
		n = c
	}
	return chain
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
