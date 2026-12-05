package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// A field is one searchable string of a document, split into parts.
type field struct {
	text  string
	parts []part
	// mask has the firstBit of every part, so that a word whose segments
	// start with a character no part starts with is rejected at once.
	mask uint64
}

type part struct {
	start, end int // byte offsets in field.text
	// lower is the part with every rune lower-cased. It has as many runes
	// as text[start:end], but not always as many bytes.
	lower string
}

const (
	sepClass   = iota
	lowerClass // lower-case and uncased letters
	upperClass
	digitClass
)

func class(r rune) int {
	switch {
	case unicode.IsDigit(r):
		return digitClass
	case unicode.IsUpper(r):
		return upperClass
	case unicode.IsLetter(r):
		return lowerClass
	}
	return sepClass
}

// newField splits s into parts: runs of letters and digits, cut where a lower
// case letter is followed by an upper case one (HashSet: Hash, Set), before
// the last of several upper case letters followed by a lower case one
// (JSONParse: JSON, Parse), and between letters and digits (Set128: Set, 128).
// Every other character separates parts.
func newField(s string) field {
	return split(s, false)
}

// newSymbolField splits a Go symbol like newField, leaving out type arguments:
// a generic function is "pkg.Map[go.shape.int]" in a profile and
// "pkg.Map[...]" where it is only declared, and both have the parts pkg, Map.
func newSymbolField(s string) field {
	return split(s, true)
}

func split(s string, skipTypeArgs bool) field {
	f := field{text: s}
	var lower strings.Builder
	lower.Grow(len(s))
	type bounds struct{ start, end, lstart, lend int }
	var spans []bounds
	open := false
	closePart := func(i int) {
		if open {
			spans[len(spans)-1].end = i
			spans[len(spans)-1].lend = lower.Len()
			open = false
		}
	}
	prev := sepClass
	depth := 0 // of square brackets, when skipping type arguments
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		c := class(r)
		if skipTypeArgs {
			switch {
			case r == '[':
				depth++
			case r == ']' && depth > 0:
				depth--
			case depth > 0:
				c = sepClass
			}
		}
		if c == sepClass || (prev != sepClass && cut(prev, c, s[i+n:])) {
			closePart(i)
		}
		if c != sepClass {
			if !open {
				spans = append(spans, bounds{start: i, lstart: lower.Len()})
				open = true
			}
			lower.WriteRune(unicode.ToLower(r))
		}
		prev = c
		i += n
	}
	closePart(len(s))

	all := lower.String()
	f.parts = make([]part, len(spans))
	for i, b := range spans {
		p := part{start: b.start, end: b.end, lower: all[b.lstart:b.lend]}
		f.parts[i] = p
		f.mask |= firstBit(p.lower)
	}
	return f
}

// cut reports whether a part ends between a rune of class prev and the next
// rune of class c, followed by rest.
func cut(prev, c int, rest string) bool {
	switch {
	case (prev == digitClass) != (c == digitClass):
		return true
	case prev == lowerClass && c == upperClass:
		return true
	case prev == upperClass && c == upperClass:
		r, _ := utf8.DecodeRuneInString(rest)
		return rest != "" && class(r) == lowerClass
	}
	return false
}

// firstBit maps the first byte of a lower-cased part or segment to one of 37
// bits: a to z, 0 to 9, and one bit for every non-ASCII start.
func firstBit(s string) uint64 {
	switch b := s[0]; {
	case 'a' <= b && b <= 'z':
		return 1 << (b - 'a')
	case '0' <= b && b <= '9':
		return 1 << (26 + b - '0')
	}
	return 1 << 36
}

// find returns the first part that equals s, or else the first part that
// starts with s, or -1.
func (f *field) find(s string) (j int, whole bool) {
	j = -1
	for i := range f.parts {
		p := f.parts[i].lower
		if strings.HasPrefix(p, s) {
			if len(p) == len(s) {
				return i, true
			}
			if j < 0 {
				j = i
			}
		}
	}
	return j, false
}

func (f *field) hasPartWithPrefix(s string) bool {
	for i := range f.parts {
		if strings.HasPrefix(f.parts[i].lower, s) {
			return true
		}
	}
	return false
}

// occurrences counts the parts that equal a one-segment word.
func (f *field) occurrences(words []word) int {
	n := 0
	for i := range f.parts {
		for j := range words {
			if words[j].nseg == 1 && f.parts[i].lower == words[j].text {
				n++
				break
			}
		}
	}
	return n
}
