package search

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Filter is one key:value token of a query.
type Filter struct {
	Key   string // repo, pkg, func, is, in, suite or re
	Value string
}

// Query is a parsed search query.
type Query struct {
	// Terms are the plain words as typed, in query order.
	Terms []string
	// Filters are in query order. The value of re:"..." is given without
	// its quotes.
	Filters []Filter
	// Error describes the first filter that cannot be applied; empty when
	// there is none. A query with an error matches nothing.
	Error string

	words []word
	pkgs  []word
	funcs []word
	is    []Change
	res   []*regexp.Regexp
	suite bool
}

var filterKeys = map[string]bool{"repo": true, "pkg": true, "func": true, "is": true, "in": true, "suite": true, "re": true}

// Parse splits a query into words and filters. A token key:value is a filter
// when key is repo, pkg, func, is, in, suite or re and value is not empty;
// any other token is a word. re:"..." takes everything up to the closing
// quote, spaces included.
func Parse(s string) Query {
	q := Query{Terms: []string{}, Filters: []Filter{}}
	for _, tok := range tokens(s) {
		key, value, _ := strings.Cut(tok, ":")
		if key == "re" && strings.HasPrefix(value, `"`) {
			value = strings.TrimSuffix(value[1:], `"`)
		}
		if !filterKeys[key] || value == "" {
			q.Terms = append(q.Terms, tok)
			if w, ok := newWord(tok); ok {
				q.words = append(q.words, w)
			}
			continue
		}
		q.Filters = append(q.Filters, Filter{Key: key, Value: value})
		switch key {
		case "pkg":
			if w, ok := newWord(value); ok {
				q.pkgs = append(q.pkgs, w)
			}
		case "func":
			if w, ok := newWord(value); ok {
				q.funcs = append(q.funcs, w)
			}
		case "is":
			switch value {
			case "slower":
				q.is = append(q.is, ChangeSlower)
			case "faster":
				q.is = append(q.is, ChangeFaster)
			default:
				q.fail(fmt.Sprintf("is:%s: want is:slower or is:faster", value))
			}
		case "suite":
			q.suite = true
		case "re":
			re, err := regexp.Compile(value)
			if err != nil {
				q.fail(fmt.Sprintf("re:%s: %v", value, err))
				continue
			}
			q.res = append(q.res, re)
		}
	}
	return q
}

func (q *Query) fail(msg string) {
	if q.Error == "" {
		q.Error = msg
	}
}

func tokens(s string) []string {
	var toks []string
	for {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		if s == "" {
			return toks
		}
		n := strings.IndexFunc(s, unicode.IsSpace)
		if strings.HasPrefix(s, `re:"`) {
			n = -1
			if i := strings.IndexByte(s[len(`re:"`):], '"'); i >= 0 {
				n = len(`re:"`) + i + 1
			}
		}
		if n < 0 {
			n = len(s)
		}
		toks = append(toks, s[:n])
		s = s[n:]
	}
}

// word is a query word prepared for matching: lower-cased and split into
// segments at the characters that separate parts of a name.
type word struct {
	// text holds the segments joined, without separators.
	text string
	nseg int
	// segs are the segments of text; heads are their first two runes, or
	// the whole segment when it is shorter. Set when nseg > 1.
	segs, heads []string
	// segEnd[k] is the end of the segment that holds byte k of text.
	segEnd []int
	// runeAt[k] counts the runes of text before byte k; len(text)+1 entries.
	runeAt []int
	// need has the firstBit of every segment.
	need uint64
	// head is the first two runes of a one-segment word of three runes or
	// more: the shortest first piece when the word is cut into pieces.
	head string
	// hash is the lower-cased word when it can be a commit hash prefix.
	hash string
}

// newWord prepares s for matching. It reports false when s holds no letter or
// digit.
func newWord(s string) (word, bool) {
	var w word
	var b strings.Builder
	var ends []int
	inSeg := false
	for _, r := range s {
		if class(r) == sepClass {
			if inSeg {
				ends = append(ends, b.Len())
				inSeg = false
			}
			continue
		}
		if !inSeg {
			w.need |= firstBit(string(unicode.ToLower(r)))
			inSeg = true
		}
		b.WriteRune(unicode.ToLower(r))
	}
	if inSeg {
		ends = append(ends, b.Len())
	}
	if len(ends) == 0 {
		return w, false
	}
	w.text = b.String()
	w.nseg = len(ends)
	w.segEnd = make([]int, len(w.text))
	start := 0
	for _, e := range ends {
		for k := start; k < e; k++ {
			w.segEnd[k] = e
		}
		start = e
	}
	w.runeAt = make([]int, len(w.text)+1)
	n := 0
	for k := range len(w.text) {
		if utf8.RuneStart(w.text[k]) {
			n++
		}
		w.runeAt[k+1] = n
	}
	if w.nseg == 1 && n >= 3 {
		w.head = firstRunes(w.text, 2)
	}
	if w.nseg > 1 {
		start := 0
		for _, e := range ends {
			w.segs = append(w.segs, w.text[start:e])
			w.heads = append(w.heads, firstRunes(w.text[start:e], 2))
			start = e
		}
	}
	if lower := strings.ToLower(s); len(lower) >= 4 && strings.Trim(lower, "0123456789abcdef") == "" {
		w.hash = lower
	}
	return w, true
}

func firstRunes(s string, n int) string {
	i := 0
	for range n {
		if i == len(s) {
			break
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s[:i]
}

// segStart reports whether byte k of text starts a segment.
func (w *word) segStart(k int) bool {
	return k == 0 || w.segEnd[k-1] == k
}
