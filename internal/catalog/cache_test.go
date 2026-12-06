package catalog

import (
	"io/fs"
	"sync"
	"testing"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/stats"
)

// readSnapshot is testSnapshot with the files of every run read: no
// benchmarks and no functions.
func readSnapshot() *Snapshot {
	s := testSnapshot()
	for _, r := range s.Runs() {
		r.data.results.get(func() (*results, error) { return &results{Results: &model.Results{}}, nil })
		r.data.functions.get(func() (*model.FunctionIndex, error) { return nil, fs.ErrNotExist })
	}
	return s
}

func TestComparisonsBound(t *testing.T) {
	s := readSnapshot()
	c := &Catalog{comparisons: newLRU(2)}
	r1, r2, r3 := s.Resolve("r1"), s.Resolve("r2"), s.Resolve("r3")
	first, err := c.Compare(r1, r2)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := c.Compare(r1, r2); again != first {
		t.Error("a kept comparison was computed again")
	}
	c.Compare(r2, r3)
	c.Compare(r1, r3)
	again, err := c.Compare(r1, r2)
	if err != nil {
		t.Fatal(err)
	}
	if again == first {
		t.Error("the least recently used comparison was kept beyond the bound")
	}
	if len(again.Units) != len(first.Units) {
		t.Errorf("computed again: %d units, want %d", len(again.Units), len(first.Units))
	}

	// Callers that ask at once share one computation.
	var wg sync.WaitGroup
	got := make([]*stats.Comparison, 16)
	for i := range got {
		wg.Go(func() { got[i], _ = c.Compare(r3, r1) })
	}
	wg.Wait()
	for _, v := range got {
		if v != got[0] {
			t.Fatal("concurrent callers got different comparisons")
		}
	}
}

func TestCorporaBound(t *testing.T) {
	s := readSnapshot()
	c := &Catalog{comparisons: newLRU(maxComparisons), corpora: newLRU(2)}
	r3, n1, c1 := s.Resolve("r3"), s.Resolve("n1"), s.Resolve("c1")
	first, err := c.Corpus(s, c1)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := c.Corpus(s, c1); again != first {
		t.Error("a kept corpus was built again")
	}
	c.Corpus(s, r3)
	c.Corpus(s, n1)
	again, err := c.Corpus(s, c1)
	if err != nil {
		t.Fatal(err)
	}
	if again == first {
		t.Error("the least recently used corpus was kept beyond the bound")
	}
	if len(again.Commits) != len(first.Commits) || len(again.Commits) == 0 {
		t.Errorf("built again: %d commits, want %d", len(again.Commits), len(first.Commits))
	}

	// Callers that ask at once share one build.
	var wg sync.WaitGroup
	got := make([]*Corpus, 16)
	for i := range got {
		wg.Go(func() { got[i], _ = c.Corpus(s, r3) })
	}
	wg.Wait()
	for _, v := range got {
		if v != got[0] {
			t.Fatal("concurrent callers got different corpora")
		}
	}
}
