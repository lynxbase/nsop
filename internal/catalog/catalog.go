// Package catalog is the site's view of a results store: the runs, how refs
// name them, their order and neighbours, the commits between them, and the
// files and derived values of each run, read on first use and cached.
package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"
	"time"

	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/stats"
	"github.com/lynxbase/nsop/internal/store"
)

const (
	// maxProfiles bounds the parsed profiles and trees kept in memory.
	maxProfiles = 64
	// loadConcurrency bounds the runs read at once when the store changed.
	loadConcurrency = 16
	// maxObjectBytes bounds the files of an object store kept in memory.
	maxObjectBytes = 64 << 20
)

// Catalog serves snapshots of a store and the values derived from its runs.
// It is safe for concurrent use.
type Catalog struct {
	st   *store.Store
	log  *slog.Logger
	poll time.Duration

	mu      sync.Mutex // guards the fields below, and serializes reloads
	snap    *Snapshot
	token   string // the store's change token of snap
	checked time.Time
	// pending are runs that were not complete at the last load.
	pending []string
	// results are the suite results of snap by id.
	results map[string]*resultData

	comparisons lazyMap[pairKey, *stats.Comparison]
	corpora     lazyMap[corpusKey, *Corpus]
	profiles    *lru
	objects     *objectCache // nil for a local store
}

type pairKey struct{ base, head *runData }

// New reads the store and starts computing the summary of every run against
// its previous run in the background. Snapshot asks the store whether it
// changed at most once per poll.
func New(st *store.Store, log *slog.Logger, poll time.Duration) (*Catalog, error) {
	c := &Catalog{st: st, log: log, poll: poll, profiles: newLRU(maxProfiles)}
	if st.Remote() {
		c.objects = newObjectCache(maxObjectBytes)
	}
	if _, err := c.Reload(); err != nil {
		return nil, err
	}
	return c, nil
}

// Snapshot returns the current snapshot, reading the store again when its
// change token differs from the snapshot's or a run that was being written
// is complete now. The store is asked at most once per poll. When it
// cannot be asked, the current snapshot stays.
func (c *Catalog) Snapshot() (*Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.checked) < c.poll {
		return c.snap, nil
	}
	c.checked = time.Now()
	token, err := c.st.Changes()
	if err != nil {
		c.log.Warn("check store for changes", "err", err)
		return c.snap, nil
	}
	if token == c.token && !c.pendingComplete() {
		return c.snap, nil
	}
	return c.load(token)
}

// pendingComplete reports whether a run that was not complete at the last
// load is complete now. Tools that copy files in no particular order, such
// as aws s3 sync, can change the store's token before a run's run.json
// arrives.
func (c *Catalog) pendingComplete() bool {
	for _, id := range c.pending {
		if rs, err := c.st.RunState(id); err == nil && rs.Complete {
			return true
		}
	}
	return false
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
	type loaded struct {
		data    *runData
		pending bool
		err     error
	}
	out := make([]loaded, len(ids))
	sem := make(chan struct{}, loadConcurrency)
	var wg sync.WaitGroup
	for i, id := range ids {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			d, pending, err := c.loadRun(id, old[id])
			out[i] = loaded{d, pending, err}
		})
	}
	wg.Wait()

	var data []*runData
	var pending []string
	h := sha256.New()
	fmt.Fprintf(h, "%s\n", token)
	for i, l := range out {
		switch {
		case l.err != nil:
			return nil, l.err
		case l.pending:
			pending = append(pending, ids[i])
		case l.data != nil:
			data = append(data, l.data)
			fmt.Fprintf(h, "%s %s\n", l.data.id, l.data.token)
		}
	}
	s := newSnapshot(hex.EncodeToString(h.Sum(nil)), data)
	results, err := loadResults(c.st, c.log, c.results)
	if err != nil {
		return nil, err
	}
	s.indexSuites(results)
	c.results = make(map[string]*resultData, len(results))
	for _, d := range results {
		c.results[d.id] = d
	}

	current := make(map[*runData]*Run, len(s.runs))
	for _, r := range s.runs {
		current[r.data] = r
	}
	c.comparisons.keep(func(k pairKey) bool { return current[k.base] != nil && current[k.head] != nil })
	c.corpora.keep(func(k corpusKey) bool {
		r := current[k.run]
		return r != nil && (k.prev == nil || current[k.prev] != nil) && k.releases == r.repo.releasesKey
	})
	c.snap, c.token, c.pending = s, token, pending
	c.log.Info("catalog loaded", "runs", len(s.runs), "incomplete", len(pending), "suite results", len(results), "duration", time.Since(start))
	go c.warm(s)
	return s, nil
}

// loadRun reads run id unless prev holds it at the same state. It reports
// pending for a run that is not complete.
func (c *Catalog) loadRun(id string, prev *runData) (d *runData, pending bool, err error) {
	rs, err := c.st.RunState(id)
	if err != nil {
		return nil, false, err
	}
	if !rs.Complete {
		return nil, true, nil
	}
	if prev != nil && prev.token == rs.Token && prev.hasLog == rs.HasLog {
		return prev, false, nil
	}
	run, err := c.st.Run(id)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil // a run being replaced
	}
	if err != nil {
		c.log.Warn("skip run", "id", id, "err", err)
		return nil, false, nil
	}
	if run.ID != id {
		c.log.Warn("skip run", "id", id, "err", fmt.Sprintf("run.json names id %q", run.ID))
		return nil, false, nil
	}
	return &runData{st: c.st, objects: c.objects, id: id, token: rs.Token, hasLog: rs.HasLog, run: run}, false, nil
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
