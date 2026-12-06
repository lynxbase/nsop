// Package catalog is the site's view of a results store: the runs, how refs
// name them, their order and neighbours, the commits between them, and the
// files and derived values of each run, read on first use and cached.
package catalog

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/stats"
	"github.com/lynxbase/nsop/internal/store"
)

const (
	// maxRuns bounds the runs of a snapshot: the newest complete runs of the
	// store by start time. Older runs are not served.
	maxRuns = 100
	// maxComparisons bounds the comparisons of two runs kept in memory,
	// each about 0.45 MB for runs of 277 benchmarks. The list of runs reads
	// the comparison of every run with its previous run, up to maxRuns
	// pairs, so the bound holds those and over a hundred other pairs.
	maxComparisons = 256
	// maxCorpora bounds the search corpora kept in memory, each about 6.5
	// MB for a run of 277 benchmarks with profiles. A search looks in one
	// run, or in the default run of each repository in scope.
	maxCorpora = 16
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
	st      *store.Store
	log     *slog.Logger
	poll    time.Duration
	maxRuns int

	mu      sync.Mutex // guards the fields below, and serializes reloads
	snap    *Snapshot
	token   string // the store's change token of snap
	checked time.Time
	// pending are runs that were not complete at the last load, among
	// those it read.
	pending []string
	// results are the suite results of snap by id.
	results map[string]*resultData

	comparisons *lru // of pairKey to *stats.Comparison
	corpora     *lru // of corpusKey to *Corpus
	profiles    *lru
	objects     *objectCache // nil for a local store
}

type pairKey struct{ base, head *runData }

// New reads the newest runs of the store and starts computing the summary of
// every run against its previous run in the background. Snapshot asks the
// store whether it changed at most once per poll.
func New(st *store.Store, log *slog.Logger, poll time.Duration) (*Catalog, error) {
	return newCatalog(st, log, poll, maxRuns)
}

// newCatalog is New with snapshots of at most max runs.
func newCatalog(st *store.Store, log *slog.Logger, poll time.Duration, max int) (*Catalog, error) {
	c := &Catalog{st: st, log: log, poll: poll, maxRuns: max, comparisons: newLRU(maxComparisons), corpora: newLRU(maxCorpora), profiles: newLRU(maxProfiles)}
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

// load builds the snapshot at token from the newest runs, keeping what was
// read from runs whose change token is the same, and drops the caches of the
// other runs. c.mu is held.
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
	data, pending, unread, err := c.newest(ids, old)
	if err != nil {
		return nil, err
	}
	if unread > 0 {
		c.log.Info("store holds more runs than are served", "stored", len(ids), "served", len(data))
	}

	h := sha256.New()
	fmt.Fprintf(h, "%s\n", token)
	for _, d := range data {
		fmt.Fprintf(h, "%s %s\n", d.id, d.token)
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
	c.comparisons.keep(func(k any) bool {
		p := k.(pairKey)
		return current[p.base] != nil && current[p.head] != nil
	})
	c.corpora.keep(func(key any) bool {
		k := key.(corpusKey)
		r := current[k.run]
		return r != nil && (k.prev == nil || current[k.prev] != nil) && k.releases == r.repo.releasesKey
	})
	c.snap, c.token, c.pending = s, token, pending
	c.log.Info("catalog loaded", "runs", len(s.runs), "incomplete", len(pending), "suite results", len(results), "duration", time.Since(start))
	go c.warm(s)
	return s, nil
}

// runIDTime is the layout of the start time that begins the id the runner
// gives a run: 20261205T205437Z-7c035e5.
const runIDTime = "20060102T150405Z"

// startOf returns the start time that run id begins with, when the runner
// named it.
func startOf(id string) (time.Time, bool) {
	if len(id) <= len(runIDTime) || id[len(runIDTime)] != '-' {
		return time.Time{}, false
	}
	t, err := time.Parse(runIDTime, id[:len(runIDTime)])
	return t, err == nil
}

// candidate is a run directory and the time its run started.
type candidate struct {
	id string
	at time.Time
	l  *loaded // nil until read
}

// newest reads the newest c.maxRuns complete runs of ids by start time. It
// returns them, the runs it found incomplete, and the number of runs it did
// not read. A run whose id does not begin with its start time is read to
// learn that time; the others are read newest first until enough are
// complete.
func (c *Catalog) newest(ids []string, old map[string]*runData) (data []*runData, pending []string, unread int, err error) {
	var cands []candidate
	var other []string
	for _, id := range ids {
		if at, ok := startOf(id); ok {
			cands = append(cands, candidate{id: id, at: at})
		} else {
			other = append(other, id)
		}
	}
	for i, l := range c.loadRuns(other, old) {
		switch {
		case l.err != nil:
			return nil, nil, 0, l.err
		case l.pending:
			pending = append(pending, other[i])
		case l.data != nil:
			cands = append(cands, candidate{id: other[i], at: l.data.run.StartedAt, l: &l})
		}
	}
	slices.SortFunc(cands, func(a, b candidate) int { return cmp.Or(b.at.Compare(a.at), strings.Compare(b.id, a.id)) })

	next := 0
	for len(data) < c.maxRuns && next < len(cands) {
		// The batch holds as many runs as are missing, so it never ends
		// past the newest c.maxRuns complete runs.
		batch := cands[next:min(len(cands), next+c.maxRuns-len(data))]
		next += len(batch)
		var read []string
		for _, cd := range batch {
			if cd.l == nil {
				read = append(read, cd.id)
			}
		}
		ls := c.loadRuns(read, old)
		for _, cd := range batch {
			l := cd.l
			if l == nil {
				l, ls = &ls[0], ls[1:]
			}
			switch {
			case l.err != nil:
				return nil, nil, 0, l.err
			case l.pending:
				pending = append(pending, cd.id)
			case l.data != nil:
				data = append(data, l.data)
			}
		}
	}
	return data, pending, len(cands) - next, nil
}

// loaded is what loadRun returned for a run.
type loaded struct {
	data    *runData
	pending bool
	err     error
}

// loadRuns reads runs ids, at most loadConcurrency at once.
func (c *Catalog) loadRuns(ids []string, old map[string]*runData) []loaded {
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
	return out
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
	return &runData{st: c.st, log: c.log, objects: c.objects, id: id, token: rs.Token, hasLog: rs.HasLog, run: run}, false, nil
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
	v, err := c.comparisons.get(pairKey{base.data, head.data}, func() (any, error) {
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
	if err != nil {
		return nil, err
	}
	return v.(*stats.Comparison), nil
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
