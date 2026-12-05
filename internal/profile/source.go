package profile

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
)

// ErrNoFunction is returned by Source for a function the profile does not
// hold.
var ErrNoFunction = errors.New("function not in profile")

// contextLines is how many lines past the last sampled line a listing shows
// when the end of the function is not known.
const contextLines = 5

// Listing is the per-line source of one function.
type Listing struct {
	// Function has the function's own flat and cum; Function.File is the
	// file the lines come from.
	Function Function
	Lines    []Line
}

// Line is one source line with the samples spent on it. Its JSON is a line
// of the API's ProfileSourceResponse.
type Line struct {
	N    int    `json:"n"`
	Flat int64  `json:"flat"`
	Cum  int64  `json:"cum"`
	Text string `json:"text"`
}

// Source lists the lines of function name with their flat and cum values of
// type t, as go tool pprof -list does. A line's cum counts a sample once.
// The lines run from the function's start line to the end of its
// declaration, or a few lines past the last sampled line when the file does
// not parse. source reads a file by source path.
func (p *Profile) Source(t SampleType, name string, source func(path string) ([]byte, error)) (*Listing, error) {
	idx, err := p.mustValueIndex(t)
	if err != nil {
		return nil, err
	}
	fn := Function{Name: name}
	found := false
	for _, f := range p.p.Function {
		if f.Name == name {
			fn.File, fn.Line, found = f.Filename, int(f.StartLine), true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrNoFunction, name)
	}
	fn.Symbol = SplitSymbol(name, fn.File, p.module)

	flat := make(map[int]int64)
	cum := make(map[int]int64)
	var seen []int
	for _, s := range p.p.Sample {
		v := s.Value[idx]
		if v == 0 {
			continue
		}
		frames := stack(s)
		seen = seen[:0]
		for i, fr := range frames {
			if fr.name != name || fr.file != fn.File {
				continue
			}
			if i == len(frames)-1 {
				flat[fr.line] += v
				fn.Flat += v
			}
			if len(seen) == 0 {
				fn.Cum += v
			}
			if !slices.Contains(seen, fr.line) {
				seen = append(seen, fr.line)
				cum[fr.line] += v
			}
		}
	}

	src, err := source(fn.File)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", fn.File, err)
	}
	text := strings.Split(strings.TrimSuffix(string(src), "\n"), "\n")

	first, last := 0, 0
	for n := range cum {
		if first == 0 || n < first {
			first = n
		}
		last = max(last, n)
	}
	start := fn.Line
	if start <= 0 || (first > 0 && first < start) {
		start = max(first, 1)
	}
	end := funcEnd(src, fn.Line, last)
	if end == 0 {
		end = max(last, start) + contextLines
	}
	end = min(max(end, last), len(text))
	if start > end {
		return nil, fmt.Errorf("%s: line %d is past the end of %s", name, start, fn.File)
	}

	l := &Listing{Function: fn, Lines: make([]Line, 0, end-start+1)}
	for n := start; n <= end; n++ {
		l.Lines = append(l.Lines, Line{N: n, Flat: flat[n], Cum: cum[n], Text: text[n-1]})
	}
	return l, nil
}

// funcEnd returns the last line of the function declaration or literal that
// starts at line start and covers line last; with none covering last, the
// longest one starting there. It returns 0 when src does not parse or no
// function starts at start.
func funcEnd(src []byte, start, last int) int {
	if start <= 0 {
		return 0
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return 0
	}
	cover, longest := 0, 0
	ast.Inspect(f, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
		default:
			return true
		}
		if fset.Position(n.Pos()).Line != start {
			return true
		}
		end := fset.Position(n.End()).Line
		if end >= last && (cover == 0 || end < cover) {
			cover = end
		}
		longest = max(longest, end)
		return true
	})
	if cover > 0 {
		return cover
	}
	return longest
}
