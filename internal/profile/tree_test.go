package profile

import (
	"strconv"
	"strings"
	"testing"
)

// shape renders a tree as "name v/s" lines indented by depth.
func shape(tr *Tree) string {
	var b strings.Builder
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		name := "root"
		if n.F >= 0 {
			name = tr.Functions[n.F].Short
		}
		b.WriteString(strings.Repeat("  ", depth) + name + " " + itoa(n.V) + "/" + itoa(n.S))
		if n.BV != 0 || n.BS != 0 {
			b.WriteString(" base " + itoa(n.BV) + "/" + itoa(n.BS))
		}
		b.WriteString("\n")
		for _, c := range n.C {
			walk(c, depth+1)
		}
	}
	walk(tr.Root, 0)
	return b.String()
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func function(t *testing.T, tr *Tree, name string) Function {
	t.Helper()
	for _, f := range tr.Functions {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("no function %s", name)
	return Function{}
}

// callTree is a cpu profile with an inlined call and recursion:
//
//	tRunner -> Run -> inlined     10
//	tRunner -> Run -> walk -> walk 5
//	tRunner -> Run                 3
func callTree() *fakeProfile {
	f := newFakeProfile("cpu", "nanoseconds")
	f.fn("testing.tRunner", "testing/testing.go", 1)
	f.fn(module+"/a.Run", module+"/a/a.go", 3)
	f.fn(module+"/a.inlined", module+"/a/a.go", 20)
	f.fn(module+"/a.walk", module+"/a/a.go", 30)
	main := f.loc("testing.tRunner:5")
	inl := f.loc(module+"/a.inlined:21", module+"/a.Run:4")
	run := f.loc(module + "/a.Run:5")
	walkOuter := f.loc(module + "/a.walk:32")
	walkInner := f.loc(module + "/a.walk:31")
	runSelf := f.loc(module + "/a.Run:6")
	f.sample(10, inl, main)
	f.sample(5, walkInner, walkOuter, run, main)
	f.sample(3, runSelf, main)
	return f
}

func TestTreeInlinedAndRecursive(t *testing.T) {
	tr, err := callTree().parse(t).Tree(CPU)
	if err != nil {
		t.Fatal(err)
	}
	want := `root 18/0
  testing.tRunner 18/0
    a.Run 18/3
      a.inlined 10/10
      a.walk 5/0
        a.walk 5/5
`
	if got := shape(tr); got != want {
		t.Errorf("tree:\n%s\nwant:\n%s", got, want)
	}
	if tr.Total != 18 || tr.DurationNs != 2e9 || tr.SampleHz != 100 {
		t.Errorf("total %d, duration %d, hz %d", tr.Total, tr.DurationNs, tr.SampleHz)
	}
	for _, c := range []struct {
		name      string
		flat, cum int64
	}{
		{"testing.tRunner", 0, 18},
		{module + "/a.Run", 3, 18},
		{module + "/a.inlined", 10, 10},
		{module + "/a.walk", 5, 5},
	} {
		f := function(t, tr, c.name)
		if f.Flat != c.flat || f.Cum != c.cum {
			t.Errorf("%s: flat %d cum %d, want %d %d", c.name, f.Flat, f.Cum, c.flat, c.cum)
		}
	}
	if tr.Functions[0].Name != module+"/a.inlined" {
		t.Errorf("first function %s, want the largest flat", tr.Functions[0].Name)
	}
}

func TestDiff(t *testing.T) {
	head := callTree()
	base := newFakeProfile("cpu", "nanoseconds")
	base.fn("testing.tRunner", "testing/testing.go", 1)
	base.fn(module+"/a.Run", module+"/a/a.go", 3)
	base.fn(module+"/a.gone", module+"/a/a.go", 40)
	main := base.loc("testing.tRunner:5")
	base.sample(20, base.loc(module+"/a.gone:41"), base.loc(module+"/a.Run:7"), main)
	base.sample(4, base.loc(module+"/a.Run:6"), main)

	tr, err := Diff(head.parse(t), base.parse(t), CPU, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := `root 18/0 base 24/0
  testing.tRunner 18/0 base 24/0
    a.Run 18/3 base 24/4
      a.gone 0/0 base 20/20
      a.inlined 10/10
      a.walk 5/0
        a.walk 5/5
`
	if got := shape(tr); got != want {
		t.Errorf("tree:\n%s\nwant:\n%s", got, want)
	}
	if tr.Total != 18 || tr.BaseTotal != 24 {
		t.Errorf("totals %d %d", tr.Total, tr.BaseTotal)
	}
	run := function(t, tr, module+"/a.Run")
	if run.Flat != 3 || run.Cum != 18 || run.BaseFlat != 4 || run.BaseCum != 24 {
		t.Errorf("a.Run %+v", run)
	}
	if f := function(t, tr, module+"/a.gone"); f.Flat != 0 || f.BaseFlat != 20 {
		t.Errorf("a.gone %+v", f)
	}
}

func TestDiffScalesBase(t *testing.T) {
	// The head ran 3000 iterations, the base 1200: base values grow by 2.5.
	scale := BaseScale(CPU, 3000, 1200)
	if scale != 2.5 {
		t.Fatalf("scale %v, want 2.5", scale)
	}
	tr, err := Diff(callTree().parse(t), callTree().parse(t), CPU, scale)
	if err != nil {
		t.Fatal(err)
	}
	want := `root 18/0 base 45/0
  testing.tRunner 18/0 base 45/0
    a.Run 18/3 base 45/8
      a.inlined 10/10 base 25/25
      a.walk 5/0 base 13/0
        a.walk 5/5 base 13/13
`
	if got := shape(tr); got != want {
		t.Errorf("tree:\n%s\nwant:\n%s", got, want)
	}
	if tr.Total != 18 || tr.BaseTotal != 45 {
		t.Errorf("totals %d %d, want 18 45", tr.Total, tr.BaseTotal)
	}
	if run := function(t, tr, module+"/a.Run"); run.BaseFlat != 8 || run.BaseCum != 45 {
		t.Errorf("a.Run base flat %d cum %d, want 8 45", run.BaseFlat, run.BaseCum)
	}
}

func TestBaseScaleUnscaled(t *testing.T) {
	for _, c := range []struct {
		typ        SampleType
		head, base int64
	}{
		{InuseSpace, 3000, 1200},
		{CPU, 0, 1200},
		{AllocSpace, 3000, 0},
	} {
		if got := BaseScale(c.typ, c.head, c.base); got != 1 {
			t.Errorf("BaseScale(%s, %d, %d) = %v, want 1", c.typ, c.head, c.base, got)
		}
	}
	if got := BaseScale(AllocObjects, 100, 400); got != 0.25 {
		t.Errorf("alloc_objects scale %v, want 0.25", got)
	}
}
