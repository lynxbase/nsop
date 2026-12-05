package profile

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/lynxbase/nsop/internal/bench"
	"github.com/lynxbase/nsop/internal/model"
)

// minUseCumPct drops uses of a function below this cum, in percent of the
// profile's total, to bound the size of the index.
const minUseCumPct = 0.1

// IndexFunctions builds functions.json of a run: every function of the CPU
// profiles of results, and every function and method declared in the
// captured files of the benchmarked module that no profile holds, sorted by
// name, with the functions under test of each benchmark.
//
// open reads a file of the run directory, source a captured source file by
// source path. A benchmark whose profile is missing or unreadable is
// skipped, as is a source file that source cannot return or that does not
// parse.
func IndexFunctions(run *model.Run, results *model.Results, open func(path string) (io.ReadCloser, error), source func(path string) ([]byte, error)) (*model.FunctionIndex, error) {
	module := run.Repo.Module
	entries := make(map[string]*model.FunctionEntry)
	measures := make([][]string, len(results.Benchmarks))
	// files are the captured files of the module to look for declarations in.
	files := make(map[string]bool)

	for i, b := range results.Benchmarks {
		if b.Test != nil {
			files[b.Test.File] = true
		}
		file := b.Profiles[CPU.File()]
		if file == "" {
			continue
		}
		prof, err := openProfile(open, file, module)
		if err != nil {
			continue
		}
		tree, err := prof.Tree(CPU)
		if err != nil {
			continue
		}
		for _, f := range tree.Functions {
			e, ok := entries[f.Name]
			if !ok {
				e = &model.FunctionEntry{Name: f.Name, File: f.File, Line: f.Line}
				entries[f.Name] = e
			}
			if f.Origin == OriginRepo && strings.HasPrefix(f.File, module+"/") {
				files[f.File] = true
			}
			cumPct := percent(f.Cum, tree.Total)
			if cumPct >= minUseCumPct {
				e.Uses = append(e.Uses, model.FunctionUse{Benchmark: i, FlatPct: percent(f.Flat, tree.Total), CumPct: cumPct})
			}
		}
		measures[i] = measuresOf(prof, tree, &b, module, source)
	}

	// Profiles name instantiations of a generic function by their type
	// arguments, declarations by "[...]".
	held := make(map[string]bool, len(entries))
	for name := range entries {
		held[withoutTypeArgs(name)] = true
	}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		src, err := source(file)
		if err != nil {
			continue
		}
		for _, d := range declarations(file, src) {
			if !held[d.Name] {
				held[d.Name] = true
				entries[d.Name] = &d
			}
		}
	}

	names := slices.Sorted(maps.Keys(entries))
	index := &model.FunctionIndex{
		Schema:    model.SchemaVersion,
		Functions: make([]model.FunctionEntry, len(names)),
		Measures:  make([][]int, len(measures)),
	}
	at := make(map[string]int, len(names))
	for i, name := range names {
		index.Functions[i] = *entries[name]
		at[name] = i
	}
	for i, chain := range measures {
		index.Measures[i] = []int{}
		for _, name := range chain {
			index.Measures[i] = append(index.Measures[i], at[name])
		}
	}
	return index, nil
}

func openProfile(open func(path string) (io.ReadCloser, error), file, module string) (*Profile, error) {
	r, err := open(file)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return Parse(r, module)
}

// measuresOf returns the names of the functions under test of benchmark b
// whose cpu profile is p, tree its call tree. They are the chain below the
// timed loops of the Benchmark function when the sources show them and the
// profile has samples in them, and Tree.Measures otherwise.
func measuresOf(p *Profile, tree *Tree, b *model.Benchmark, module string, source func(path string) ([]byte, error)) []string {
	parent, sub, _ := strings.Cut(b.Name, "/")
	var chain []int
	if timed := timedTree(p, b, parent, sub, source); timed != nil {
		tree, chain = timed, timed.Chain()
	} else {
		chain = tree.Measures(parent, path.Join(module, b.Package))
	}
	names := make([]string, len(chain))
	for i, f := range chain {
		names[i] = tree.Functions[f].Name
	}
	return names
}

// timedTree returns p.TimedTree of the timed loops of benchmark b, or nil
// when they are not found or hold no sample.
func timedTree(p *Profile, b *model.Benchmark, parent, sub string, source func(path string) ([]byte, error)) *Tree {
	if b.Test == nil {
		return nil
	}
	files := make(map[string][]byte)
	for _, name := range p.testFiles(path.Dir(b.Test.File), b.Test.File) {
		if src, err := source(name); err == nil {
			files[name] = src
		}
	}
	loops, err := bench.TimedLoops(files, parent, sub)
	if err != nil || len(loops) == 0 {
		return nil
	}
	t, err := p.TimedTree(loops)
	if err != nil {
		return nil
	}
	return t
}

// testFiles returns file and the _test.go files in directory dir that
// functions of the profile are declared in: the files that can hold the
// helpers a benchmark runs its loop in.
func (p *Profile) testFiles(dir, file string) []string {
	files := []string{file}
	for _, f := range p.p.Function {
		if path.Dir(f.Filename) == dir && strings.HasSuffix(f.Filename, "_test.go") && !slices.Contains(files, f.Filename) {
			files = append(files, f.Filename)
		}
	}
	return files
}

func percent(v, total int64) float64 {
	if total == 0 {
		return 0
	}
	return math.Round(float64(v)/float64(total)*1e4) / 100
}

// declarations lists the functions and methods declared in a source file,
// named the way profiles name symbols: "import/path.Func",
// "import/path.(*T).Method", "import/path.T.Method", with "[...]" after a
// generic function or receiver type.
func declarations(file string, src []byte) []model.FunctionEntry {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	pkgPath := path.Dir(file)
	switch {
	case f.Name.Name == "main":
		pkgPath = "main"
	case strings.HasSuffix(f.Name.Name, "_test") && strings.HasSuffix(file, "_test.go"):
		pkgPath += "_test"
	}
	var decls []model.FunctionEntry
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name == "_" || (fd.Recv == nil && fd.Name.Name == "init") {
			continue
		}
		name := fd.Name.Name
		if fd.Type.TypeParams != nil {
			name += "[...]"
		}
		if fd.Recv != nil && len(fd.Recv.List) == 1 {
			name = receiver(fd.Recv.List[0].Type) + "." + name
		}
		decls = append(decls, model.FunctionEntry{
			Name: pkgPath + "." + name,
			File: file,
			Line: fset.Position(fd.Pos()).Line,
		})
	}
	return decls
}

// withoutTypeArgs replaces the type arguments of a symbol with "...":
// "pkg.(*Set[go.shape.int]).Add" is "pkg.(*Set[...]).Add".
func withoutTypeArgs(name string) string {
	if !strings.Contains(name, "[") {
		return name
	}
	var b strings.Builder
	depth := 0
	for _, r := range name {
		switch {
		case r == '[':
			if depth == 0 {
				b.WriteString("[...")
			}
			depth++
		case r == ']':
			depth--
			if depth == 0 {
				b.WriteByte(']')
			}
		case depth == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// receiver names a method's receiver type: "T", "(*T)", "(*T[...])".
func receiver(x ast.Expr) string {
	star := false
	if s, ok := x.(*ast.StarExpr); ok {
		star, x = true, s.X
	}
	if p, ok := x.(*ast.ParenExpr); ok {
		x = p.X
	}
	var name string
	switch t := x.(type) {
	case *ast.Ident:
		name = t.Name
	case *ast.IndexExpr:
		name = typeName(t.X) + "[...]"
	case *ast.IndexListExpr:
		name = typeName(t.X) + "[...]"
	}
	if star {
		return "(*" + name + ")"
	}
	return name
}

func typeName(x ast.Expr) string {
	if id, ok := x.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}
