package catalog

import (
	"errors"
	"io/fs"
	"path"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/profile"
	changelog "github.com/lynxbase/nsop/internal/release"
	"github.com/lynxbase/nsop/internal/search"
	"github.com/lynxbase/nsop/internal/stats"
)

// Corpus is the search corpus of a run. Hit ids are positions: of
// Results().Benchmarks for benchmarks, of Functions().Functions for
// functions and of Commits for commits.
type Corpus struct {
	*search.Corpus
	// Commits are the commits of the run's history, newest first.
	Commits []model.Commit
}

// corpusKey names what a corpus is built from: the run, the run it compares
// with, and the releases of its repository, which decide the commits and
// where they shipped.
type corpusKey struct {
	run, prev *runData
	releases  string
}

// Corpus returns the search corpus of r, built once per state of r, its
// previous run and the releases of its repository.
func (c *Catalog) Corpus(s *Snapshot, r *Run) (*Corpus, error) {
	prev := s.Previous(r)
	key := corpusKey{run: r.data, releases: r.repo.releasesKey}
	if prev != nil {
		key.prev = prev.data
	}
	v, err := c.corpora.get(key, func() (any, error) { return c.buildCorpus(s, r, prev) })
	if err != nil {
		return nil, err
	}
	return v.(*Corpus), nil
}

func (c *Catalog) buildCorpus(s *Snapshot, r, prev *Run) (*Corpus, error) {
	var benchmarks []search.Benchmark
	var functions []search.Function
	if r.HasResults() {
		res, err := r.Results()
		if err != nil {
			return nil, err
		}
		var cmp *stats.UnitComparison
		if prev != nil {
			pc, err := c.Compare(prev, r)
			if err != nil {
				return nil, err
			}
			cmp = pc.Unit("sec/op")
		}
		benchmarks = make([]search.Benchmark, len(res.Benchmarks))
		for i, b := range res.Benchmarks {
			benchmarks[i] = search.Benchmark{ID: i, Pkg: b.Package, Name: b.Name, Change: change(cmp, b)}
			if b.Test != nil {
				benchmarks[i].File = path.Base(b.Test.File)
			}
		}

		index, err := r.Functions()
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if index != nil {
			functions = make([]search.Function, len(index.Functions))
			for i, f := range index.Functions {
				sf := search.Function{
					ID:    i,
					Name:  f.Name,
					Short: profile.SplitSymbol(f.Name, f.File, r.Repo.Module).Short,
				}
				for _, u := range f.Uses {
					sf.Benchmarks = append(sf.Benchmarks, u.Benchmark)
					sf.MaxCumPct = max(sf.MaxCumPct, u.CumPct)
				}
				functions[i] = sf
			}
		}
	}

	commits := s.Chain(r)
	docs := make([]search.Commit, len(commits))
	for i, cm := range commits {
		// Matches are ranges of the subject the API returns, the changelog's.
		_, subject := changelog.ParseSubject(cm.Subject)
		docs[i] = search.Commit{ID: i, SHA: cm.SHA, Subject: subject, Date: cm.Date}
		if rel := s.Shipped(r, cm.SHA); rel != nil {
			docs[i].Version = rel.Version
		}
	}
	return &Corpus{Corpus: search.NewCorpus(benchmarks, functions, docs), Commits: commits}, nil
}

func change(u *stats.UnitComparison, b model.Benchmark) search.Change {
	if u == nil {
		return search.ChangeNone
	}
	row := u.Row(stats.Key{Package: b.Package, Name: b.Name})
	switch {
	case row == nil:
		return search.ChangeNone
	case row.Change == stats.Faster:
		return search.ChangeFaster
	case row.Change == stats.Slower:
		return search.ChangeSlower
	default:
		return search.ChangeInsignificant
	}
}
