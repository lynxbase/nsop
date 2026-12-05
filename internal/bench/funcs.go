package bench

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lynxbase/nsop/internal/model"
)

// Func is a Benchmark function declared in a test file.
type Func struct {
	Name string // "BenchmarkPhrase"
	// Loc spans the declaration from the func keyword to the closing brace.
	Loc model.Location
}

// Funcs returns the top-level functions of the Go file src that go test
// runs as benchmarks: func BenchmarkXxx(b *testing.B). file is the source
// path recorded in each Location.
func Funcs(file string, src []byte) ([]Func, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	testing := testingName(f)
	if testing == "" {
		return nil, nil
	}
	var out []Func
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !isBenchmarkName(fn.Name.Name) || !takesB(fn.Type, testing) {
			continue
		}
		out = append(out, Func{
			Name: fn.Name.Name,
			Loc: model.Location{
				File:    file,
				Line:    fset.Position(fn.Pos()).Line,
				EndLine: fset.Position(fn.End()).Line,
			},
		})
	}
	return out, nil
}

// isBenchmarkName follows go test: "Benchmark" alone, or followed by a
// character that is not a lower-case letter.
func isBenchmarkName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Benchmark")
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLower(r)
}

// testingName returns the name the file imports "testing" under, or "" when
// it does not import it.
func testingName(f *ast.File) string {
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p != "testing" {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return "testing"
	}
	return ""
}

// takesB reports whether ft is func(*testing.B) with no results.
func takesB(ft *ast.FuncType, testing string) bool {
	if ft.TypeParams != nil || ft.Results != nil || len(ft.Params.List) != 1 || len(ft.Params.List[0].Names) > 1 {
		return false
	}
	star, ok := ft.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "B" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == testing
}
