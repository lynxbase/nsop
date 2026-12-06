package runner

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestLeafPattern(t *testing.T) {
	tests := []struct {
		name, want string
		others     []string // sibling names the pattern must not select
	}{
		{"BenchmarkHash", `^BenchmarkHash$`, []string{"BenchmarkHash2", "XBenchmarkHash"}},
		{"BenchmarkHash/bytes=8", `^BenchmarkHash$/^bytes=8$`, []string{"BenchmarkHash/bytes=80"}},
		{"BenchmarkParse/v1.2", `^BenchmarkParse$/^v1\.2$`, []string{"BenchmarkParse/v1x2"}},
		{"BenchmarkRegexp/library_(?i)(error|warn)ing\\d", `^BenchmarkRegexp$/^library_\(\?i\)\(error\|warn\)ing\\d$`, []string{"BenchmarkRegexp/library_error"}},
		// go test prints b.Run("two words") as two_words.
		{"BenchmarkSort/two_words/n=1e6", `^BenchmarkSort$/^two_words$/^n=1e6$`, []string{"BenchmarkSort/two_words/n=1e60"}},
	}
	for _, tt := range tests {
		got := leafPattern(tt.name)
		if got != tt.want {
			t.Errorf("leafPattern(%q) = %q, want %q", tt.name, got, tt.want)
			continue
		}
		if !selects(got, tt.name) {
			t.Errorf("%q does not select %q", got, tt.name)
		}
		for _, other := range tt.others {
			if selects(got, other) {
				t.Errorf("%q selects %q", got, other)
			}
		}
	}
}

// selects matches name against a -test.bench pattern element by element,
// as go test does for names that contain no "/" inside an element.
func selects(pattern, name string) bool {
	p, n := strings.Split(pattern, "/"), strings.Split(name, "/")
	if len(p) != len(n) {
		return false
	}
	for i := range p {
		if !regexp.MustCompile(p[i]).MatchString(n[i]) {
			return false
		}
	}
	return true
}

func TestParseDiscovery(t *testing.T) {
	out := `goos: darwin
goarch: arm64
pkg: github.com/lynxbase/lynxdb/pkg/vec
cpu: Apple M4 Pro
BenchmarkHash/bytes=8-12         	       1	      1250 ns/op
BenchmarkHash/size-12-12         	       1	      1250 ns/op
--- FAIL: BenchmarkHash
    --- FAIL: BenchmarkHash/bad-12
        hash_test.go:40: boom
FAIL
`
	d := parseDiscovery([]byte(out), 12)
	if want := []string{"BenchmarkHash/bytes=8", "BenchmarkHash/size-12"}; !slices.Equal(d.leaves, want) {
		t.Errorf("leaves %q, want %q", d.leaves, want)
	}
	if want := []string{"BenchmarkHash/bad"}; !slices.Equal(d.failed, want) {
		t.Errorf("failed %q, want %q", d.failed, want)
	}
	if got := failureLine([]byte(out), nil, nil); got != "hash_test.go:40: boom" {
		t.Errorf("failureLine = %q", got)
	}
	if got := countResults([]byte(out), "BenchmarkHash/size-12", 12); got != 1 {
		t.Errorf("countResults = %d, want 1", got)
	}
	if d := parseDiscovery([]byte("BenchmarkHash/fast\nBenchmarkHash/fast-12 \t 1\n"), 12); !slices.Equal(d.leaves, []string{"BenchmarkHash/fast"}) {
		t.Errorf("an iteration that took no measurable time: leaves %q", d.leaves)
	}
	if d := parseDiscovery([]byte("BenchmarkHash-1 \t 1\t 1250 ns/op\n"), 1); !slices.Equal(d.leaves, []string{"BenchmarkHash-1"}) {
		t.Errorf("with GOMAXPROCS 1 leaves %q, want the name as printed", d.leaves)
	}

	// -test.v prints a bare name before each benchmark runs and the
	// messages of a failed one before its --- FAIL line.
	verbose := `BenchmarkHash
BenchmarkHash/good
report printed by the benchmark
BenchmarkHash/good-12         	       1	       167.0 ns/op
BenchmarkHash/bad
    hash_test.go:40: boom
--- FAIL: BenchmarkHash/bad
--- FAIL: BenchmarkHash
FAIL
`
	d = parseDiscovery([]byte(verbose), 12)
	if !slices.Equal(d.leaves, []string{"BenchmarkHash/good"}) || !slices.Equal(d.failed, []string{"BenchmarkHash/bad"}) {
		t.Errorf("verbose: leaves %q failed %q", d.leaves, d.failed)
	}
	if got := failureLine([]byte(verbose), nil, nil); got != "hash_test.go:40: boom" {
		t.Errorf("verbose: failureLine = %q", got)
	}
}

func TestDiskPath(t *testing.T) {
	roots := sourceRoots{
		module:   "github.com/lynxbase/lynxdb",
		checkout: "/work/src",
		modCache: "/go/pkg/mod",
		goroot:   "/usr/local/go",
	}
	for path, want := range map[string]string{
		"github.com/lynxbase/lynxdb/pkg/vec/hash.go":         "/work/src/pkg/vec/hash.go",
		"github.com/klauspost/compress@v1.18.5/zstd/enc.go":  "/go/pkg/mod/github.com/klauspost/compress@v1.18.5/zstd/enc.go",
		"github.com/RoaringBitmap/roaring@v1.9.4/roaring.go": "/go/pkg/mod/github.com/!roaring!bitmap/roaring@v1.9.4/roaring.go",
		"github.com/x/y@v0.0.0-20260101000000-ABCdef/a/b.go": "/go/pkg/mod/github.com/x/y@v0.0.0-20260101000000-!a!b!cdef/a/b.go",
		"runtime/proc.go":                  "/usr/local/go/src/runtime/proc.go",
		"github.com/lynxbase/lynxdbx/a.go": "/usr/local/go/src/github.com/lynxbase/lynxdbx/a.go",
		"/abs/file.go":                     "",
		"../escape.go":                     "",
		"github.com/lynxbase/lynxdb/../../../../etc/passwd": "",
	} {
		if got := roots.diskPath(path); got != filepath.FromSlash(want) {
			t.Errorf("diskPath(%q) = %q, want %q", path, got, want)
		}
	}
}
