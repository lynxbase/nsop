package suite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lynxbase/nsop/internal/store"
)

func TestFormat(t *testing.T) {
	for file, want := range map[string]string{
		"clickbench-clickhouse/original.json":       FormatClickBench,
		"jsonbench-clickhouse/original.json":        FormatJSONBench,
		"jsonbench-legacy-clickhouse/original.json": FormatJSONBench,
		"lynxdb-26.12.2.9/result.json":              FormatNsop,
	} {
		b, err := os.ReadFile(filepath.Join(examples, "results", file))
		if err != nil {
			t.Fatal(err)
		}
		if got, err := Format(b); got != want {
			t.Errorf("Format(%s) = %q, %v; want %q", file, got, err, want)
		}
	}
	if _, err := Format([]byte(`{"name":"x"}`)); err == nil {
		t.Error("Format of an unknown file succeeded")
	}
}

func TestAdd(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(examples, "results", "lynxdb-26.12.2.9")
	a, err := Add(st, own, false)
	if err != nil {
		t.Fatal(err)
	}
	// The example is in the encoding nsop stores, so its ID is the hash of
	// the file as committed.
	if a.ID != "20261205-jsonbench-lynxdb-1000m-fc37cc5e" || a.Existed {
		t.Errorf("Add = %+v", a)
	}
	stored, _, err := LoadStored(st)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := DeclaredQueries(st, stored, "LynxBase/LynxDB", "jsonbench")
	if err != nil || !slices.Equal(keys, []string{"q1", "q2", "q3", "q4", "q5"}) {
		t.Errorf("DeclaredQueries = %q, %v", keys, err)
	}

	copyDir := func(change func(dir string)) string {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(own)); err != nil {
			t.Fatal(err)
		}
		change(dir)
		return dir
	}
	for name, c := range map[string]struct {
		change func(dir string)
		want   string
	}{
		"stray file": {func(dir string) { os.WriteFile(filepath.Join(dir, "notes.md"), nil, 0o644) }, "notes.md: is not a file of a result directory"},
		"missing file": {func(dir string) { os.Remove(filepath.Join(dir, "files", "q2.explain.txt")) },
			"queries[1].files.explain: files/q2.explain.txt is not in the result directory"},
	} {
		_, err := Add(st, copyDir(c.change), false)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestAddSlotTaken(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(filepath.Join(examples, "results", "clickbench-clickhouse", "original.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Two results of a version the file does not name, of one date, added
	// by an Adder that read the store before the first.
	adder := NewAdder(st)
	if _, err := adder.Stored(); err != nil {
		t.Fatal(err)
	}
	add := func(notes string) error {
		r, err := ImportClickBench(file, ImportOptions{Repository: "lynxbase/lynxdb"})
		if err != nil {
			t.Fatal(err)
		}
		r.System.Version, r.Notes = "", notes
		dir := t.TempDir()
		if err := WriteDir(dir, r, file); err != nil {
			t.Fatal(err)
		}
		_, err = adder.Add(dir, false)
		return err
	}
	if err := add("first"); err != nil {
		t.Fatal(err)
	}
	err = add("second")
	if want := "holds the result of clickhouse (no version) for "; !errors.Is(err, ErrSlotTaken) || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want %q", err, want)
	}
}
