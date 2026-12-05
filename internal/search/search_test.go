package search

import (
	"reflect"
	"testing"
	"time"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		name   string
		symbol bool
		parts  []string
	}{
		{"BenchmarkHashSet128Add/distinct=4096/one_by_one", false, []string{"Benchmark", "Hash", "Set", "128", "Add", "distinct", "4096", "one", "by", "one"}},
		{"github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter.(*phrase).appendMatches", true, []string{"github", "com", "lynxbase", "lynxdb", "pkg", "colstore", "tokenfilter", "phrase", "append", "Matches"}},
		{"internal/bytealg.IndexByte", true, []string{"internal", "bytealg", "Index", "Byte"}},
		{"pkg.Func[go.shape.int]", false, []string{"pkg", "Func", "go", "shape", "int"}},
		{"pkg.Func[go.shape.int]", true, []string{"pkg", "Func"}},
		{"pkg.Func[...].func1", true, []string{"pkg", "Func", "func", "1"}},
		{"pkg.Pair[go.shape.int,go.shape.[]uint8].Get", true, []string{"pkg", "Pair", "Get"}},
		{"BenchmarkDefaultPipeline_JSONBatch100", false, []string{"Benchmark", "Default", "Pipeline", "JSON", "Batch", "100"}},
		{"HTTPServer.ServeHTTP", true, []string{"HTTP", "Server", "Serve", "HTTP"}},
		{"Größe 🚀 x", false, []string{"Größe", "x"}},
	}
	for _, tt := range tests {
		f := newField(tt.name)
		if tt.symbol {
			f = newSymbolField(tt.name)
		}
		var got []string
		for _, p := range f.parts {
			got = append(got, tt.name[p.start:p.end])
		}
		if !reflect.DeepEqual(got, tt.parts) {
			t.Errorf("newField(%q) parts = %q, want %q", tt.name, got, tt.parts)
		}
	}
}

func TestMatch(t *testing.T) {
	const hashSet = "BenchmarkHashSet128Add/distinct=4096/one_by_one"
	const appendMatches = "github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter.(*phrase).appendMatches"
	tests := []struct {
		word, name string
		ok         bool
		kind       int
		skips      int
		ranges     []Range
	}{
		{"setadd", hashSet, true, kindPieces, 1, []Range{{13, 16}, {19, 22}}},
		{"SetAdd", hashSet, true, kindPieces, 1, []Range{{13, 16}, {19, 22}}},
		{"set128add", hashSet, true, kindPieces, 0, []Range{{13, 22}}},
		{"hashset", hashSet, true, kindPieces, 0, []Range{{9, 16}}},
		{"seta", hashSet, true, kindPieces, 1, []Range{{13, 16}, {19, 20}}},
		{"distinct=4096", hashSet, true, kindWhole, 0, []Range{{23, 31}, {32, 36}}},
		{"distinct=40", hashSet, true, kindPrefix, 0, []Range{{23, 31}, {32, 34}}},
		{"hash/one", hashSet, true, kindWhole, 5, []Range{{9, 13}, {37, 40}}},
		{"phrase", "BenchmarkPhrase/phrase", true, kindWhole, 0, []Range{{9, 15}}},
		{"phr", "BenchmarkPhrase/slop", true, kindPrefix, 0, []Range{{9, 12}}},
		{"phrase/slop", "BenchmarkPhrase/slop", true, kindWhole, 0, []Range{{9, 15}, {16, 20}}},
		{"jsonb", "BenchmarkDefaultPipeline_JSONBatch100", true, kindPieces, 0, []Range{{25, 30}}},
		{"jsonbatch100", "BenchmarkDefaultPipeline_JSONBatch100", true, kindPieces, 0, []Range{{25, 37}}},
		{"colstore.tokenfilter", appendMatches, true, kindWhole, 0, []Range{{31, 39}, {40, 51}}},
		{"lynxdb/tokenfilter", appendMatches, true, kindWhole, 2, []Range{{20, 26}, {40, 51}}},
		{"(*phrase).append", appendMatches, true, kindWhole, 0, []Range{{54, 60}, {62, 68}}},
		{"istanbul", "İstanbul", true, kindWhole, 0, []Range{{0, 8}}},
		{"ash", "BenchmarkHash", false, 0, 0, nil},
		{"sa", hashSet, false, 0, 0, nil},
		{"ex", "internal/bytealg.IndexByte", false, 0, 0, nil},
		{"spanx", "tokenfilter.(*phrase).span", false, 0, 0, nil},
		{"addset", hashSet, false, 0, 0, nil},
		{"slop/phrase", "BenchmarkPhrase/slop", false, 0, 0, nil},
		{"setxadd", hashSet, false, 0, 0, nil},
	}
	for _, tt := range tests {
		w, _ := newWord(tt.word)
		f := newField(tt.name)
		var m matcher
		kind, skips, ok := m.match(&f, &w, true)
		if ok != tt.ok {
			t.Errorf("%q in %q: ok = %v, want %v", tt.word, tt.name, ok, tt.ok)
			continue
		}
		if !ok {
			continue
		}
		if kind != tt.kind || skips != tt.skips {
			t.Errorf("%q in %q: kind %d skips %d, want kind %d skips %d", tt.word, tt.name, kind, skips, tt.kind, tt.skips)
		}
		if got := m.ranges(f.text); !reflect.DeepEqual(got, tt.ranges) {
			t.Errorf("%q in %q: ranges %v, want %v", tt.word, tt.name, got, tt.ranges)
		}
	}
}

// IDs in the test corpus are positions plus 100, so that a test notices when
// a position is returned in place of an ID.
const (
	bSlop = 100 + iota
	bPrefix
	bPhrase
	bHashSet
	bPipeline
	bPhrasesIndex
	bSpan
	bWords
)

const (
	fSpan = 100 + iota
	fAppendMatches
	fPhrase
	fIndexByte
	fHashSetAdd
	fMallocgc
	fMap
	fHash128
)

const (
	cMatchPhrases = 100 + iota
	cGrosse
	cHashSet
)

func testCorpus() *Corpus {
	const tf = "pkg/colstore/tokenfilter"
	benchmarks := []Benchmark{
		{ID: bSlop, Pkg: tf, Name: "BenchmarkPhrase/slop", File: "phrase_test.go", Change: ChangeFaster},
		{ID: bPrefix, Pkg: tf, Name: "BenchmarkPhrase/prefix", File: "phrase_test.go", Change: ChangeFaster},
		{ID: bPhrase, Pkg: tf, Name: "BenchmarkPhrase/phrase", File: "phrase_test.go", Change: ChangeInsignificant},
		{ID: bHashSet, Pkg: "pkg/vec", Name: "BenchmarkHashSet128Add/distinct=4096/one_by_one", File: "hash_test.go", Change: ChangeSlower},
		{ID: bPipeline, Pkg: "pkg/pipeline", Name: "BenchmarkDefaultPipeline_JSONBatch100", File: "pipeline_test.go"},
		{ID: bPhrasesIndex, Pkg: tf, Name: "BenchmarkPhrasesIndex", File: "phrase_test.go", Change: ChangeInsignificant},
		{ID: bSpan, Pkg: tf, Name: "BenchmarkSpan", File: "phrase_test.go", Change: ChangeSlower},
		// Declared in another file of the package of phrase_test.go.
		{ID: bWords, Pkg: tf, Name: "BenchmarkWords/ascii", File: "words_test.go"},
	}
	const mod = "github.com/lynxbase/lynxdb/"
	functions := []Function{
		{ID: fSpan, Name: mod + tf + ".(*phrase).span", Short: "tokenfilter.(*phrase).span", MaxCumPct: 20.8, Benchmarks: []int{0, 1, 2}},
		{ID: fAppendMatches, Name: mod + tf + ".(*phrase).appendMatches", Short: "tokenfilter.(*phrase).appendMatches", MaxCumPct: 95.3, Benchmarks: []int{0, 1, 2}},
		{ID: fPhrase, Name: mod + tf + ".Phrase", Short: "tokenfilter.Phrase"},
		{ID: fIndexByte, Name: "internal/bytealg.IndexByte", Short: "bytealg.IndexByte", MaxCumPct: 12, Benchmarks: []int{2, 3}},
		{ID: fHashSetAdd, Name: mod + "pkg/vec.(*HashSet128).Add", Short: "vec.(*HashSet128).Add", MaxCumPct: 80, Benchmarks: []int{3}},
		{ID: fMallocgc, Name: "runtime.mallocgc", Short: "runtime.mallocgc", MaxCumPct: 30, Benchmarks: []int{3, 4}},
		{ID: fMap, Name: mod + "pkg/pipeline.Map[go.shape.int]", Short: "pipeline.Map[go.shape.int]", MaxCumPct: 50, Benchmarks: []int{4}},
		{ID: fHash128, Name: mod + "pkg/vec.Hash128", Short: "vec.Hash128"},
	}
	commits := []Commit{
		{ID: cMatchPhrases, SHA: "8f35eee0c1d2", Subject: "Match phrases by their words in order and accept slop (#232)", Version: "26.12.1.106", Date: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)},
		{ID: cGrosse, SHA: "3e1d0a2aa", Subject: "Speed up 🚀 Größe parsing for phrase", Date: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)},
		{ID: cHashSet, SHA: "a2d41b9ff", Subject: "Add HashSet128 for distinct counts", Version: "26.11.1.896", Date: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)},
	}
	return NewCorpus(benchmarks, functions, commits)
}

func ids(hits []Hit) []int {
	out := []int{}
	for _, h := range hits {
		out = append(out, h.ID)
	}
	return out
}

func TestSearchPhrase(t *testing.T) {
	c := testCorpus()
	r := Search([]*Corpus{c}, Parse("phrase"), ScopeAll, 3)
	if want := (Counts{Benchmarks: 5, Functions: 3, Commits: 2}); r.Counts != want {
		t.Errorf("counts = %+v, want %+v", r.Counts, want)
	}
	if got, want := ids(r.Benchmarks), []int{bPhrase, bSlop, bPrefix}; !reflect.DeepEqual(got, want) {
		t.Errorf("benchmarks = %v, want %v", got, want)
	}
	if got, want := r.Benchmarks[0].Matches, []Range{{9, 15}}; !reflect.DeepEqual(got, want) {
		t.Errorf("BenchmarkPhrase/phrase matches = %v, want %v", got, want)
	}
	if got, want := ids(r.Functions), []int{fAppendMatches, fSpan, fPhrase}; !reflect.DeepEqual(got, want) {
		t.Errorf("functions = %v, want %v", got, want)
	}
	if got, want := r.Functions[0].Matches, []Range{{14, 20}}; !reflect.DeepEqual(got, want) {
		t.Errorf("(*phrase).appendMatches matches = %v, want %v", got, want)
	}
	if got, want := ids(r.Commits), []int{cGrosse, cMatchPhrases}; !reflect.DeepEqual(got, want) {
		t.Errorf("commits = %v, want %v", got, want)
	}
	// The emoji takes two UTF-16 units.
	if got, want := r.Commits[0].Matches, []Range{{30, 36}}; !reflect.DeepEqual(got, want) {
		t.Errorf("non-ASCII subject matches = %v, want %v", got, want)
	}
	if got, want := r.Commits[1].Matches, []Range{{6, 12}}; !reflect.DeepEqual(got, want) {
		t.Errorf("subject matches = %v, want %v", got, want)
	}

	all := Search([]*Corpus{c}, Parse("phrase"), ScopeBenchmarks, 10)
	// A prefix in the name ranks before a whole part in a file name.
	if got, want := ids(all.Benchmarks), []int{bPhrase, bSlop, bPrefix, bPhrasesIndex, bSpan}; !reflect.DeepEqual(got, want) {
		t.Errorf("all benchmarks = %v, want %v", got, want)
	}
	if m := all.Benchmarks[4].Matches; len(m) != 0 {
		t.Errorf("BenchmarkSpan matched through its file, matches = %v, want none", m)
	}
	if all.Counts != r.Counts || len(all.Functions) != 0 || len(all.Commits) != 0 {
		t.Errorf("scope benchmarks: counts %+v, %d functions, %d commits; want the same counts and no other hits", all.Counts, len(all.Functions), len(all.Commits))
	}
}

func TestSearch(t *testing.T) {
	c := testCorpus()
	tests := []struct {
		query      string
		benchmarks []int
		functions  []int
		commits    []int
	}{
		{"", []int{}, []int{}, []int{}},
		{"/", []int{}, []int{}, []int{}},
		{"phr slop", []int{bSlop}, []int{}, []int{cMatchPhrases}},
		{"setadd", []int{bHashSet}, []int{fHashSetAdd}, []int{}},
		{"tokenfilter span", []int{bSpan}, []int{fSpan}, []int{}},
		{"lynxdb vec", []int{}, []int{fHashSetAdd, fHash128}, []int{}},
		{"pkg:tokenfilter", []int{bSpan, bSlop, bWords, bPhrasesIndex, bPhrase, bPrefix}, []int{fAppendMatches, fSpan, fPhrase}, []int{}},
		{"pkg:colstore phrase", []int{bPhrase, bSlop, bPrefix, bPhrasesIndex, bSpan}, []int{fAppendMatches, fSpan, fPhrase}, []int{}},
		{"pkg:vec", []int{bHashSet}, []int{fHashSetAdd, fHash128}, []int{}},
		{"func:span", []int{bSlop, bPhrase, bPrefix}, []int{fSpan}, []int{}},
		{"func:indexbyte", []int{bPhrase, bHashSet}, []int{fIndexByte}, []int{}},
		{"func:map", []int{bPipeline}, []int{fMap}, []int{}},
		{"func:map shape", []int{}, []int{}, []int{}},
		{"func:indexbyte hash", []int{bHashSet}, []int{}, []int{}},
		{"is:slower", []int{bSpan, bHashSet}, []int{}, []int{}},
		{"is:faster phrase", []int{bSlop, bPrefix}, []int{}, []int{}},
		{"is:faster is:slower", []int{}, []int{}, []int{}},
		{"is:bogus phrase", []int{}, []int{}, []int{}},
		{"re:^BenchmarkPhrase/(slop|prefix)$", []int{bSlop, bPrefix}, []int{}, []int{}},
		{"re:Hash", []int{bHashSet}, []int{fHashSetAdd, fHash128}, []int{cHashSet}},
		// The Benchmark prefix and the package qualifier may be left out,
		// a receiver may not.
		{"re:^Hash", []int{bHashSet}, []int{fHash128}, []int{}},
		{"re:^BenchmarkHash", []int{bHashSet}, []int{}, []int{}},
		{`re:^vec\.Hash`, []int{}, []int{fHash128}, []int{}},
		{`re:^\(\*HashSet`, []int{}, []int{fHashSetAdd}, []int{}},
		{"re:^Add", []int{}, []int{}, []int{cHashSet}},
		{`re:"in order"`, []int{}, []int{}, []int{cMatchPhrases}},
		{"re:( phrase", []int{}, []int{}, []int{}},
		{"suite:jsonbench phrase", []int{}, []int{}, []int{}},
		{"in:26.12.1.106 setadd", []int{bHashSet}, []int{fHashSetAdd}, []int{}},
		{"8f35", []int{}, []int{}, []int{cMatchPhrases}},
		{"8f3", []int{}, []int{}, []int{}},
		{"26.12", []int{}, []int{}, []int{cMatchPhrases}},
		{"distinct=4096", []int{bHashSet}, []int{}, []int{}},
		{"jsonb", []int{bPipeline}, []int{}, []int{}},
		{"test", []int{}, []int{}, []int{}},
		{"go", []int{}, []int{}, []int{}},
		{"ash", []int{}, []int{}, []int{}},
	}
	for _, tt := range tests {
		r := Search([]*Corpus{c}, Parse(tt.query), ScopeAll, 100)
		got := [][]int{ids(r.Benchmarks), ids(r.Functions), ids(r.Commits)}
		want := [][]int{tt.benchmarks, tt.functions, tt.commits}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got benchmarks, functions, commits %v, want %v", tt.query, got, want)
		}
		counts := Counts{len(r.Benchmarks), len(r.Functions), len(r.Commits)}
		if r.Counts != counts {
			t.Errorf("%q: counts %+v, want %+v", tt.query, r.Counts, counts)
		}
	}

	r := Search([]*Corpus{c}, Parse("in:26.12.1.106"), ScopeAll, 0)
	if want := (Counts{8, 8, 3}); r.Counts != want {
		t.Errorf("in: alone: counts %+v, want everything, %+v", r.Counts, want)
	}
}

func TestSearchCorpora(t *testing.T) {
	a := NewCorpus([]Benchmark{{ID: 0, Pkg: "scan", Name: "BenchmarkPhrases"}, {ID: 1, Pkg: "scan", Name: "BenchmarkLines"}}, nil, nil)
	b := NewCorpus([]Benchmark{{ID: 0, Pkg: "cache", Name: "BenchmarkGet"}, {ID: 1, Pkg: "cache", Name: "BenchmarkPhrase"}}, nil, nil)
	r := Search([]*Corpus{a, b}, Parse("phrase"), ScopeAll, 10)
	// A whole part in the second corpus ranks before a prefix in the first.
	want := []Hit{{Corpus: 1, ID: 1, Matches: []Range{{9, 15}}}, {Corpus: 0, ID: 0, Matches: []Range{{9, 15}}}}
	if !reflect.DeepEqual(r.Benchmarks, want) || r.Counts.Benchmarks != 2 {
		t.Errorf("benchmarks = %+v, count %d; want %+v, 2", r.Benchmarks, r.Counts.Benchmarks, want)
	}
	if r := Search([]*Corpus{a, b}, Parse("phrase"), ScopeAll, 1); len(r.Benchmarks) != 1 || r.Benchmarks[0].Corpus != 1 {
		t.Errorf("limit 1: benchmarks = %+v, want the one of the second corpus", r.Benchmarks)
	}
}

func TestSearchRanges(t *testing.T) {
	c := testCorpus()
	tests := []struct {
		query string
		scope Scope
		want  []Range
	}{
		{"re:Phrase/s phrase", ScopeBenchmarks, []Range{{9, 17}}},
		{"re:^Hash", ScopeBenchmarks, []Range{{9, 13}}},
		{"re:^Hash", ScopeFunctions, []Range{{4, 8}}},
		{`re:^vec\.Hash`, ScopeFunctions, []Range{{0, 8}}},
		{"func:append tokenfilter", ScopeFunctions, []Range{{0, 11}, {22, 28}}},
		{"lynxdb vec", ScopeFunctions, []Range{{0, 3}}},
		{"8f35", ScopeCommits, []Range{}},
		{"größe up", ScopeCommits, []Range{{6, 8}, {12, 17}}},
	}
	for _, tt := range tests {
		r := Search([]*Corpus{c}, Parse(tt.query), tt.scope, 1)
		hits := append(append(r.Benchmarks, r.Functions...), r.Commits...)
		if len(hits) != 1 {
			t.Errorf("%q: %d hits, want 1", tt.query, len(hits))
			continue
		}
		if !reflect.DeepEqual(hits[0].Matches, tt.want) {
			t.Errorf("%q: matches %v, want %v", tt.query, hits[0].Matches, tt.want)
		}
	}
}

func TestRanking(t *testing.T) {
	c := NewCorpus([]Benchmark{
		{ID: 0, Pkg: "pkg/a", Name: "BenchmarkHashSet128Add"}, // pieces, one part skipped
		{ID: 1, Pkg: "pkg/a", Name: "BenchmarkSetAdd"},        // pieces
		{ID: 2, Pkg: "pkg/a", Name: "BenchmarkSetadder"},      // prefix of a part
		{ID: 3, Pkg: "pkg/setadd", Name: "BenchmarkOther"},    // whole part, in the package path
		{ID: 4, Pkg: "pkg/a", Name: "BenchmarkSetadd/long"},   // whole part, longer name
		{ID: 5, Pkg: "pkg/a", Name: "BenchmarkSetadd"},        // whole part
	}, []Function{
		{ID: 0, Name: "p.setAdd", Short: "p.setAdd"},
		{ID: 1, Name: "p.setAddFast", Short: "p.setAddFast", MaxCumPct: 1, Benchmarks: []int{0}},
		{ID: 2, Name: "p.setAddSlow", Short: "p.setAddSlow", MaxCumPct: 9, Benchmarks: []int{0}},
	}, []Commit{
		{ID: 0, SHA: "aaaa", Subject: "Set add in a", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 1, SHA: "bbbb", Subject: "Set add in b", Date: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		{ID: 2, SHA: "cccc", Subject: "Set add in c", Date: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
	})
	r := Search([]*Corpus{c}, Parse("setadd"), ScopeAll, 10)
	if got, want := ids(r.Benchmarks), []int{5, 4, 2, 1, 0, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("benchmarks = %v, want %v", got, want)
	}
	if got, want := ids(r.Functions), []int{2, 1, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("functions = %v, want %v", got, want)
	}
	if got, want := ids(r.Commits), []int{1, 2, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("commits = %v, want %v", got, want)
	}
}
