// Package catalog is the site's view of a results store: the runs, how refs
// name them, their order and neighbours, the commits between them, and the
// files and derived values of each run, read on first use and cached.
package catalog

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/stats"
	"github.com/lynxbase/nsop/internal/store"
)

const (
	// checkInterval is how often Snapshot asks the store whether it changed.
	checkInterval = 2 * time.Second
	// maxProfiles bounds the parsed profiles and trees kept in memory.
	maxProfiles = 64
)

// Catalog serves snapshots of a store and the values derived from its runs.
// It is safe for concurrent use.
type Catalog struct {
	st  *store.Store
	log *slog.Logger

	mu      sync.Mutex // guards snap and checked, and serializes reloads
	snap    *Snapshot
	checked time.Time

	comparisons lazyMap[pairKey, *stats.Comparison]
	corpora     lazyMap[corpusKey, *Corpus]
	profiles    *lru
}

type pairKey struct{ base, head *runData }

// New reads the store and starts computing the summary of every run against
// its previous run in the background.
func New(st *store.Store, log *slog.Logger) (*Catalog, error) {
	c := &Catalog{st: st, log: log, profiles: newLRU(maxProfiles)}
	if _, err := c.Reload(); err != nil {
		return nil, err
	}
	return c, nil
}

// Snapshot returns the current snapshot, reading the store again when its
// change token differs from the snapshot's. The token is checked at most
// every two seconds.
func (c *Catalog) Snapshot() (*Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.checked) < checkInterval {
		return c.snap, nil
	}
	token, err := c.st.Changes()
	if err != nil {
		return nil, err
	}
	c.checked = time.Now()
	if token == c.snap.Token {
		return c.snap, nil
	}
	return c.load(token)
}

// Reload reads the store again now.
func (c *Catalog) Reload() (*Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	token, err := c.st.Changes()
	if err != nil {
		return nil, err
	}
	c.checked = time.Now()
	return c.load(token)
}

// load builds the snapshot at token, keeping what was read from runs whose
// change token is the same, and drops the caches of the other runs. c.mu is
// held.
func (c *Catalog) load(token string) (*Snapshot, error) {
	start := time.Now()
	old := make(map[string]*runData)
	if c.snap != nil {
		for _, r := range c.snap.runs {
			old[r.ID] = r.data
		}
	}
	ids, err := c.st.RunIDs()
	if err != nil {
		return nil, err
	}
	var data []*runData
	for _, id := range ids {
		rt, err := c.st.RunChanges(id)
		if err != nil {
			return nil, err
		}
		if d := old[id]; d != nil && d.token == rt {
			data = append(data, d)
			continue
		}
		run, err := c.st.Run(id)
		if errors.Is(err, fs.ErrNotExist) {
			continue // a directory being replaced or removed
		}
		if err != nil {
			c.log.Warn("skip run", "id", id, "err", err)
			continue
		}
		if run.ID != id {
			c.log.Warn("skip run", "id", id, "err", fmt.Sprintf("run.json names id %q", run.ID))
			continue
		}
		data = append(data, &runData{st: c.st, id: id, token: rt, run: run})
	}
	s := newSnapshot(token, data)
	for _, r := range s.runs {
		_, err := os.Stat(filepath.Join(c.st.RunDir(r.ID), store.LogFile))
		r.HasLog = err == nil
	}

	current := make(map[*runData]bool, len(data))
	for _, d := range data {
		current[d] = true
	}
	c.comparisons.keep(func(k pairKey) bool { return current[k.base] && current[k.head] })
	c.corpora.keep(func(k corpusKey) bool {
		return current[k.run] && (k.prev == nil || current[k.prev]) && k.releases == s.releasesKey
	})
	c.snap = s
	c.log.Info("catalog loaded", "runs", len(s.runs), "duration", time.Since(start))
	go c.warm(s)
	return s, nil
}

// warm computes the comparison of every run with its previous run, which
// the list of runs shows.
func (c *Catalog) warm(s *Snapshot) {
	start := time.Now()
	for _, r := range s.runs {
		if !r.HasResults() {
			continue
		}
		if prev := s.Previous(r); prev != nil {
			if _, err := c.Compare(prev, r); err != nil {
				c.log.Warn("compare runs", "base", prev.ID, "head", r.ID, "err", err)
			}
		} else if _, err := r.Results(); err != nil {
			c.log.Warn("read results", "id", r.ID, "err", err)
		}
	}
	c.log.Info("catalog warmed", "runs", len(s.runs), "duration", time.Since(start))
}

// Compare returns head against base. The comparison is shared: callers must
// not modify it or the samples of its rows.
func (c *Catalog) Compare(base, head *Run) (*stats.Comparison, error) {
	return c.comparisons.get(pairKey{base.data, head.data}, func() (*stats.Comparison, error) {
		b, err := base.Results()
		if err != nil {
			return nil, err
		}
		h, err := head.Results()
		if err != nil {
			return nil, err
		}
		return stats.Compare(b, h), nil
	})
}

type profileKey struct {
	run  *runData
	file string
}

type treeKey struct {
	run  *runData
	file string
	typ  profile.SampleType
}

type diffKey struct {
	head, base         *runData
	headFile, baseFile string
	typ                profile.SampleType
	baseScale          float64
}

// Profile returns the parsed profile file of r at path file in the run
// directory, as model.Benchmark.Profiles names it.
func (c *Catalog) Profile(r *Run, file string) (*profile.Profile, error) {
	v, err := c.profiles.get(profileKey{r.data, file}, func() (any, error) {
		f, err := r.Open(file)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return profile.Parse(f, r.Repo.Module)
	})
	if err != nil {
		return nil, err
	}
	return v.(*profile.Profile), nil
}

// Tree returns the call tree of type t of profile file of r. The tree is
// shared: callers must not modify it.
func (c *Catalog) Tree(r *Run, file string, t profile.SampleType) (*profile.Tree, error) {
	v, err := c.profiles.get(treeKey{r.data, file, t}, func() (any, error) {
		p, err := c.Profile(r, file)
		if err != nil {
			return nil, err
		}
		return p.Tree(t)
	})
	if err != nil {
		return nil, err
	}
	return v.(*profile.Tree), nil
}

// Diff returns the tree of type t that merges profile headFile of head with
// profile baseFile of base, the base values multiplied by baseScale (see
// profile.Diff). The tree is shared: callers must not modify it.
func (c *Catalog) Diff(head *Run, headFile string, base *Run, baseFile string, t profile.SampleType, baseScale float64) (*profile.Tree, error) {
	v, err := c.profiles.get(diffKey{head.data, base.data, headFile, baseFile, t, baseScale}, func() (any, error) {
		hp, err := c.Profile(head, headFile)
		if err != nil {
			return nil, err
		}
		bp, err := c.Profile(base, baseFile)
		if err != nil {
			return nil, err
		}
		return profile.Diff(hp, bp, t, baseScale)
	})
	if err != nil {
		return nil, err
	}
	return v.(*profile.Tree), nil
}
