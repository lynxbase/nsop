package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// testPackage is a package matched by the --packages patterns.
type testPackage struct {
	ImportPath   string
	Dir          string
	TestGoFiles  []string
	XTestGoFiles []string
	Error        *struct{ Err string }

	rel   string   // import path below the module root, "pkg/vec"
	funcs []string // Benchmark functions declared in the test files
	bin   string   // test binary
}

func (p *testPackage) testFiles() []string {
	return append(append([]string(nil), p.TestGoFiles...), p.XTestGoFiles...)
}

// listPackages runs go list on the patterns in the checkout dir. Patterns
// that match nothing or fail to load come back with Error set.
func listPackages(dir, module string, patterns []string) ([]*testPackage, error) {
	args := append([]string{"list", "-e", "-json=ImportPath,Dir,TestGoFiles,XTestGoFiles,Error"}, patterns...)
	out, err := command(dir, "go", args...)
	if err != nil {
		return nil, err
	}
	var pkgs []*testPackage
	dec := json.NewDecoder(strings.NewReader(out))
	for dec.More() {
		p := new(testPackage)
		if err := dec.Decode(p); err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		p.rel = p.ImportPath
		if p.ImportPath == module {
			p.rel = "."
		} else if rel, ok := strings.CutPrefix(p.ImportPath, module+"/"); ok {
			p.rel = rel
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

// benchmarkFuncs returns the Benchmark functions declared in the test files
// of p, by the rule go test uses: "Benchmark" followed by nothing or by a
// character that is not a lower case letter.
func benchmarkFuncs(p *testPackage) ([]string, error) {
	var names []string
	fset := token.NewFileSet()
	for _, name := range p.testFiles() {
		f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil {
				continue
			}
			rest, ok := strings.CutPrefix(fd.Name.Name, "Benchmark")
			if r, _ := utf8.DecodeRuneInString(rest); ok && !unicode.IsLower(r) {
				names = append(names, fd.Name.Name)
			}
		}
	}
	return names, nil
}

// build compiles the test binary of p and returns the compiler output on
// failure.
func build(checkout string, p *testPackage, bin string) (string, error) {
	cmd := exec.Command("go", "test", "-c", "-trimpath", "-o", bin, p.ImportPath)
	cmd.Dir = checkout
	detach(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), err
	}
	p.bin = bin
	return "", nil
}

// leafPattern returns the -test.bench pattern that selects exactly the
// benchmark name: each "/"-separated element matched literally and whole.
func leafPattern(name string) string {
	elems := strings.Split(name, "/")
	for i, e := range elems {
		elems[i] = "^" + regexp.QuoteMeta(e) + "$"
	}
	return strings.Join(elems, "/")
}

// resultName returns the name of a go test result line, "BenchmarkX/a-8 100
// 12 ns/op", without the -procs suffix go test adds when procs is not 1. ok
// is false for any other line. go test leaves out ns/op when the iterations
// took no measurable time, as one iteration of a small loop can.
func resultName(line string, procs int) (name string, ok bool) {
	f := strings.Fields(line)
	if len(f) < 2 || !strings.HasPrefix(f[0], "Benchmark") {
		return "", false
	}
	if _, err := strconv.ParseInt(f[1], 10, 64); err != nil {
		return "", false
	}
	return trimProcs(f[0], procs), true
}

func trimProcs(name string, procs int) string {
	if procs == 1 {
		return name
	}
	return strings.TrimSuffix(name, "-"+strconv.Itoa(procs))
}

// discovered is what one run of a top-level benchmark with -benchtime 1x
// printed.
type discovered struct {
	leaves []string // in the order go test ran them
	failed []string // leaves that reported --- FAIL
}

func parseDiscovery(stdout []byte, procs int) discovered {
	var d discovered
	var failed []string
	seen := map[string]bool{}
	for line := range strings.Lines(string(stdout)) {
		if name, ok := resultName(line, procs); ok {
			if !seen[name] {
				seen[name] = true
				d.leaves = append(d.leaves, name)
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(trimmed, "--- FAIL: "); ok {
			name, _, _ = strings.Cut(name, " ")
			failed = append(failed, trimProcs(name, procs))
		}
	}
	// A parent fails with its sub-benchmarks; only the leaves are kept.
	for _, name := range failed {
		parent := false
		for _, other := range append(failed, d.leaves...) {
			if strings.HasPrefix(other, name+"/") {
				parent = true
				break
			}
		}
		if !parent && !seen[name] {
			seen[name] = true
			d.failed = append(d.failed, name)
		}
	}
	return d
}

// countResults counts the result lines of name in go test output.
func countResults(stdout []byte, name string, procs int) int {
	n := 0
	for line := range strings.Lines(string(stdout)) {
		if got, ok := resultName(line, procs); ok && got == name {
			n++
		}
	}
	return n
}

// otherResults returns the names of the benchmarks other than name that
// have result lines in go test output, in order.
func otherResults(stdout []byte, name string, procs int) []string {
	var names []string
	for line := range strings.Lines(string(stdout)) {
		if got, ok := resultName(line, procs); ok && got != name && !slices.Contains(names, got) {
			names = append(names, got)
		}
	}
	return names
}

var errTimedOut = errors.New("timed out")

// failureLine returns one line saying why a go test call failed: the
// timeout, else the panic, else the message of the first failed benchmark,
// else the exit status. With -test.v the message lines come before the
// --- FAIL line, without it after.
func failureLine(stdout, stderr []byte, err error) string {
	if errors.Is(err, errTimedOut) {
		return err.Error()
	}
	for _, text := range [][]byte{stderr, stdout} {
		for line := range strings.Lines(string(text)) {
			if msg, ok := strings.CutPrefix(line, "panic: "); ok {
				return strings.TrimSpace(msg)
			}
		}
	}
	lines := strings.Split(string(stdout), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "--- FAIL: ") {
			continue
		}
		j := i
		for j > 0 && isMessage(lines[j-1]) {
			j--
		}
		if j < i {
			return strings.TrimSpace(lines[j])
		}
		for _, next := range lines[i+1:] {
			if isMessage(next) {
				return strings.TrimSpace(next)
			}
		}
		return strings.TrimSpace(line)
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// isMessage reports whether a line of go test output is an indented
// b.Log or b.Error message.
func isMessage(line string) bool {
	return strings.HasPrefix(line, "    ") && !strings.Contains(line, "--- ")
}

// firstLine returns the first line of compiler output that is not a
// "# package" header.
func firstLine(out string) string {
	for line := range strings.Lines(out) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return strings.TrimSpace(out)
}
