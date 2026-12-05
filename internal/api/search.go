package api

import (
	"cmp"
	"net/http"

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

// search runs a query over one run: the run of the query's in: filter,
// else of the in parameter, else the newest release.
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
	ref := cmp.Or(query.Get("in"), "latest")
	for _, f := range parsed.Filters {
		if f.Key == "in" {
			ref = f.Value
		}
	}
	run, err := lookupRun(snap, ref)
	if err != nil {
		return err
	}
	corpus, err := s.cat.Corpus(snap, run)
	if err != nil {
		return err
	}
	res := search.Search([]*search.Corpus{corpus.Corpus}, parsed, scope, limit)

	resp := SearchResponse{
		Query: q,
		Parsed: ParsedQuery{
			Terms:   append([]string{}, parsed.Terms...),
			Filters: []QueryFilter{},
			Error:   optString(parsed.Error),
		},
		Run:        runRef(run),
		Counts:     SearchCounts{Benchmarks: res.Counts.Benchmarks, Functions: res.Counts.Functions, Commits: res.Counts.Commits},
		Benchmarks: []BenchmarkHit{},
		Functions:  []FunctionHit{},
		Commits:    []CommitHit{},
	}
	for _, f := range parsed.Filters {
		resp.Parsed.Filters = append(resp.Parsed.Filters, QueryFilter{Key: f.Key, Value: f.Value})
	}

	if len(res.Benchmarks) > 0 {
		results, err := run.Results()
		if err != nil {
			return err
		}
		var sec *stats.UnitComparison
		if prev := snap.Previous(run); prev != nil {
			c, err := s.cat.Compare(prev, run)
			if err != nil {
				return err
			}
			sec = c.Unit(secPerOp)
		}
		for _, h := range res.Benchmarks {
			b := &results.Benchmarks[h.ID]
			hit := BenchmarkHit{Pkg: b.Package, Name: b.Name, SecPerOp: metricsOf(b).secPerOp, Matches: matches(h)}
			if sec != nil {
				if row := sec.Row(stats.Key{Package: b.Package, Name: b.Name}); row != nil {
					hit.Delta = ptr(delta(row.Delta))
				}
			}
			resp.Benchmarks = append(resp.Benchmarks, hit)
		}
	}

	if len(res.Functions) > 0 {
		index, err := run.Functions()
		if err != nil {
			return err
		}
		results, err := run.Results()
		if err != nil {
			return err
		}
		for _, h := range res.Functions {
			f := index.Functions[h.ID]
			hit := FunctionHit{
				Name:       f.Name,
				Short:      shortName(run, f.Name, f.File),
				Benchmarks: len(f.Uses),
				Matches:    matches(h),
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
	}

	for _, h := range res.Commits {
		c := corpus.Commits[h.ID]
		hit := CommitHit{Commit: commitInfo(run.Repo, c), Matches: matches(h)}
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
