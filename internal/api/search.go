package api

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/search"
	"github.com/lynxbase/nsop/internal/stats"
)

const (
	defaultSearchLimit = 20
	maxSearchLimit     = 1000
)

var searchScopes = map[string]search.Scope{
	"all":        search.ScopeAll,
	"benchmarks": search.ScopeBenchmarks,
	"functions":  search.ScopeFunctions,
	"commits":    search.ScopeCommits,
	// Systems are searched by the client; the server only counts.
	"systems": "systems",
}

// search runs a query over the repositories in scope: those whose slug
// holds a repo: filter of the query, else those of the repo parameter, else
// all. It searches the run of the query's in: filter or the in parameter,
// else the default run of each repository in scope.
func (s *Server) search(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	query := r.URL.Query()
	q := query.Get("q")
	scopeName := cmp.Or(query.Get("scope"), "all")
	scope, ok := searchScopes[scopeName]
	if !ok {
		return badRequest("bad parameter scope: %q is not one of all, benchmarks, functions, commits, systems", scopeName)
	}
	limit, hasLimit, err := intParam(r, "limit")
	if err != nil {
		return err
	}
	if !hasLimit {
		limit = defaultSearchLimit
	}
	if limit < 0 || limit > maxSearchLimit {
		return badRequest("bad parameter limit: %d is not between 0 and %d", limit, maxSearchLimit)
	}

	parsed := search.Parse(q)
	ref := query.Get("in")
	var repoFilters []string
	for _, f := range parsed.Filters {
		switch f.Key {
		case "in":
			ref = f.Value
		case "repo":
			repoFilters = append(repoFilters, strings.ToLower(f.Value))
		}
	}
	var repos []*catalog.Repository
	if repoFilters != nil {
		for _, repo := range snap.Repositories() {
			slug := strings.ToLower(repo.Slug)
			if slices.ContainsFunc(repoFilters, func(f string) bool { return strings.Contains(slug, f) }) {
				repos = append(repos, repo)
			}
		}
	} else if repos, err = repositoriesParam(r); err != nil {
		return err
	} else if repos == nil {
		repos = snap.Repositories()
	}

	var runs []*catalog.Run
	if ref != "" {
		run := catalog.ResolveIn(repos, ref)
		if run == nil {
			var scope *catalog.Repository
			if len(repos) == 1 {
				scope = repos[0]
			}
			return unknownRun(repos, scope, ref)
		}
		runs = []*catalog.Run{run}
		repos = []*catalog.Repository{run.Repository()}
	} else {
		for _, repo := range repos {
			runs = append(runs, repo.Default())
		}
	}
	if unchanged(w, r) {
		return nil
	}
	corpora := make([]*catalog.Corpus, len(runs))
	searched := make([]*search.Corpus, len(runs))
	for i, run := range runs {
		if corpora[i], err = s.cat.Corpus(snap, run); err != nil {
			return err
		}
		searched[i] = corpora[i].Corpus
	}
	res := search.Search(searched, parsed, scope, limit)

	resp := SearchResponse{
		Query: q,
		Parsed: ParsedQuery{
			Terms:   append([]string{}, parsed.Terms...),
			Filters: []QueryFilter{},
			Error:   optString(parsed.Error),
		},
		Repositories: make([]string, len(repos)),
		Runs:         historyRefs(runs),
		Counts:       SearchCounts{Benchmarks: res.Counts.Benchmarks, Functions: res.Counts.Functions, Commits: res.Counts.Commits},
		Benchmarks:   []BenchmarkHit{},
		Functions:    []FunctionHit{},
		Commits:      []CommitHit{},
	}
	for _, f := range parsed.Filters {
		resp.Parsed.Filters = append(resp.Parsed.Filters, QueryFilter{Key: f.Key, Value: f.Value})
	}
	for i, repo := range repos {
		resp.Repositories[i] = repo.Slug
	}

	// sec holds the sec/op comparison of each run with its previous run,
	// read once the run has a benchmark hit; nil when it has no previous run.
	sec := make(map[int]*stats.UnitComparison)
	for _, h := range res.Benchmarks {
		run := runs[h.Corpus]
		results, err := run.Results()
		if err != nil {
			return err
		}
		u, ok := sec[h.Corpus]
		if !ok {
			if prev := snap.Previous(run); prev != nil {
				c, err := s.cat.Compare(prev, run)
				if err != nil {
					return err
				}
				u = c.Unit(secPerOp)
			}
			sec[h.Corpus] = u
		}
		b := &results.Benchmarks[h.ID]
		hit := BenchmarkHit{Pkg: b.Package, Name: b.Name, SecPerOp: metricsOf(b).secPerOp, Matches: matches(h), Run: resp.Runs[h.Corpus]}
		if u != nil {
			if row := u.Row(stats.Key{Package: b.Package, Name: b.Name}); row != nil {
				hit.Delta = ptr(delta(row.Delta))
			}
		}
		resp.Benchmarks = append(resp.Benchmarks, hit)
	}

	for _, h := range res.Functions {
		run := runs[h.Corpus]
		index, err := run.Functions()
		if err != nil {
			return err
		}
		results, err := run.Results()
		if err != nil {
			return err
		}
		f := index.Functions[h.ID]
		hit := FunctionHit{
			Name:       f.Name,
			Short:      shortName(run, f.Name, f.File),
			Benchmarks: len(f.Uses),
			Matches:    matches(h),
			Run:        resp.Runs[h.Corpus],
		}
		if f.File != "" {
			hit.Link = sourceLink(run.Run, f.File, f.Line, 0)
		}
		for i, u := range f.Uses {
			if i == 0 || u.CumPct > *hit.MaxCumPct {
				hit.MaxCumPct = ptr(u.CumPct)
				b := results.Benchmarks[u.Benchmark]
				hit.Top = &BenchmarkName{Pkg: b.Package, Name: b.Name}
			}
		}
		resp.Functions = append(resp.Functions, hit)
	}

	for _, h := range res.Commits {
		run := runs[h.Corpus]
		c := corpora[h.Corpus].Commits[h.ID]
		hit := CommitHit{Commit: commitInfo(run.Repo, c), Matches: matches(h), Repo: run.Repository().Slug}
		if rel := snap.Shipped(run, c.SHA); rel != nil {
			hit.Release = ptr(runRef(rel))
			hit.Before = runRefPtr(snap.Previous(rel))
		} else {
			hit.Before = runRefPtr(snap.ParentRelease(run))
		}
		resp.Commits = append(resp.Commits, hit)
	}
	return writeJSON(w, r, resp)
}

func matches(h search.Hit) []MatchRange {
	if h.Matches == nil {
		return []MatchRange{}
	}
	return h.Matches
}
