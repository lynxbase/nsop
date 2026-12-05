package bench

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/lynxbase/nsop/internal/model"
)

// TimedLoops returns the line ranges of the timed part of Benchmark function
// parent: the bodies of its loops on b.Loop() or b.N and of the closures it
// passes to b.RunParallel, without the statements of a loop body from
// b.StopTimer() to b.StartTimer().
//
// files maps source paths to the content of the _test.go files of the
// benchmark's package; files that do not parse are skipped. The search
// covers the closures of the function and the functions of its package in
// files that it calls, such as a helper that holds the loop of a
// sub-benchmark. sub is the sub-benchmark path below parent ("phrase/n=3"),
// or empty. For a sub-benchmark only the loops under the b.Run calls whose
// names can produce sub are returned, or every loop found when none can;
// for a benchmark without one, the loops outside b.Run. It returns no
// ranges when the function has no such loop.
func TimedLoops(files map[string][]byte, parent, sub string) ([]model.Location, error) {
	fset := token.NewFileSet()
	var parsed []*ast.File
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if f, err := parser.ParseFile(fset, name, files[name], parser.SkipObjectResolution); err == nil {
			parsed = append(parsed, f)
		}
	}
	// A directory may hold a package and its external test package.
	var pkg string
	for _, f := range parsed {
		for _, d := range f.Decls {
			if d, ok := d.(*ast.FuncDecl); ok && d.Recv == nil && d.Name.Name == parent {
				pkg = f.Name.Name
			}
		}
	}
	if pkg == "" {
		return nil, fmt.Errorf("no function %s", parent)
	}
	w := &loopWalker{
		fset:   fset,
		funcs:  make(map[string]fileFunc),
		bs:     make(map[string]bool),
		active: make(map[*ast.FuncDecl]bool),
	}
	for _, f := range parsed {
		if f.Name.Name != pkg {
			continue
		}
		for _, d := range f.Decls {
			if d, ok := d.(*ast.FuncDecl); ok && d.Recv == nil && d.Body != nil {
				w.funcs[d.Name.Name] = fileFunc{d, testingName(f)}
			}
		}
	}
	w.walkFunc(w.funcs[parent], nil)

	var all, chosen []model.Location
	for _, l := range w.loops {
		all = append(all, l.lines...)
		if l.runs(sub) {
			chosen = append(chosen, l.lines...)
		}
	}
	if chosen == nil {
		return all, nil
	}
	return chosen, nil
}

// timedLoop is a loop found by loopWalker with the b.Run calls around it.
type timedLoop struct {
	lines []model.Location
	// names holds a regular expression per b.Run call around the loop,
	// outermost first, for the names it gives the sub-benchmark.
	names []string
}

// runs reports whether the b.Run calls around the loop can produce the
// sub-benchmark path sub.
func (l timedLoop) runs(sub string) bool {
	re, err := regexp.Compile("^" + strings.Join(l.names, "/") + "$")
	return err == nil && re.MatchString(sub)
}

// fileFunc is a function declaration with the name its file imports
// "testing" under.
type fileFunc struct {
	decl    *ast.FuncDecl
	testing string
}

type loopWalker struct {
	fset  *token.FileSet
	funcs map[string]fileFunc
	// testing is the name of package testing in the file being walked.
	testing string
	// bs holds the names of the *testing.B parameters seen; loops and calls
	// are recognised on them only.
	bs map[string]bool
	// active holds the functions being walked, against recursion.
	active map[*ast.FuncDecl]bool
	loops  []timedLoop
}

func (w *loopWalker) walkFunc(fn fileFunc, names []string) {
	if w.active[fn.decl] {
		return
	}
	w.active[fn.decl] = true
	defer delete(w.active, fn.decl)
	outer := w.testing
	w.testing = fn.testing
	defer func() { w.testing = outer }()
	w.addParams(fn.decl.Type)
	w.walk(fn.decl.Body, names)
}

func (w *loopWalker) addParams(ft *ast.FuncType) {
	for _, p := range ft.Params.List {
		if isTestingB(p.Type, w.testing) {
			for _, n := range p.Names {
				w.bs[n.Name] = true
			}
		}
	}
}

// walk looks for timed loops in node; names are the b.Run calls around it.
func (w *loopWalker) walk(node ast.Node, names []string) {
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			w.addParams(n.Type)
		case *ast.ForStmt:
			if usesB(n.Cond, w.bs) {
				w.loops = append(w.loops, timedLoop{w.loopBody(n.Body), names})
				return false
			}
		case *ast.RangeStmt:
			if usesB(n.X, w.bs) {
				w.loops = append(w.loops, timedLoop{w.loopBody(n.Body), names})
				return false
			}
		case *ast.CallExpr:
			if _, method, ok := bCall(n, w.bs); ok {
				switch {
				case method == "RunParallel" && len(n.Args) == 1:
					if lit, ok := n.Args[0].(*ast.FuncLit); ok {
						w.loops = append(w.loops, timedLoop{[]model.Location{w.lines(lit.Body.Lbrace, lit.Body.Rbrace)}, names})
						return false
					}
				case method == "Run" && len(n.Args) == 2:
					w.walk(n.Args[1], append(names[:len(names):len(names)], namePattern(n.Args[0])))
					return false
				}
			}
		case *ast.SelectorExpr:
			// Sel names a field or method, not a function of the package.
			w.walk(n.X, names)
			return false
		case *ast.Ident:
			// A function of the package, called or passed by name as to
			// b.Run.
			if fn, ok := w.funcs[n.Name]; ok {
				w.walkFunc(fn, names)
			}
		}
		return true
	})
}

// loopBody returns the lines of a loop body, without the statements from a
// b.StopTimer() to the next b.StartTimer().
func (w *loopWalker) loopBody(body *ast.BlockStmt) []model.Location {
	var out []model.Location
	from := body.Lbrace
	for _, st := range body.List {
		switch w.timerCall(st) {
		case "StopTimer":
			if from.IsValid() {
				out = append(out, w.lines(from, st.Pos()))
				from = token.NoPos
			}
		case "StartTimer":
			if !from.IsValid() {
				from = st.End()
			}
		}
	}
	if from.IsValid() {
		out = append(out, w.lines(from, body.Rbrace))
	}
	return out
}

func (w *loopWalker) timerCall(st ast.Stmt) string {
	es, ok := st.(*ast.ExprStmt)
	if !ok {
		return ""
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok {
		return ""
	}
	_, method, _ := bCall(call, w.bs)
	return method
}

// lines is the range of lines from the one of from to the one of to.
func (w *loopWalker) lines(from, to token.Pos) model.Location {
	start := w.fset.Position(from)
	return model.Location{File: start.Filename, Line: start.Line, EndLine: w.fset.Position(to).Line}
}

// namePattern returns a regular expression for the sub-benchmark names
// that the name argument of b.Run can produce: a string literal, a
// concatenation, fmt.Sprintf with a literal format, or anything (".*").
// go test writes spaces in names as underscores.
func namePattern(x ast.Expr) string {
	switch x := x.(type) {
	case *ast.BasicLit:
		if s, ok := stringLit(x); ok {
			return quoteName(s)
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return namePattern(x.X) + namePattern(x.Y)
		}
	case *ast.ParenExpr:
		return namePattern(x.X)
	case *ast.CallExpr:
		sel, ok := x.Fun.(*ast.SelectorExpr)
		if ok && sel.Sel.Name == "Sprintf" && len(x.Args) > 0 {
			if format, ok := stringLit(x.Args[0]); ok {
				return formatPattern(format)
			}
		}
	}
	return ".*"
}

func quoteName(s string) string {
	return regexp.QuoteMeta(strings.ReplaceAll(s, " ", "_"))
}

// formatPattern turns a format of fmt.Sprintf into a pattern where every
// verb matches anything.
func formatPattern(format string) string {
	var b strings.Builder
	lit := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		b.WriteString(quoteName(format[lit:i]))
		if i+1 < len(format) && format[i+1] == '%' {
			b.WriteString("%")
			i++
		} else {
			// Skip flags, width, precision and argument indexes to the verb.
			for i++; i < len(format) && strings.IndexByte("+-# 0123456789.*[]", format[i]) >= 0; i++ {
			}
			b.WriteString(".*")
		}
		lit = i + 1
	}
	if lit < len(format) {
		b.WriteString(quoteName(format[lit:]))
	}
	return b.String()
}
