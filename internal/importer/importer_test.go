package importer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/store"
)

const (
	testRun = `{"schema":1,"id":"20261205T174702Z-e394d3a","kind":"commit",
"repo":{"module":"github.com/lynxbase/lynxdb","github":"lynxbase/lynxdb"},
"commit":"e394d3a1c0ffee00e394d3a1c0ffee00e394d3a1","status":"ok",
"startedAt":"2026-12-05T17:47:02Z","go":{"version":"go1.27.0","goos":"linux","goarch":"amd64"}}`
	testManifest = `{"schema":1,"benchmarks":[
{"package":"pkg/b","name":"BenchmarkWords","output":"raw/0001.txt","status":"ok"},
{"package":"pkg/a","name":"BenchmarkPhrase","output":"raw/0002.txt","profiles":{"cpu":"profiles/0002.cpu.pprof"},"status":"ok"},
{"package":"pkg/a","name":"BenchmarkBroken","status":"failed","error":"exit status 2"}]}`
	testSource = `package a

import "testing"

func BenchmarkPhrase(b *testing.B) {
	b.Run("phrase", func(b *testing.B) {})
	b.Run("word", func(b *testing.B) {})
}
`
)

// ns converts nanoseconds to seconds with the rounding of benchfmt.
func ns(v float64) float64 { return v * 1e-9 }

func writeBundle(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func testBundle() map[string]string {
	return map[string]string{
		"run.json":        testRun,
		"benchmarks.json": testManifest,
		"log.txt":         "2026-12-05T17:47:02Z runner start\n",
		"raw/0001.txt":    "BenchmarkWords-8   100   2000 ns/op\nBenchmarkWords-8   110   2100 ns/op\nPASS\n",
		"raw/0002.txt": "goos: linux\nBenchmarkPhrase/phrase-8  1000  500 ns/op  16 B/op  1 allocs/op\n" +
			"BenchmarkPhrase/word-8  2000  250 ns/op  0 B/op  0 allocs/op\n",
		"profiles/0002.cpu.pprof":                                 "not really a profile",
		"sources/github.com/lynxbase/lynxdb/pkg/a/phrase_test.go": testSource,
		"sources/runtime/proc.go":                                 "package runtime\n",
	}
}

func TestImport(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	st, err := store.Open(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	var gotProfile string
	im := &Importer{Store: st, Functions: func(run *model.Run, res *model.Results,
		open func(string) (io.ReadCloser, error), source func(string) ([]byte, error)) (*model.FunctionIndex, error) {
		f, err := open(res.Benchmarks[0].Profiles["cpu"])
		if err != nil {
			return nil, err
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		gotProfile = string(b)
		if _, err := source("runtime/proc.go"); err != nil {
			return nil, err
		}
		return &model.FunctionIndex{Schema: model.SchemaVersion, Functions: []model.FunctionEntry{{Name: "runtime.main"}}}, nil
	}}

	bundle := t.TempDir()
	files := testBundle()
	writeBundle(t, bundle, files)
	imp, err := im.Import(bundle)
	if err != nil {
		t.Fatal(err)
	}
	const id = "20261205T174702Z-e394d3a"
	if imp.Run.ID != id || imp.Benchmarks != 3 {
		t.Errorf("imported %s with %d benchmarks, want %s with 3", imp.Run.ID, imp.Benchmarks, id)
	}

	res, err := st.Results(id)
	if err != nil {
		t.Fatal(err)
	}
	test := &model.Location{File: "github.com/lynxbase/lynxdb/pkg/a/phrase_test.go", Line: 5, EndLine: 8}
	cpu := map[string]string{"cpu": "profiles/0002.cpu.pprof"}
	want := []model.Benchmark{{
		Package: "pkg/a", Name: "BenchmarkPhrase/phrase", Procs: 8, Iterations: []int64{1000},
		Metrics: []model.Metric{{Unit: "sec/op", Values: []float64{ns(500)}}, {Unit: "B/op", Values: []float64{16}}, {Unit: "allocs/op", Values: []float64{1}}},
		Test:    test, Output: "raw/0002.txt", Profiles: cpu,
	}, {
		Package: "pkg/a", Name: "BenchmarkPhrase/word", Procs: 8, Iterations: []int64{2000},
		Metrics: []model.Metric{{Unit: "sec/op", Values: []float64{ns(250)}}, {Unit: "B/op", Values: []float64{0}}, {Unit: "allocs/op", Values: []float64{0}}},
		Test:    test, Output: "raw/0002.txt", Profiles: cpu,
	}, {
		Package: "pkg/b", Name: "BenchmarkWords", Procs: 8, Iterations: []int64{100, 110},
		Metrics: []model.Metric{{Unit: "sec/op", Values: []float64{ns(2000), ns(2100)}}},
		Output:  "raw/0001.txt",
	}}
	if !reflect.DeepEqual(res.Benchmarks, want) {
		got, _ := json.MarshalIndent(res.Benchmarks, "", " ")
		t.Errorf("results.json benchmarks:\n%s", got)
	}

	src, err := st.Sources(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(src.Files) != 2 {
		t.Errorf("sources.json has %d files, want 2: %v", len(src.Files), src.Files)
	}
	for _, p := range []string{"github.com/lynxbase/lynxdb/pkg/a/phrase_test.go", "runtime/proc.go"} {
		sum := sha256.Sum256([]byte(files["sources/"+p]))
		hexSum := hex.EncodeToString(sum[:])
		if src.Files[p] != hexSum {
			t.Errorf("sources.json %s = %s, want %s", p, src.Files[p], hexSum)
		}
		b, err := os.ReadFile(filepath.Join(data, "blobs", hexSum[:2], hexSum))
		if err != nil || string(b) != files["sources/"+p] {
			t.Errorf("blob of %s: %q, %v", p, b, err)
		}
	}
	if _, err := os.Stat(filepath.Join(data, "runs", id, "sources")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("run directory has sources/: %v", err)
	}
	if gotProfile != files["profiles/0002.cpu.pprof"] {
		t.Errorf("Functions read profile %q", gotProfile)
	}
	if fi, err := st.Functions(id); err != nil || len(fi.Functions) != 1 {
		t.Errorf("functions.json: %+v, %v", fi, err)
	}

	// A re-import replaces the run as a whole.
	delete(files, "raw/0001.txt")
	files["benchmarks.json"] = strings.Replace(testManifest,
		`{"package":"pkg/b","name":"BenchmarkWords","output":"raw/0001.txt","status":"ok"},`, "", 1)
	bundle2 := filepath.Join(t.TempDir(), "bundle")
	writeBundle(t, bundle2, files)
	if imp, err = im.Import(bundle2); err != nil {
		t.Fatal(err)
	}
	if imp.Benchmarks != 2 {
		t.Errorf("re-import has %d benchmarks, want 2", imp.Benchmarks)
	}
	if _, err := os.Stat(filepath.Join(data, "runs", id, "raw", "0001.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("raw/0001.txt survived the re-import: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(data, "runs"))
	if len(entries) != 1 {
		t.Errorf("runs/ holds %d entries after re-import, want 1", len(entries))
	}

	// The same bundle as an archive with one top-level directory.
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	if err := tw.AddFS(os.DirFS(filepath.Dir(bundle2))); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	zw.Close()
	if _, err := im.ImportArchive(&buf); err != nil {
		t.Errorf("import archive: %v", err)
	}
	if entries, _ := os.ReadDir(data); len(entries) != 3 {
		t.Errorf("store root holds %v after an archive import, want blobs, changes.txt and runs", entries)
	}
}

func TestImportArchiveRefusesTraversal(t *testing.T) {
	data := t.TempDir()
	st, err := store.Open(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	tw.WriteHeader(&tar.Header{Name: "../escaped.txt", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
	tw.Write([]byte("x"))
	tw.Close()
	zw.Close()

	_, err = (&Importer{Store: st}).ImportArchive(&buf)
	var invalid *InvalidBundleError
	if !errors.As(err, &invalid) {
		t.Fatalf("got %v, want an InvalidBundleError", err)
	}
	if _, err := os.Stat(filepath.Join(data, "escaped.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("entry was written outside the bundle: %v", err)
	}
}

func TestExtractRefusesCollidingEntries(t *testing.T) {
	for _, c := range []struct {
		name    string
		entries []tar.Header
	}{
		{"a file twice", []tar.Header{{Name: "result.json", Typeflag: tar.TypeReg}, {Name: "result.json", Typeflag: tar.TypeReg}}},
		{"a file below a file", []tar.Header{{Name: "files", Typeflag: tar.TypeReg}, {Name: "files/q1.txt", Typeflag: tar.TypeReg}}},
		{"a directory over a file", []tar.Header{{Name: "files", Typeflag: tar.TypeReg}, {Name: "files/", Typeflag: tar.TypeDir}}},
	} {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(zw)
		for _, h := range c.entries {
			h.Mode = 0o644
			if err := tw.WriteHeader(&h); err != nil {
				t.Fatal(err)
			}
		}
		tw.Close()
		zw.Close()
		err := Extract(&buf, t.TempDir())
		var invalid *InvalidBundleError
		if !errors.As(err, &invalid) {
			t.Errorf("%s: got %v, want an InvalidBundleError", c.name, err)
		}
	}
}

func TestExtractRefusesCutArchive(t *testing.T) {
	var tarball bytes.Buffer
	tw := tar.NewWriter(&tarball)
	tw.WriteHeader(&tar.Header{Name: "result.json", Mode: 0o644, Size: 100_000, Typeflag: tar.TypeReg})
	tw.Write(bytes.Repeat([]byte("x"), 100_000))
	tw.Close()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(tarball.Bytes()[:50_000])
	zw.Close()
	err := Extract(&buf, t.TempDir())
	var invalid *InvalidBundleError
	if !errors.As(err, &invalid) {
		t.Errorf("got %v, want an InvalidBundleError", err)
	}
}

func TestImportReportsEveryProblem(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bundle := t.TempDir()
	writeBundle(t, bundle, map[string]string{
		"run.json": `{"schema":1,"id":"20261205T174702Z-e394d3a","kind":"commit","status":"ok","startedAt":"2026-12-05T17:47:02Z"}`,
		"benchmarks.json": `{"schema":1,"benchmarks":[
{"package":"pkg/a","name":"BenchmarkA","output":"../outside.txt","status":"ok"},
{"package":"pkg/a","name":"BenchmarkB","output":"raw/missing.txt","status":"ok"}]}`,
	})
	_, err = (&Importer{Store: st}).Import(bundle)
	var invalid *InvalidBundleError
	if !errors.As(err, &invalid) {
		t.Fatalf("got %v, want an InvalidBundleError", err)
	}
	want := []string{
		"run.json: commit: missing",
		`benchmarks.json: benchmarks[0].output: "../outside.txt" is not a clean path under raw/`,
		"benchmarks.json: benchmarks[1].output: ",
	}
	if len(invalid.Problems) != len(want) {
		t.Fatalf("problems:\n%s", strings.Join(invalid.Problems, "\n"))
	}
	for i, w := range want {
		if !strings.HasPrefix(invalid.Problems[i], w) {
			t.Errorf("problem %d = %q, want prefix %q", i, invalid.Problems[i], w)
		}
	}
	if ids, _ := st.RunIDs(); len(ids) != 0 {
		t.Errorf("store holds runs %v after a refused import", ids)
	}
}

// TestImportBenchmarkMeasuredInAnotherCall imports what nsop 0.3.0 wrote
// for a leaf whose name is a prefix of another leaf's: the call of
// BenchmarkOps/a also measured BenchmarkOps/a/b, which has its own call.
// Reindexing a run stored with both results of BenchmarkOps/a/b keeps the
// one of its own call.
func TestImportBenchmarkMeasuredInAnotherCall(t *testing.T) {
	files := testBundle()
	files["benchmarks.json"] = `{"schema":1,"benchmarks":[
{"package":"pkg/a","name":"BenchmarkOps/a","output":"raw/0001.txt","status":"ok"},
{"package":"pkg/a","name":"BenchmarkOps/a/b","output":"raw/0002.txt","profiles":{"cpu":"profiles/0002.cpu.pprof"},"status":"ok"}]}`
	files["raw/0001.txt"] = "BenchmarkOps/a-8  100  500 ns/op\nBenchmarkOps/a/b-8  100  900 ns/op\n"
	files["raw/0002.txt"] = "BenchmarkOps/a/b-8  100  700 ns/op\n"
	bundle := t.TempDir()
	writeBundle(t, bundle, files)
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	im := &Importer{Store: st}
	for _, step := range []func() (*Imported, error){
		func() (*Imported, error) { return im.Import(bundle) },
		func() (*Imported, error) {
			dirty := &model.Results{Schema: 1, Benchmarks: []model.Benchmark{
				{Package: "pkg/a", Name: "BenchmarkOps/a", Output: "raw/0001.txt"},
				{Package: "pkg/a", Name: "BenchmarkOps/a/b", Output: "raw/0001.txt"},
				{Package: "pkg/a", Name: "BenchmarkOps/a/b", Output: "raw/0002.txt"}}}
			if err := st.WriteRunJSON("20261205T174702Z-e394d3a", store.ResultsFile, dirty); err != nil {
				t.Fatal(err)
			}
			return im.Reindex("20261205T174702Z-e394d3a")
		},
	} {
		if _, err := step(); err != nil {
			t.Fatal(err)
		}
		res, err := st.Results("20261205T174702Z-e394d3a")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, b := range res.Benchmarks {
			got = append(got, b.Name+" "+b.Output)
		}
		if want := []string{"BenchmarkOps/a raw/0001.txt", "BenchmarkOps/a/b raw/0002.txt"}; !reflect.DeepEqual(got, want) {
			t.Errorf("results %q, want %q", got, want)
		}
	}
}

// TestImportNameEndingInDigitsWithOneProc imports a run with GOMAXPROCS 1,
// where go test adds no -procs suffix, of a sub-benchmark named "size-8".
func TestImportNameEndingInDigitsWithOneProc(t *testing.T) {
	files := testBundle()
	files["run.json"] = strings.Replace(testRun, `"status":"ok"`, `"status":"ok","gomaxprocs":1`, 1)
	files["benchmarks.json"] = `{"schema":1,"benchmarks":[
{"package":"pkg/a","name":"BenchmarkSize/size-8","output":"raw/0001.txt","status":"ok"},
{"package":"pkg/a","name":"BenchmarkSize/size","output":"raw/0002.txt","status":"ok"}]}`
	files["raw/0001.txt"] = "BenchmarkSize/size-8  100  500 ns/op\n"
	files["raw/0002.txt"] = "BenchmarkSize/size  100  700 ns/op\n"
	bundle := t.TempDir()
	writeBundle(t, bundle, files)
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (&Importer{Store: st}).Import(bundle); err != nil {
		t.Fatal(err)
	}
	res, err := st.Results("20261205T174702Z-e394d3a")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range res.Benchmarks {
		got = append(got, fmt.Sprintf("%s %d", b.Name, b.Procs))
	}
	if want := []string{"BenchmarkSize/size-8 1", "BenchmarkSize/size 1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("results %q, want %q", got, want)
	}
}
