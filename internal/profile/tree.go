package profile

import (
	"cmp"
	"math"
	"slices"
)

// Tree is a profile aggregated by function: the call tree of the flame graph
// and the function table. A tree from Diff carries the base profile's values
// as well.
type Tree struct {
	Type SampleType
	// Total is the sum of all samples, in Type.Unit(). BaseTotal is the
	// same for the base profile of a diff.
	Total     int64
	BaseTotal int64
	// DurationNs is the wall time the profile covers; 0 when the file does
	// not say.
	DurationNs int64
	// SampleHz is the sampling rate of a cpu profile; 0 for other types.
	SampleHz int
	// Functions are sorted by flat value, largest first; in a diff by the
	// larger of Flat and BaseFlat.
	Functions []Function
	Root      *Node
}

// Function is one row of the function table.
type Function struct {
	// Name is the full symbol,
	// "github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter.(*phrase).span".
	Name string
	Symbol
	// File and Line are where the function starts; empty and 0 when the
	// profile does not say.
	File string
	Line int
	// Flat counts samples where the function is the leaf. Cum counts
	// samples that hold the function, once per sample under recursion.
	Flat, Cum         int64
	BaseFlat, BaseCum int64
}

// Node is a function under one chain of callers. Its JSON is the
// FlameNode of the API.
type Node struct {
	F  int     `json:"f"` // index into Tree.Functions; -1 for the root
	V  int64   `json:"v"` // value with children
	S  int64   `json:"s"` // value of the node alone
	BV int64   `json:"bv,omitempty"`
	BS int64   `json:"bs,omitempty"`
	C  []*Node `json:"c,omitempty"` // sorted by max(V, BV), largest first
}

// Tree aggregates the profile's samples of type t.
func (p *Profile) Tree(t SampleType) (*Tree, error) {
	idx, err := p.mustValueIndex(t)
	if err != nil {
		return nil, err
	}
	b := newBuilder(p.module)
	b.add(p, idx, false, nil)
	return b.finish(p, t), nil
}

// BaseScale is the factor Diff multiplies the base profile's values by so
// that both sides stand for the same number of benchmark iterations:
// headIters / baseIters, where the iterations of a run are the sum of b.N
// over its samples of the benchmark. It is 1 when either count is not
// positive, and for inuse_space, which is the heap live at one moment and
// does not grow with the iterations.
func BaseScale(t SampleType, headIters, baseIters int64) float64 {
	if t == InuseSpace || headIters <= 0 || baseIters <= 0 {
		return 1
	}
	return float64(headIters) / float64(baseIters)
}

// Diff merges two profiles of the same type into one tree. Values of head
// fill V, S, Flat and Cum; values of base, multiplied by baseScale and
// rounded, fill BV, BS, BaseFlat and BaseCum and BaseTotal. A node or
// function one side lacks has 0 there.
func Diff(head, base *Profile, t SampleType, baseScale float64) (*Tree, error) {
	hidx, err := head.mustValueIndex(t)
	if err != nil {
		return nil, err
	}
	bidx, err := base.mustValueIndex(t)
	if err != nil {
		return nil, err
	}
	b := newBuilder(head.module)
	b.add(head, hidx, false, nil)
	b.add(base, bidx, true, nil)
	if baseScale != 1 {
		b.scaleBase(baseScale)
	}
	tree := b.finish(head, t)
	tree.BaseTotal = b.root.BV
	return tree, nil
}

// scaleBase multiplies every base value by f. It runs before finish, which
// sorts by the larger of the head and base values.
func (b *builder) scaleBase(f float64) {
	scale := func(v int64) int64 { return int64(math.Round(float64(v) * f)) }
	for i := range b.funcs {
		fn := &b.funcs[i]
		fn.BaseFlat, fn.BaseCum = scale(fn.BaseFlat), scale(fn.BaseCum)
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		n.BV, n.BS = scale(n.BV), scale(n.BS)
		for _, c := range n.C {
			walk(c)
		}
	}
	walk(b.root)
}

type childKey struct {
	parent *Node
	f      int
}

type builder struct {
	module string
	funcs  []Function
	byName map[string]int
	root   *Node
	kids   map[childKey]*Node
	// seen holds, per function, the last sample that counted it in Cum.
	seen  []int
	stamp int
}

func newBuilder(module string) *builder {
	return &builder{
		module: module,
		byName: make(map[string]int),
		root:   &Node{F: -1},
		kids:   make(map[childKey]*Node),
	}
}

func (b *builder) function(fr frame) int {
	if i, ok := b.byName[fr.name]; ok {
		return i
	}
	i := len(b.funcs)
	b.funcs = append(b.funcs, Function{
		Name:   fr.name,
		Symbol: SplitSymbol(fr.name, fr.file, b.module),
		File:   fr.file,
		Line:   fr.startLine,
	})
	b.byName[fr.name] = i
	b.seen = append(b.seen, 0)
	return i
}

func (b *builder) child(parent *Node, f int) *Node {
	k := childKey{parent, f}
	n, ok := b.kids[k]
	if !ok {
		n = &Node{F: f}
		b.kids[k] = n
		parent.C = append(parent.C, n)
	}
	return n
}

// add aggregates the samples of p's value idx into the head or base values.
// cut, when not nil, chooses the frames a sample counts with, or drops the
// sample.
func (b *builder) add(p *Profile, idx int, base bool, cut func([]frame) ([]frame, bool)) {
	addTo := func(n *Node, v, s int64) {
		if base {
			n.BV += v
			n.BS += s
		} else {
			n.V += v
			n.S += s
		}
	}
	for _, s := range p.p.Sample {
		v := s.Value[idx]
		if v == 0 {
			continue
		}
		frames := stack(s)
		if cut != nil {
			var ok bool
			if frames, ok = cut(frames); !ok {
				continue
			}
		}
		if len(frames) == 0 {
			addTo(b.root, v, v)
			continue
		}
		addTo(b.root, v, 0)
		b.stamp++
		n := b.root
		for i, fr := range frames {
			f := b.function(fr)
			n = b.child(n, f)
			fn := &b.funcs[f]
			var self int64
			if i == len(frames)-1 {
				self = v
				if base {
					fn.BaseFlat += v
				} else {
					fn.Flat += v
				}
			}
			addTo(n, v, self)
			if b.seen[f] != b.stamp {
				b.seen[f] = b.stamp
				if base {
					fn.BaseCum += v
				} else {
					fn.Cum += v
				}
			}
		}
	}
}

// finish sorts functions and children and fills the header from p.
func (b *builder) finish(p *Profile, t SampleType) *Tree {
	order := make([]int, len(b.funcs))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		fi, fj := &b.funcs[i], &b.funcs[j]
		return cmp.Or(
			cmp.Compare(max(fj.Flat, fj.BaseFlat), max(fi.Flat, fi.BaseFlat)),
			cmp.Compare(max(fj.Cum, fj.BaseCum), max(fi.Cum, fi.BaseCum)),
			cmp.Compare(fi.Name, fj.Name),
		)
	})
	pos := make([]int, len(order))
	funcs := make([]Function, len(order))
	for newIdx, oldIdx := range order {
		pos[oldIdx] = newIdx
		funcs[newIdx] = b.funcs[oldIdx]
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.C {
			c.F = pos[c.F]
			walk(c)
		}
		slices.SortFunc(n.C, func(x, y *Node) int {
			return cmp.Or(cmp.Compare(max(y.V, y.BV), max(x.V, x.BV)), cmp.Compare(x.F, y.F))
		})
	}
	walk(b.root)

	tree := &Tree{
		Type:       t,
		Total:      b.root.V,
		DurationNs: p.p.DurationNanos,
		Functions:  funcs,
		Root:       b.root,
	}
	if t == CPU && p.p.Period > 0 {
		tree.SampleHz = int(math.Round(1e9 / float64(p.p.Period)))
	}
	return tree
}
