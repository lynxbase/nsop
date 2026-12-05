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
func TestWriteBenchstat(t *testing.T) {
	for _, tc := range []struct {
		base, head, golden   string
		baseLabel, headLabel string
		module               string
	}{
		{"old.txt", "new.txt", "benchstat.txt", "26.12.1.106", "26.12.2.9", lynxdb},
		{"edge-base.txt", "edge-head.txt", "edge-benchstat.txt", "base", "head", "example.com/m"},
	} {
		t.Run(tc.golden, func(t *testing.T) {
			base := readGoTest(t, "testdata/"+tc.base, tc.module)
			head := readGoTest(t, "testdata/"+tc.head, tc.module)
			var got strings.Builder
			if err := WriteBenchstat(&got, base, head, tc.baseLabel, tc.headLabel, tc.module); err != nil {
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
