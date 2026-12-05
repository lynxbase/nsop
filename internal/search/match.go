package search

import (
	"math"
	"slices"
	"unicode/utf16"
	"unicode/utf8"
)

// How a word matched a field, best first.
const (
	kindWhole  = iota // every segment equals a part
	kindPrefix        // every segment starts a part
	kindPieces        // a segment is cut into pieces that start parts in order
)

// span is a matched byte range of field.text.
type span struct{ start, end int }

// matcher holds the scratch space of one search. It is not safe for
// concurrent use.
type matcher struct {
	cur, next []int
	from      []int
	spans     []span
}

// match reports whether w matches f and how. The segments of w match parts of
// f in order; skips counts the parts left out between the first and the last
// matched part. With rec set, the matched ranges are appended to m.spans.
func (m *matcher) match(f *field, w *word, rec bool) (kind, skips int, ok bool) {
	if f.mask&w.need != w.need {
		return 0, 0, false
	}
	if w.nseg == 1 {
		if j, whole := f.find(w.text); j >= 0 {
			if rec {
				m.addSpan(f, j, len(w.text))
			}
			if whole {
				return kindWhole, 0, true
			}
			return kindPrefix, 0, true
		}
		if w.head == "" || !f.hasPartWithPrefix(w.head) {
			return 0, 0, false
		}
		skips, ok = m.pieces(f, w, kindPieces, rec)
		return kindPieces, skips, ok
	}
	// Every segment starts with a piece of two runes or with the whole
	// segment, and is one piece unless the kind is kindPieces.
	first := kindWhole
	for i, s := range w.segs {
		if !f.hasPartWithPrefix(w.heads[i]) {
			return 0, 0, false
		}
		if j, whole := f.find(s); j < 0 {
			first = kindPieces
		} else if !whole {
			first = max(first, kindPrefix)
		}
	}
	for kind = first; kind <= kindPieces; kind++ {
		if skips, ok = m.pieces(f, w, kind, rec); ok {
			return kind, skips, true
		}
	}
	return 0, 0, false
}

const unreachable = math.MaxInt32

// pieces finds the way to cover w with pieces that each start a part, in
// order, that skips the fewest parts. With kindWhole and kindPrefix every
// segment is one piece that equals or starts a part. With kindPieces a segment
// may be cut, and every piece but the last of its segment has two runes or
// more.
//
// The search walks the parts once. cur[k] is the fewest skips that cover the
// first k bytes of w.text with the parts walked so far; a part that is not
// used while w is partly covered costs one skip.
func (m *matcher) pieces(f *field, w *word, kind int, rec bool) (int, bool) {
	K := len(w.text)
	m.cur = resize(m.cur, K+1)
	m.next = resize(m.next, K+1)
	cur, next := m.cur, m.next
	for k := range cur {
		cur[k] = unreachable
	}
	cur[0] = 0
	// from[j*(K+1)+e] is where the piece on part j that ends at e starts, or
	// -1 when part j is not used to reach e.
	var from []int
	if rec {
		m.from = resize(m.from, len(f.parts)*(K+1))
		from = m.from
	}
	for j := range f.parts {
		p := f.parts[j].lower
		for k, v := range cur {
			if v != unreachable && k > 0 && k < K {
				v++
			}
			next[k] = v
			if rec {
				from[j*(K+1)+k] = -1
			}
		}
		for k := range K {
			v := cur[k]
			if v == unreachable || (kind != kindPieces && !w.segStart(k)) {
				continue
			}
			end := w.segEnd[k]
			n := lcp(w.text[k:end], p)
			for e := k + 1; e <= k+n; e++ {
				switch kind {
				case kindWhole:
					if e != end || len(p) != n {
						continue
					}
				case kindPrefix:
					if e != end {
						continue
					}
				default:
					if e < K && !utf8.RuneStart(w.text[e]) {
						continue
					}
					if e != end && w.runeAt[e]-w.runeAt[k] < 2 {
						continue
					}
				}
				if v < next[e] {
					next[e] = v
					if rec {
						from[j*(K+1)+e] = k
					}
				}
			}
		}
		cur, next = next, cur
	}
	if cur[K] == unreachable {
		return 0, false
	}
	if rec {
		e := K
		for j := len(f.parts) - 1; e > 0; j-- {
			if k := from[j*(K+1)+e]; k >= 0 {
				m.addSpan(f, j, e-k)
				e = k
			}
		}
	}
	return cur[K], true
}

func lcp(a, b string) int {
	n := min(len(a), len(b))
	for i := range n {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

func resize(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}

// addSpan records the first n bytes of the lower-cased part j as a range of
// f.text.
func (m *matcher) addSpan(f *field, j, n int) {
	p := f.parts[j]
	end := p.start
	for range utf8.RuneCountInString(p.lower[:n]) {
		_, size := utf8.DecodeRuneInString(f.text[end:])
		end += size
	}
	m.spans = append(m.spans, span{p.start, end})
}

// Range is a matched part of a displayed string, [start, end) in UTF-16 code
// units.
type Range [2]int

// ranges returns the spans recorded in m.spans, sorted and merged, in UTF-16
// units of s.
func (m *matcher) ranges(s string) []Range {
	spans := m.spans
	slices.SortFunc(spans, func(a, b span) int { return a.start - b.start })
	merged := spans[:0]
	for _, sp := range spans {
		if n := len(merged); n > 0 && sp.start <= merged[n-1].end {
			merged[n-1].end = max(merged[n-1].end, sp.end)
			continue
		}
		merged = append(merged, sp)
	}
	out := make([]Range, 0, len(merged))
	i, u := 0, 0
	advance := func(to int) {
		for i < to {
			r, size := utf8.DecodeRuneInString(s[i:])
			u += utf16.RuneLen(r) // invalid bytes decode to U+FFFD, one unit
			i += size
		}
	}
	for _, sp := range merged {
		advance(sp.start)
		start := u
		advance(sp.end)
		out = append(out, Range{start, u})
	}
	return out
}
