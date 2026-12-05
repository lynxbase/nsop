// Package search finds benchmarks, profile functions and commits of one run
// for a search query.
//
// Names are split into parts at separators, camel case and between letters
// and digits. A query word matches a name when it starts one of its parts, or
// when it can be cut into pieces that start parts in order (setadd finds
// HashSet128Add). Every word must match; filters narrow the result.
package search

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Change is how a benchmark changed against the previous run.
type Change int

const (
	ChangeNone          Change = iota // nothing to compare with
	ChangeInsignificant               // no significant change
	ChangeFaster
	ChangeSlower
)

// Benchmark is a benchmark of the run.
type Benchmark struct {
	ID     int      // the caller's own key, returned in hits
	Pkg    string   // "pkg/colstore/tokenfilter"
	Name   string   // "BenchmarkPhrase/phrase"
	Files  []string // test files of the package, "phrase_test.go"
	Change Change
}

// Function is a function of the run's profiles or captured source.
type Function struct {
	ID int // the caller's own key, returned in hits
	// Name is the full symbol,
	// "github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter.(*phrase).appendMatches".
	Name string
	// Short is the name as displayed, "tokenfilter.(*phrase).appendMatches".
	Short     string
	MaxCumPct float64
	// Benchmarks holds the positions in the benchmarks given to NewCorpus
	// whose profiles hold the function; empty for a function with no samples.
	Benchmarks []int
}

// Commit is a commit of the run's history.
type Commit struct {
	ID      int // the caller's own key, returned in hits
	SHA     string
	Subject string // as in the changelog
	Version string // the release it first shipped in; empty when none yet
	Date    time.Time
}

// Scope names the groups whose hits Search returns.
type Scope string

const (
	ScopeAll        Scope = "all"
	ScopeBenchmarks Scope = "benchmarks"
	ScopeFunctions  Scope = "functions"
	ScopeCommits    Scope = "commits"
)

// Result is the outcome of a search.
type Result struct {
	// Counts are the numbers of matching documents in every group,
	// whatever the scope.
	Counts     Counts
	Benchmarks []Hit
	Functions  []Hit
	Commits    []Hit
}

type Counts struct {
	Benchmarks, Functions, Commits int
}

// Hit is one matching document.
type Hit struct {
	ID int
	// Matches are the matched ranges of the displayed string: the name of a
	// benchmark, the short name of a function, the subject of a commit.
	// Empty when the document matched through another field only.
	Matches []Range
}

// Corpus holds the documents of one run, prepared for searching. It is not
// changed after NewCorpus and is safe for concurrent use.
type Corpus struct {
	benchmarks []benchDoc
	functions  []funcDoc
	commits    []commitDoc
}

// doc is what words match: the displayed name first, other fields after it.
type doc struct {
	shown  field
	others []field
}

type benchDoc struct {
	Benchmark
	doc // others[0] is the package path, the rest are test files without _test.go
}

type funcDoc struct {
	Function
	doc  // others[0] is the full symbol
	path field
}

type commitDoc struct {
	Commit
	doc // others[0] is the version
	sha string
}

// NewCorpus prepares the documents of a run for searching.
func NewCorpus(benchmarks []Benchmark, functions []Function, commits []Commit) *Corpus {
	c := &Corpus{
		benchmarks: make([]benchDoc, len(benchmarks)),
		functions:  make([]funcDoc, len(functions)),
		commits:    make([]commitDoc, len(commits)),
	}
	for i, b := range benchmarks {
		others := make([]field, 0, 1+len(b.Files))
		others = append(others, newField(b.Pkg))
		for _, f := range b.Files {
			others = append(others, newField(strings.TrimSuffix(f, "_test.go")))
		}
		c.benchmarks[i] = benchDoc{Benchmark: b, doc: doc{shown: newField(b.Name), others: others}}
	}
	for i, f := range functions {
		c.functions[i] = funcDoc{
			Function: f,
			doc:      doc{shown: newSymbolField(f.Short), others: []field{newSymbolField(f.Name)}},
			path:     newField(importPath(f.Name)),
		}
	}
	for i, cm := range commits {
		c.commits[i] = commitDoc{
			Commit: cm,
			doc:    doc{shown: newField(cm.Subject), others: []field{newField(cm.Version)}},
			sha:    strings.ToLower(cm.SHA),
		}
	}
	return c
}

// importPath returns the package path of a full symbol: everything before the
// first dot after the last slash, not counting type arguments and receivers.
func importPath(sym string) string {
	end := len(sym)
	if i := strings.IndexAny(sym, "[("); i >= 0 {
		end = i
	}
	slash := strings.LastIndexByte(sym[:end], '/')
	if dot := strings.IndexByte(sym[slash+1:end], '.'); dot >= 0 {
		return sym[:slash+1+dot]
	}
	return sym[:end]
}

// Search returns the documents that match q: the count of every group and the
// best limit hits of each group in scope, best first. A query with an error,
// with suite:, or with neither words nor filters matches nothing; in: is
// ignored.
//
// Hits are ranked by how their words matched: the displayed name before other
// fields, then whole parts before prefixes before pieces, then fewer skipped
// parts. Ties go to benchmarks whose name has more parts equal to a word, then
// to shorter names; to functions with samples and the higher cum
// percentage; to newer commits.
func (c *Corpus) Search(q Query, scope Scope, limit int) Result {
	r := Result{Benchmarks: []Hit{}, Functions: []Hit{}, Commits: []Hit{}}
	if q.Error != "" || q.suite || (len(q.words) == 0 && len(q.Filters) == 0) {
		return r
	}
	m := &matcher{}
	funcs, holds := c.matchFunctions(m, &q)
	benches := c.matchBenchmarks(m, &q, holds)
	commits := c.matchCommits(m, &q)
	r.Counts = Counts{Benchmarks: len(benches), Functions: len(funcs), Commits: len(commits)}
	limit = max(limit, 0)
	if scope == ScopeAll || scope == ScopeBenchmarks {
		r.Benchmarks = c.benchmarkHits(m, &q, benches, limit)
	}
	if scope == ScopeAll || scope == ScopeFunctions {
		r.Functions = c.functionHits(m, &q, funcs, limit)
	}
	if scope == ScopeAll || scope == ScopeCommits {
		r.Commits = c.commitHits(m, &q, commits, limit)
	}
	return r
}

// score sums how the words of a query matched one document; smaller is better.
type score struct {
	other int // words matched outside the displayed name
	kind  int // sum of the match kinds
	skips int
}

func (s score) add(t score) score {
	return score{other: s.other + t.other, kind: s.kind + t.kind, skips: s.skips + t.skips}
}

func compareScores(a, b score) int {
	return cmp.Or(cmp.Compare(a.other, b.other), cmp.Compare(a.kind, b.kind), cmp.Compare(a.skips, b.skips))
}

type candidate struct {
	i     int // position in the corpus group
	score score
	occ   int // parts of a benchmark name equal to a word
}

// word returns the best match of w in the fields of d.
func (m *matcher) word(d *doc, w *word) (score, bool) {
	if kind, skips, ok := m.match(&d.shown, w, false); ok {
		return score{kind: kind, skips: skips}, true
	}
	var best score
	found := false
	for i := range d.others {
		if kind, skips, ok := m.match(&d.others[i], w, false); ok {
			s := score{other: 1, kind: kind, skips: skips}
			if !found || compareScores(s, best) < 0 {
				best, found = s, true
			}
		}
	}
	return best, found
}

// words reports whether every word matches d, and the sum of their scores.
func (m *matcher) words(d *doc, words []word) (score, bool) {
	var sum score
	for i := range words {
		s, ok := m.word(d, &words[i])
		if !ok {
			return score{}, false
		}
		sum = sum.add(s)
	}
	return sum, true
}

// all reports whether every word matches f.
func (m *matcher) all(f *field, words []word) bool {
	for i := range words {
		if _, _, ok := m.match(f, &words[i], false); !ok {
			return false
		}
	}
	return true
}

func matchesAll(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if !re.MatchString(s) {
			return false
		}
	}
	return true
}

// matchFunctions returns the functions that match q and, when q has func:
// filters, which benchmarks hold a function that matches them.
func (c *Corpus) matchFunctions(m *matcher, q *Query) (cands []candidate, holds []bool) {
	keep := len(q.is) == 0
	if len(q.funcs) > 0 {
		holds = make([]bool, len(c.benchmarks))
	} else if !keep {
		return nil, nil
	}
	for i := range c.functions {
		d := &c.functions[i]
		fs, ok := m.words(&d.doc, q.funcs)
		if !ok {
			continue
		}
		if holds != nil {
			for _, b := range d.Benchmarks {
				holds[b] = true
			}
		}
		if !keep || !m.all(&d.path, q.pkgs) || !matchesAll(q.res, d.Short) {
			continue
		}
		if ws, ok := m.words(&d.doc, q.words); ok {
			cands = append(cands, candidate{i: i, score: fs.add(ws)})
		}
	}
	return cands, holds
}

func (c *Corpus) matchBenchmarks(m *matcher, q *Query, holds []bool) []candidate {
	var cands []candidate
	for i := range c.benchmarks {
		d := &c.benchmarks[i]
		if holds != nil && !holds[i] {
			continue
		}
		if slices.ContainsFunc(q.is, func(ch Change) bool { return ch != d.Change }) {
			continue
		}
		if !m.all(&d.others[0], q.pkgs) || !matchesAll(q.res, d.Name) {
			continue
		}
		if s, ok := m.words(&d.doc, q.words); ok {
			cands = append(cands, candidate{i: i, score: s, occ: d.shown.occurrences(q.words)})
		}
	}
	return cands
}

func (c *Corpus) matchCommits(m *matcher, q *Query) []candidate {
	if len(q.is) > 0 || len(q.pkgs) > 0 || len(q.funcs) > 0 {
		return nil
	}
	var cands []candidate
	for i := range c.commits {
		d := &c.commits[i]
		if !matchesAll(q.res, d.Subject) {
			continue
		}
		var sum score
		ok := true
		for j := range q.words {
			w := &q.words[j]
			s, found := m.word(&d.doc, w)
			if w.hash != "" && strings.HasPrefix(d.sha, w.hash) {
				h := score{kind: kindPrefix, other: 1}
				if !found || compareScores(h, s) < 0 {
					s, found = h, true
				}
			}
			if !found {
				ok = false
				break
			}
			sum = sum.add(s)
		}
		if ok {
			cands = append(cands, candidate{i: i, score: sum})
		}
	}
	return cands
}

func (c *Corpus) benchmarkHits(m *matcher, q *Query, cands []candidate, limit int) []Hit {
	slices.SortFunc(cands, func(a, b candidate) int {
		x, y := &c.benchmarks[a.i], &c.benchmarks[b.i]
		return cmp.Or(
			compareScores(a.score, b.score),
			cmp.Compare(b.occ, a.occ),
			cmp.Compare(len(x.Name), len(y.Name)),
			strings.Compare(x.Name, y.Name),
			strings.Compare(x.Pkg, y.Pkg),
			cmp.Compare(x.ID, y.ID),
		)
	})
	hits := make([]Hit, 0, min(limit, len(cands)))
	for _, cd := range cands[:min(limit, len(cands))] {
		d := &c.benchmarks[cd.i]
		hits = append(hits, Hit{ID: d.ID, Matches: m.highlight(&d.shown, q.res, q.words)})
	}
	return hits
}

func (c *Corpus) functionHits(m *matcher, q *Query, cands []candidate, limit int) []Hit {
	slices.SortFunc(cands, func(a, b candidate) int {
		x, y := &c.functions[a.i], &c.functions[b.i]
		return cmp.Or(
			compareScores(a.score, b.score),
			cmp.Compare(min(len(y.Benchmarks), 1), min(len(x.Benchmarks), 1)),
			cmp.Compare(y.MaxCumPct, x.MaxCumPct),
			strings.Compare(x.Short, y.Short),
			strings.Compare(x.Name, y.Name),
			cmp.Compare(x.ID, y.ID),
		)
	})
	hits := make([]Hit, 0, min(limit, len(cands)))
	for _, cd := range cands[:min(limit, len(cands))] {
		d := &c.functions[cd.i]
		hits = append(hits, Hit{ID: d.ID, Matches: m.highlight(&d.shown, q.res, q.funcs, q.words)})
	}
	return hits
}

func (c *Corpus) commitHits(m *matcher, q *Query, cands []candidate, limit int) []Hit {
	slices.SortFunc(cands, func(a, b candidate) int {
		x, y := &c.commits[a.i], &c.commits[b.i]
		return cmp.Or(
			compareScores(a.score, b.score),
			y.Date.Compare(x.Date),
			strings.Compare(x.SHA, y.SHA),
			cmp.Compare(x.ID, y.ID),
		)
	})
	hits := make([]Hit, 0, min(limit, len(cands)))
	for _, cd := range cands[:min(limit, len(cands))] {
		d := &c.commits[cd.i]
		hits = append(hits, Hit{ID: d.ID, Matches: m.highlight(&d.shown, q.res, q.words)})
	}
	return hits
}

// highlight returns the ranges of f matched by the words and by the first
// match of each regular expression.
func (m *matcher) highlight(f *field, res []*regexp.Regexp, words ...[]word) []Range {
	m.spans = m.spans[:0]
	for _, ws := range words {
		for i := range ws {
			m.match(f, &ws[i], true)
		}
	}
	for _, re := range res {
		if loc := re.FindStringIndex(f.text); loc != nil && loc[0] < loc[1] {
			m.spans = append(m.spans, span{loc[0], loc[1]})
		}
	}
	return m.ranges(f.text)
}
