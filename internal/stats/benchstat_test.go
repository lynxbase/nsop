package stats

import (
	"os"
	"strings"
	"testing"
)

// The golden files are the output of the benchstat command on the inputs:
//
//	benchstat 26.12.1.106=old.txt 26.12.2.9=new.txt > benchstat.txt
//	benchstat base=edge-base.txt head=edge-head.txt > edge-benchstat.txt
//	benchstat base=root-base.txt head=root-head.txt > root-benchstat.txt
func TestWriteBenchstat(t *testing.T) {
	for _, tc := range []struct {
		base, head, golden   string
		baseLabel, headLabel string
		module               string
	}{
		{"old.txt", "new.txt", "benchstat.txt", "26.12.1.106", "26.12.2.9", lynxdb},
		{"edge-base.txt", "edge-head.txt", "edge-benchstat.txt", "base", "head", "example.com/m"},
		{"root-base.txt", "root-head.txt", "root-benchstat.txt", "base", "head", "example.com/m"},
	} {
		t.Run(tc.golden, func(t *testing.T) {
			base := benchstatRun(t, "testdata/"+tc.base, tc.baseLabel, tc.module)
			head := benchstatRun(t, "testdata/"+tc.head, tc.headLabel, tc.module)
			var got strings.Builder
			if err := WriteBenchstat(&got, base, head, tc.module); err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile("testdata/" + tc.golden)
			if err != nil {
				t.Fatal(err)
			}
			if got.String() != string(want) {
				gl, wl := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
				for i := range max(len(gl), len(wl)) {
					var g, w string
					if i < len(gl) {
						g = gl[i]
					}
					if i < len(wl) {
						w = wl[i]
					}
					if g != w {
						t.Fatalf("line %d differs:\ngot:  %q\nwant: %q", i+1, g, w)
					}
				}
			}
		})
	}
}

// benchstatRun reads a go test output file with the values of its goos,
// goarch and cpu lines.
func benchstatRun(t *testing.T, path, label, module string) BenchstatRun {
	r := BenchstatRun{Label: label, Results: readGoTest(t, path, module)}
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(src)) {
		key, val, _ := strings.Cut(strings.TrimSpace(line), ": ")
		switch key {
		case "goos":
			r.GOOS = val
		case "goarch":
			r.GOARCH = val
		case "cpu":
			r.CPU = val
		}
	}
	return r
}

// Runs on different machines get no line for the value they differ in.
func TestWriteBenchstatDifferentCPU(t *testing.T) {
	base := benchstatRun(t, "testdata/old.txt", "26.12.1.106", lynxdb)
	head := benchstatRun(t, "testdata/new.txt", "26.12.2.9", lynxdb)
	head.CPU = "AMD EPYC 9R14"
	var got strings.Builder
	if err := WriteBenchstat(&got, base, head, lynxdb); err != nil {
		t.Fatal(err)
	}
	want := "goos: darwin\ngoarch: arm64\npkg: " + lynxdb + "/pkg/colstore/tokenfilter\n "
	if out := got.String(); !strings.HasPrefix(out, want) {
		t.Errorf("header:\n%s\nwant:\n%s", out[:min(len(out), len(want))], want)
	}
}
