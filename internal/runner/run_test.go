package runner

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/model"
)

// A sub-benchmark name with a slash, as b.Run("And/Dense") gives, is a leaf
// and also a prefix of the leaf b.Run("And/Dense/ByRow").
const prefixLeaves = `package toy

import "testing"

var sink int

func BenchmarkOps(b *testing.B) {
	for _, name := range []string{"And/Dense", "Or/Sparse"} {
		b.Run(name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				sink += i
			}
		})
		b.Run(name+"/ByRow", func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				sink -= i
			}
		})
	}
}
`

// TestRunLeafThatPrefixesAnother checks that the call of a leaf measures
// that leaf alone, so each leaf has one call and one result in it.
func TestRunLeafThatPrefixesAnother(t *testing.T) {
	for _, tool := range []string{"git", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("no " + tool)
		}
	}
	repo := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module example.com/toy\n\ngo 1.22\n", "toy_test.go": prefixLeaves} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "toy"}} {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	out := filepath.Join(t.TempDir(), "bundle")
	if _, err := Run(context.Background(), Options{Repo: repo, Ref: "main", Out: out, Packages: []string{"./..."},
		Count: 2, Benchtime: "10x", Timeout: time.Minute, GitHub: "acme/toy"}); err != nil {
		t.Fatal(err)
	}

	var run model.Run
	var m model.Manifest
	for name, v := range map[string]any{"run.json": &run, "benchmarks.json": &m} {
		b, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for _, e := range m.Benchmarks {
		names = append(names, e.Name)
		raw, err := os.ReadFile(filepath.Join(out, e.Output))
		if err != nil {
			t.Fatal(err)
		}
		if other := otherResults(raw, e.Name, run.GOMAXPROCS); e.Status != model.EntryOK || len(other) > 0 {
			t.Errorf("%s: %s %s; its call also measured %q", e.Name, e.Status, e.Error, other)
		}
	}
	if got, want := strings.Join(names, ","), "BenchmarkOps/And/Dense,BenchmarkOps/And/Dense/ByRow,BenchmarkOps/Or/Sparse,BenchmarkOps/Or/Sparse/ByRow"; got != want {
		t.Errorf("benchmarks %s, want %s", got, want)
	}
	log, err := os.ReadFile(filepath.Join(out, "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "BenchmarkOps/And/Dense: -test.skip for BenchmarkOps/And/Dense/ByRow, each measured in a call of its own"; !strings.Contains(string(log), want) {
		t.Errorf("log.txt lacks %q", want)
	}
}
