package source

import (
	"reflect"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
)

func TestLink(t *testing.T) {
	run := &model.Run{
		Repo:   model.Repo{Module: "github.com/lynxbase/lynxdb", GitHub: "lynxbase/lynxdb"},
		Commit: "e394d3a1c0ffee00e394d3a1c0ffee00e394d3a1",
		Go:     model.GoEnv{Version: "go1.27.0"},
	}
	for _, tc := range []struct {
		path          string
		line, endLine int
		origin        Origin
		want          string
	}{
		{"github.com/lynxbase/lynxdb/pkg/vec/hash.go", 10, 0, Repo,
			"https://github.com/lynxbase/lynxdb/blob/e394d3a1c0ffee00e394d3a1c0ffee00e394d3a1/pkg/vec/hash.go#L10"},
		{"github.com/lynxbase/lynxdb/pkg/vec/hash.go", 10, 20, Repo,
			"https://github.com/lynxbase/lynxdb/blob/e394d3a1c0ffee00e394d3a1c0ffee00e394d3a1/pkg/vec/hash.go#L10-L20"},
		{"github.com/klauspost/compress@v1.20.5/zstd/enc.go", 10, 0, Dep,
			"https://github.com/klauspost/compress/blob/v1.20.5/zstd/enc.go#L10"},
		{"github.com/RoaringBitmap/roaring@v1.9.5-0.20261117185222-4febdb082b2c/bitmap.go", 7, 9, Dep,
			"https://github.com/RoaringBitmap/roaring/blob/4febdb082b2c/bitmap.go#L7-L9"},
		{"github.com/golang/protobuf@v2.0.0+incompatible/proto/wire.go", 3, 0, Dep,
			"https://github.com/golang/protobuf/blob/v2.0.0/proto/wire.go#L3"},
		{"github.com/cespare/xxhash/v2@v2.3.0/xxhash.go", 10, 0, Dep,
			"https://pkg.go.dev/github.com/cespare/xxhash/v2@v2.3.0"},
		{"golang.org/x/sys@v0.50.0/unix/syscall.go", 10, 0, Dep,
			"https://pkg.go.dev/golang.org/x/sys@v0.50.0/unix"},
		{"runtime/proc.go", 10, 0, Std,
			"https://github.com/golang/go/blob/go1.27.0/src/runtime/proc.go#L10"},
		{"internal/bytealg/equal_arm64.s", 0, 0, Std,
			"https://github.com/golang/go/blob/go1.27.0/src/internal/bytealg/equal_arm64.s"},
	} {
		if o := Classify(tc.path, run.Repo.Module); o != tc.origin {
			t.Errorf("Classify(%q) = %s, want %s", tc.path, o, tc.origin)
		}
		if got := Link(run, tc.path, tc.line, tc.endLine); got != tc.want {
			t.Errorf("Link(%q, %d, %d) = %q, want %q", tc.path, tc.line, tc.endLine, got, tc.want)
		}
	}

	// Missing pieces give no URL.
	bare := &model.Run{Repo: model.Repo{Module: "github.com/lynxbase/lynxdb"}, Go: model.GoEnv{Version: "devel go1.28-abc123"}}
	for _, p := range []string{"github.com/lynxbase/lynxdb/pkg/vec/hash.go", "runtime/proc.go", "github.com/klauspost/compress@/zstd/enc.go"} {
		if got := Link(bare, p, 1, 0); got != "" {
			t.Errorf("Link(%q) without commit, GitHub repo or Go tag = %q, want none", p, got)
		}
	}
}

func TestLines(t *testing.T) {
	content := []byte("a\nb\r\nc\nd\n")
	for _, tc := range []struct {
		start, end int
		want       Snippet
	}{
		{2, 3, Snippet{Start: 2, Lines: []string{"b", "c"}, Total: 4}},
		{0, 0, Snippet{Start: 1, Lines: []string{"a", "b", "c", "d"}, Total: 4}},
		{3, 99, Snippet{Start: 3, Lines: []string{"c", "d"}, Total: 4}},
		{9, 12, Snippet{Start: 9, Lines: []string{}, Total: 4}},
	} {
		if got := Lines(content, tc.start, tc.end); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Lines(%d, %d) = %+v, want %+v", tc.start, tc.end, got, tc.want)
		}
	}
}
