package profile

import (
	"errors"
	"os"
	"reflect"
	"testing"
)

func TestSource(t *testing.T) {
	src := `package a

func Run(n int) int {
	if n > 0 {
		return Run(n - 1)
	}
	return 0
}

func Other() {}
`
	f := newFakeProfile("cpu", "nanoseconds")
	f.fn(module+"/a.Run", module+"/a/a.go", 3)
	f.fn("runtime.memmove", "runtime/memmove.s", 1)
	outer := f.loc(module + "/a.Run:5")
	inner := f.loc(module + "/a.Run:5")
	f.sample(7, inner, outer)                                                // recursion on one line: cum once
	f.sample(2, f.loc("runtime.memmove:9"), f.loc(module+"/a.Run:7"), outer) // cum on 7 and 5
	f.sample(1, f.loc(module+"/a.Run:4"))
	p := f.parse(t)

	read := func(path string) ([]byte, error) {
		if path != module+"/a/a.go" {
			return nil, os.ErrNotExist
		}
		return []byte(src), nil
	}
	l, err := p.Source(CPU, module+"/a.Run", read)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		n         int
		flat, cum int64
	}
	var got []row
	for _, ln := range l.Lines {
		got = append(got, row{ln.N, ln.Flat, ln.Cum})
	}
	want := []row{{3, 0, 0}, {4, 1, 1}, {5, 7, 9}, {6, 0, 0}, {7, 0, 2}, {8, 0, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines %v, want %v", got, want)
	}
	if l.Lines[0].Text != "func Run(n int) int {" {
		t.Errorf("line 3 text %q", l.Lines[0].Text)
	}
	if l.Function.Flat != 8 || l.Function.Cum != 10 || l.Function.Pkg != "a" {
		t.Errorf("function %+v", l.Function)
	}

	// Without a parse the listing runs a few lines past the last sample.
	l, err = p.Source(CPU, module+"/a.Run", func(string) ([]byte, error) { return []byte(src[:40] + "\n\n\n\n\n\n\n\n\n\n\n\n"), nil })
	if err != nil {
		t.Fatal(err)
	}
	if first, last := l.Lines[0].N, l.Lines[len(l.Lines)-1].N; first != 3 || last != 7+contextLines {
		t.Errorf("unparsed listing %d-%d", first, last)
	}

	if _, err := p.Source(CPU, "nope", read); !errors.Is(err, ErrNoFunction) {
		t.Errorf("missing function: %v", err)
	}
}
