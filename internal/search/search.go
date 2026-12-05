// Package search finds benchmarks, profile functions and commits of runs
// for a search query.
//
// Names are split into parts at separators, camel case and between letters
// and digits. A query word matches a name when it starts one of its parts, or
// when it can be cut into pieces that start parts in order (setadd finds
// HashSet128Add). Every word must match; filters narrow the result.
//
// A re: filter matches the displayed name: a benchmark name with or without
// its Benchmark prefix, a short function name with or without its package
// qualifier, a commit subject.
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
	ID   int    // the caller's own key, returned in hits
	Pkg  string // "pkg/colstore/tokenfilter"
	Name string // "BenchmarkPhrase/phrase"
	// File is the test file that declares the top-level Benchmark
	// function, "phrase_test.go"; empty when unknown.
	File   string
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
	// Corpus is the position of the document's corpus in the corpora
	// given to Search.
	Corpus int
	ID     int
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
	// bare is where the name starts in shown.text after a prefix the user
	// may leave out of a regular expression: Benchmark, or the package
	// qualifier of a function. Zero when there is none.
	bare int
}

type benchDoc struct {
	Benchmark
	doc // others[0] is the package path, others[1] the test file without _test.go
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
		others := []field{newField(b.Pkg)}
		if b.File != "" {
			others = append(others, newField(strings.TrimSuffix(b.File, "_test.go")))
		}
		d := doc{shown: newField(b.Name), others: others}
		if strings.HasPrefix(b.Name, "Benchmark") {
			d.bare = len("Benchmark")
		}
		c.benchmarks[i] = benchDoc{Benchmark: b, doc: d}
	}
	for i, f := range functions {
		c.functions[i] = funcDoc{
			Function: f,
			doc:      doc{shown: newSymbolField(f.Short), others: []field{newSymbolField(f.Name)}, bare: qualifierLen(f.Short)},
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

// qualifierLen returns the length of the package qualifier of a short
// function name with its dot: 4 for "vec.(*Hash).Add", 0 for a name without
// one such as "_cgo_topofstack" or "type:.eq.vec.key".
func qualifierLen(short string) int {
	if i := strings.IndexAny(short, ".[( :"); i > 0 && short[i] == '.' {
		return i + 1
	}
	return 0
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

// Search returns the documents of the corpora that match q: the count of
// every group and the best limit hits of each group in scope, best first. A
// query with an error, with suite:, or with neither words nor filters matches
// nothing; in: and repo: are ignored, the caller picks the corpora.
//
// Hits of all corpora are ranked together by how their words matched: the
// displayed name before other fields, then whole parts before prefixes before
// pieces, then fewer skipped parts. Ties go to benchmarks whose name has more
// parts equal to a word, then to shorter names; to functions with samples and
// the higher cum percentage; to newer commits; then to the earlier corpus.
func Search(corpora []*Corpus, q Query, scope Scope, limit int) Result {
	r := Result{Benchmarks: []Hit{}, Functions: []Hit{}, Commits: []Hit{}}
	if q.Error != "" || q.suite || (len(q.words) == 0 && len(q.Filters) == 0) {
		return r
	}
	m := &matcher{}
	var funcs, benches, commits []candidate
	for src, c := range corpora {
		f, holds := c.matchFunctions(m, &q, src)
		funcs = append(funcs, f...)
		benches = append(benches, c.matchBenchmarks(m, &q, holds, src)...)
		commits = append(commits, c.matchCommits(m, &q, src)...)
	}
	r.Counts = Counts{Benchmarks: len(benches), Functions: len(funcs), Commits: len(commits)}
	limit = max(limit, 0)
	if scope == ScopeAll || scope == ScopeBenchmarks {
		r.Benchmarks = benchmarkHits(corpora, m, &q, benches, limit)
	}
	if scope == ScopeAll || scope == ScopeFunctions {
		r.Functions = functionHits(corpora, m, &q, funcs, limit)
	}
	if scope == ScopeAll || scope == ScopeCommits {
		r.Commits = commitHits(corpora, m, &q, commits, limit)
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
	src   int // position of the corpus in the corpora searched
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

// matchesAll reports whether every regular expression matches the displayed
// name of d, with or without its bare prefix.
func (d *doc) matchesAll(res []*regexp.Regexp) bool {
	for _, re := range res {
		if !re.MatchString(d.shown.text) && (d.bare == 0 || !re.MatchString(d.shown.text[d.bare:])) {
			return false
		}
	}
	return true
}

// find returns the byte range of the first match of re in the displayed name
// of d, looked for in the name without its bare prefix when the whole name
// does not match; nil when neither does.
func (d *doc) find(re *regexp.Regexp) []int {
	if loc := re.FindStringIndex(d.shown.text); loc != nil {
		return loc
	}
	if d.bare == 0 {
		return nil
	}
	if loc := re.FindStringIndex(d.shown.text[d.bare:]); loc != nil {
		return []int{loc[0] + d.bare, loc[1] + d.bare}
	}
	return nil
}

// matchFunctions returns the functions that match q and, when q has func:
// filters, which benchmarks hold a function that matches them.
func (c *Corpus) matchFunctions(m *matcher, q *Query, src int) (cands []candidate, holds []bool) {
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
		if !keep || !m.all(&d.path, q.pkgs) || !d.matchesAll(q.res) {
			continue
		}
		if ws, ok := m.words(&d.doc, q.words); ok {
			cands = append(cands, candidate{src: src, i: i, score: fs.add(ws)})
		}
	}
	return cands, holds
}

func (c *Corpus) matchBenchmarks(m *matcher, q *Query, holds []bool, src int) []candidate {
	var cands []candidate
	for i := range c.benchmarks {
		d := &c.benchmarks[i]
		if holds != nil && !holds[i] {
			continue
		}
		if slices.ContainsFunc(q.is, func(ch Change) bool { return ch != d.Change }) {
			continue
		}
		if !m.all(&d.others[0], q.pkgs) || !d.matchesAll(q.res) {
			continue
		}
		if s, ok := m.words(&d.doc, q.words); ok {
			cands = append(cands, candidate{src: src, i: i, score: s, occ: d.shown.occurrences(q.words)})
		}
	}
	return cands
}

func (c *Corpus) matchCommits(m *matcher, q *Query, src int) []candidate {
	if len(q.is) > 0 || len(q.pkgs) > 0 || len(q.funcs) > 0 {
		return nil
	}
	var cands []candidate
	for i := range c.commits {
		d := &c.commits[i]
		if !d.matchesAll(q.res) {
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
			cands = append(cands, candidate{src: src, i: i, score: sum})
		}
	}
	return cands
}

func benchmarkHits(corpora []*Corpus, m *matcher, q *Query, cands []candidate, limit int) []Hit {
	slices.SortFunc(cands, func(a, b candidate) int {
		x, y := &corpora[a.src].benchmarks[a.i], &corpora[b.src].benchmarks[b.i]
		return cmp.Or(
			compareScores(a.score, b.score),
			cmp.Compare(b.occ, a.occ),
			cmp.Compare(len(x.Name), len(y.Name)),
			strings.Compare(x.Name, y.Name),
			strings.Compare(x.Pkg, y.Pkg),
			cmp.Compare(a.src, b.src),
			cmp.Compare(x.ID, y.ID),
		)
	})
	hits := make([]Hit, 0, min(limit, len(cands)))
	for _, cd := range cands[:min(limit, len(cands))] {
		d := &corpora[cd.src].benchmarks[cd.i]
		hits = append(hits, Hit{Corpus: cd.src, ID: d.ID, Matches: m.highlight(&d.doc, q.res, q.words)})
	}
	return hits
}

func functionHits(corpora []*Corpus, m *matcher, q *Query, cands []candidate, limit int) []Hit {
	slices.SortFunc(cands, func(a, b candidate) int {
		x, y := &corpora[a.src].functions[a.i], &corpora[b.src].functions[b.i]
		return cmp.Or(
			compareScores(a.score, b.score),
			cmp.Compare(min(len(y.Benchmarks), 1), min(len(x.Benchmarks), 1)),
			cmp.Compare(y.MaxCumPct, x.MaxCumPct),
			strings.Compare(x.Short, y.Short),
			strings.Compare(x.Name, y.Name),
			cmp.Compare(a.src, b.src),
			cmp.Compare(x.ID, y.ID),
		)
	})
	hits := make([]Hit, 0, min(limit, len(cands)))
	for _, cd := range cands[:min(limit, len(cands))] {
		d := &corpora[cd.src].functions[cd.i]
		hits = append(hits, Hit{Corpus: cd.src, ID: d.ID, Matches: m.highlight(&d.doc, q.res, q.funcs, q.words)})
	}
	return hits
}

func commitHits(corpora []*Corpus, m *matcher, q *Query, cands []candidate, limit int) []Hit {
	slices.SortFunc(cands, func(a, b candidate) int {
		x, y := &corpora[a.src].commits[a.i], &corpora[b.src].commits[b.i]
		return cmp.Or(
			compareScores(a.score, b.score),
			y.Date.Compare(x.Date),
			strings.Compare(x.SHA, y.SHA),
			cmp.Compare(a.src, b.src),
			cmp.Compare(x.ID, y.ID),
		)
	})
	hits := make([]Hit, 0, min(limit, len(cands)))
	for _, cd := range cands[:min(limit, len(cands))] {
		d := &corpora[cd.src].commits[cd.i]
		hits = append(hits, Hit{Corpus: cd.src, ID: d.ID, Matches: m.highlight(&d.doc, q.res, q.words)})
	}
	return hits
}

// highlight returns the ranges of the displayed name of d matched by the
// words and by the first match of each regular expression.
func (m *matcher) highlight(d *doc, res []*regexp.Regexp, words ...[]word) []Range {
	m.spans = m.spans[:0]
	for _, ws := range words {
		for i := range ws {
			m.match(&d.shown, &ws[i], true)
		}
	}
	for _, re := range res {
		if loc := d.find(re); loc != nil && loc[0] < loc[1] {
			m.spans = append(m.spans, span{loc[0], loc[1]})
		}
	}
	return m.ranges(d.shown.text)
}
