package search

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

// syntheticCorpus builds a run of the size nsop expects: 150 benchmarks, 5000
// functions and 500 commits, named from a list of words seen in LynxDB.
func syntheticCorpus() *Corpus {
	words := strings.Fields("hash set add phrase slop prefix token filter index byte json batch pipeline default " +
		"encode decode merge sort scan block column store vec bitmap roaring compress zstd parse query plan exec " +
		"agg group count sum min max read write flush segment part wal replay span match append lookup")
	rng := rand.New(rand.NewPCG(1, 2))
	pick := func() string { return words[rng.IntN(len(words))] }
	title := func() string { s := pick(); return strings.ToUpper(s[:1]) + s[1:] }
	benchmarks := make([]Benchmark, 150)
	for i := range benchmarks {
		benchmarks[i] = Benchmark{
			ID:     i,
			Pkg:    "pkg/" + pick() + "/" + pick(),
			Name:   fmt.Sprintf("Benchmark%s%s%d/%s=%d", title(), title(), rng.IntN(256), pick(), 1<<rng.IntN(16)),
			File:   pick() + "_test.go",
			Change: Change(rng.IntN(4)),
		}
	}
	functions := make([]Function, 5000)
	for i := range functions {
		pkg := pick() + pick()
		short := fmt.Sprintf("%s.(*%s%s).%s%s", pkg, pick(), title(), pick(), title())
		uses := make([]int, rng.IntN(8))
		for j := range uses {
			uses[j] = rng.IntN(len(benchmarks))
		}
		functions[i] = Function{
			ID:         i,
			Name:       "github.com/lynxbase/lynxdb/pkg/" + pick() + "/" + short,
			Short:      short,
			MaxCumPct:  rng.Float64() * 100,
			Benchmarks: uses,
		}
	}
	commits := make([]Commit, 500)
	for i := range commits {
		commits[i] = Commit{
			ID:      i,
			SHA:     fmt.Sprintf("%040x", rng.Uint64()),
			Subject: fmt.Sprintf("%s %s %s in %s (#%d)", title(), pick(), pick(), pick(), i),
			Version: fmt.Sprintf("26.%d.%d.%d", 1+i%12, 1+i%3, i),
			Date:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour),
		}
	}
	return NewCorpus(benchmarks, functions, commits)
}

func BenchmarkSearch(b *testing.B) {
	c := syntheticCorpus()
	for _, query := range []string{"phrase", "setadd", "tokenfilter span", "phrase/slop", "pkg:store is:slower", "re:^hash", "x"} {
		q := Parse(query)
		b.Run(query, func(b *testing.B) {
			for b.Loop() {
				Search([]*Corpus{c}, q, ScopeAll, 3)
			}
		})
	}
}
