package bench

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

// Shape is how a Benchmark function is written, as the Benchmark page shows
// it.
type Shape struct {
	// Loop lists the loop form and the testing.B calls the function makes,
	// in source order, each once: "for b.Loop()", "for i := 0; i < b.N; i++",
	// "for range b.N", "b.RunParallel", "b.SetBytes", "b.ReportAllocs",
	// "b.ResetTimer", "b.ReportMetric(values)". Closures inside the function,
	// such as the body of b.Run, count as part of it.
	Loop []string
	// CaseLine is the first line of the function holding a string literal
	// that names the sub-benchmark; 0 when there is none or no sub-benchmark
	// was asked for.
	CaseLine int
}

// Inspect describes Benchmark function parent in the Go file src. sub is the
// sub-benchmark path below parent ("phrase/n=3"), or empty. CaseLine looks for
// the last element of sub as a string literal, also with go test's
// underscores read as spaces.
func Inspect(src []byte, parent, sub string) (Shape, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return Shape{}, fmt.Errorf("parse: %w", err)
	}
	testing := testingName(f)
	var fn *ast.FuncDecl
	for _, d := range f.Decls {
		if d, ok := d.(*ast.FuncDecl); ok && d.Recv == nil && d.Name.Name == parent {
			fn = d
			break
		}
	}
	if fn == nil || fn.Body == nil {
		return Shape{}, fmt.Errorf("no function %s", parent)
	}

	// bs holds the names of *testing.B parameters of the function and its
	// closures; calls are recognised on them only.
	bs := map[string]bool{}
	addParams := func(ft *ast.FuncType) {
		for _, p := range ft.Params.List {
			if isTestingB(p.Type, testing) {
				for _, n := range p.Names {
					bs[n.Name] = true
				}
			}
		}
	}
	addParams(fn.Type)

	var names []string
	if last := sub[strings.LastIndexByte(sub, '/')+1:]; last != "" {
		names = []string{last}
		if spaced := strings.ReplaceAll(last, "_", " "); spaced != last {
			names = append(names, spaced)
		}
	}

	var sh Shape
	add := func(s string) {
		if !slices.Contains(sh.Loop, s) {
			sh.Loop = append(sh.Loop, s)
		}
	}
	header := func(n ast.Node, body *ast.BlockStmt) string {
		start, end := fset.Position(n.Pos()).Offset, fset.Position(body.Lbrace).Offset
		return strings.Join(strings.Fields(string(src[start:end])), " ")
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			addParams(n.Type)
		case *ast.ForStmt:
			if usesB(n.Cond, bs) {
				add(header(n, n.Body))
			}
		case *ast.RangeStmt:
			if usesB(n.X, bs) {
				add(header(n, n.Body))
			}
		case *ast.CallExpr:
			if recv, method, ok := bCall(n, bs); ok {
				switch method {
				case "RunParallel", "SetBytes", "ReportAllocs", "ResetTimer":
					add(recv + "." + method)
				case "ReportMetric":
					if len(n.Args) == 2 {
						if unit, ok := stringLit(n.Args[1]); ok {
							add(recv + ".ReportMetric(" + unit + ")")
							break
						}
					}
					add(recv + ".ReportMetric")
				}
			}
		case *ast.BasicLit:
			if sh.CaseLine == 0 && len(names) > 0 {
				if s, ok := stringLit(n); ok && slices.Contains(names, s) {
					sh.CaseLine = fset.Position(n.Pos()).Line
				}
			}
		}
		return true
	})
	return sh, nil
}

// isTestingB reports whether x is *testing.B, with testing the name the file
// imports the package under.
func isTestingB(x ast.Expr, testing string) bool {
	star, ok := x.(*ast.StarExpr)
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

// bCall returns the receiver and method of a call such as b.SetBytes(n) on
// a *testing.B named in bs.
func bCall(call *ast.CallExpr, bs map[string]bool) (recv, method string, ok bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || !bs[id.Name] {
		return "", "", false
	}
	return id.Name, sel.Sel.Name, true
}

// usesB reports whether the loop condition or range expression x is b.Loop()
// or compares with b.N, as in "i < b.N" or "range b.N".
func usesB(x ast.Expr, bs map[string]bool) bool {
	isN := func(x ast.Expr) bool {
		sel, ok := x.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "N" {
			return false
		}
		id, ok := sel.X.(*ast.Ident)
		return ok && bs[id.Name]
	}
	switch x := x.(type) {
	case *ast.CallExpr:
		_, method, ok := bCall(x, bs)
		return ok && method == "Loop" && len(x.Args) == 0
	case *ast.BinaryExpr:
		return isN(x.X) || isN(x.Y)
	default:
		return isN(x)
	}
}

func stringLit(x ast.Expr) (string, bool) {
	lit, ok := x.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}
