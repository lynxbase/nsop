package profile

import (
	"regexp"
	"strings"
)

// Origin says where a function's code comes from.
type Origin string

const (
	OriginRepo Origin = "repo" // the benchmarked module
	OriginDep  Origin = "dep"  // another module
	OriginStd  Origin = "std"  // the standard library, or a symbol without a package
)

// Symbol is a function name split the way the site shows it.
type Symbol struct {
	// Short is the symbol qualified by the last element of its import path,
	// as pprof prints it: "tokenfilter.(*phrase).span", "bytealg.IndexByte".
	Short string
	// Pkg names the package in the legend: the last element of the import
	// path for the benchmarked module and dependencies ("tokenfilter"), the
	// full import path for the standard library ("internal/bytealg").
	Pkg    string
	Origin Origin
}

// majorVersion matches a major version element of an import path, which
// pprof drops when it shortens a name.
var majorVersion = regexp.MustCompile(`/v(?:[2-9]|[1-9][0-9]+)$`)

// SplitSymbol splits a function name from a profile. file is the function's
// source path, module the module path of the benchmarked repository.
func SplitSymbol(name, file, module string) Symbol {
	pkgPath, short := shortName(name)
	o := origin(pkgPath, file, module)
	pkg := pkgPath
	if o != OriginStd {
		pkg = lastElem(pkgPath)
	}
	return Symbol{Short: short, Pkg: pkg, Origin: o}
}

// shortName returns the import path of a symbol and its short name. The path
// is empty for a symbol without a package.
func shortName(name string) (pkgPath, short string) {
	// Equality and hash functions the compiler generates for a type are
	// named after the type: "type:.eq.github.com/a/b.T" (before Go 1.20,
	// "type..eq.github.com/a/b.T").
	for _, prefix := range []string{"type:.", "type.."} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			kind, typ, _ := strings.Cut(rest, ".")
			pkgPath, short := shortName(typ)
			return pkgPath, prefix + kind + "." + short
		}
	}
	pkgPath, sym, ok := splitPackage(name)
	if !ok {
		return "", name
	}
	return pkgPath, lastElem(pkgPath) + "." + sym
}

// splitPackage cuts a symbol at the dot that ends its import path:
// "github.com/a/b.(*T).M" is "github.com/a/b" and "(*T).M".
func splitPackage(name string) (pkgPath, sym string, ok bool) {
	// Type arguments may hold import paths of their own:
	// "pkg.Map[go.shape.struct { github.com/a/b.X int }]".
	head := name
	if i := strings.IndexByte(name, '['); i >= 0 {
		head = name[:i]
	}
	slash := strings.LastIndexByte(head, '/')
	dot := strings.IndexByte(head[slash+1:], '.')
	if dot <= 0 {
		return "", "", false
	}
	dot += slash + 1
	pkgPath, sym = name[:dot], name[dot+1:]
	if sym == "" || strings.ContainsAny(pkgPath, " *(){}[],;:") {
		return "", "", false
	}
	return pkgPath, sym, true
}

func lastElem(pkgPath string) string {
	pkgPath = majorVersion.ReplaceAllString(pkgPath, "")
	return pkgPath[strings.LastIndexByte(pkgPath, '/')+1:]
}

func origin(pkgPath, file, module string) Origin {
	// Files of other modules are named "module@version/file.go".
	if strings.Contains(file, "@") {
		return OriginDep
	}
	if pkgPath == "" {
		return OriginStd
	}
	if pkgPath == module || strings.HasPrefix(pkgPath, module+"/") {
		return OriginRepo
	}
	// Standard library paths have no dot in their first element.
	first, _, _ := strings.Cut(pkgPath, "/")
	if strings.Contains(first, ".") {
		return OriginDep
	}
	return OriginStd
}
