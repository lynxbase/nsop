package catalog

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/lynxbase/nsop/internal/model"
	changelog "github.com/lynxbase/nsop/internal/release"
)

// Slug returns what the site shows for a recorded repository and the repo
// parameter carries: owner/name for a GitHub repository, otherwise the Go
// module path, otherwise the last two elements of the origin URL or path.
// Slugs compare without regard to case.
func Slug(repo model.Repo) string {
	if repo.GitHub != "" {
		return repo.GitHub
	}
	if gh := changelog.GitHubRepo(repo.Origin); gh != "" {
		return gh
	}
	if repo.Module != "" {
		return repo.Module
	}
	origin := strings.TrimSuffix(strings.TrimRight(repo.Origin, `/\`), ".git")
	elems := strings.FieldsFunc(origin, func(r rune) bool { return r == '/' || r == '\\' || r == ':' })
	return strings.Join(elems[max(0, len(elems)-2):], "/")
}

// slugKey is the form slugs are compared in.
func slugKey(slug string) string { return strings.ToLower(slug) }

// Repository is a repository with runs in the snapshot. Everything that
// relates runs to each other stays within one repository.
type Repository struct {
	// Slug and Repo are those of the newest run.
	Slug string
	Repo model.Repo
	// LastRunAt is the start of the newest run.
	LastRunAt time.Time

	runs []*Run // newest first by Date
	// hosts are the environments the runs measured in, in the order they
	// first appeared; lines holds the runs of each by its ID. Runs compare
	// only with runs of their own environment.
	hosts    []*Host
	lines    map[string]*line
	ids      map[string]*Run
	byCommit map[string][]*Run
	// shipped maps a commit to the release it first shipped in.
	shipped map[string]*Run
	// releasesKey changes whenever a release run is added, removed or
	// changed, which is when commit chains and shipped releases can change.
	releasesKey string
	// suites are the repository's suite results; nil when it has none.
	suites *SuiteRepository
}

// Runs returns the runs of the repository, newest first by date.
func (repo *Repository) Runs() []*Run { return repo.runs }

// Hosts returns the environments the runs of the repository measured in,
// in the order they first appeared: by the start of their earliest run.
func (repo *Repository) Hosts() []*Host { return repo.hosts }

// RunsIn returns the runs of the repository in the environment with id,
// newest first by date; nil for an environment it has no run in.
func (repo *Repository) RunsIn(id string) []*Run {
	if l := repo.lines[id]; l != nil {
		return l.runs
	}
	return nil
}

// Resolve returns the run of the repository that ref, without an
// environment, names, or nil, by the rules of Snapshot.Resolve.
func (repo *Repository) Resolve(ref string) *Run {
	if r := repo.ids[ref]; r != nil {
		return r
	}
	var best *Run
	if ref == "latest" {
		for _, h := range repo.hosts {
			if r := repo.lines[h.ID].refs.latest; r != nil && (best == nil || newerAcross(r, best)) {
				best = r
			}
		}
		return best
	}
	var first *Run
	for _, h := range repo.hosts {
		x := &repo.lines[h.ID].refs
		if f := x.first(ref); f != nil && (first == nil || earlier(f, first)) {
			first, best = f, x.fixed(ref)
		}
	}
	if best != nil {
		return best
	}
	for _, h := range repo.hosts {
		if r := repo.lines[h.ID].refs.branches[ref]; r != nil && (best == nil || laterBranchHead(r, best)) {
			best = r
		}
	}
	return best
}

// ResolveIn returns the run of the repository in the environment with id
// that ref names, or nil, by the rules of Snapshot.Resolve within that
// environment.
func (repo *Repository) ResolveIn(ref, id string) *Run {
	if l := repo.lines[id]; l != nil {
		return l.refs.resolve(ref)
	}
	return nil
}

// earlier reports whether r was measured before q among the runs a fixed
// ref matches: a run with results first, then the earlier start.
func earlier(r, q *Run) bool {
	if r.HasResults() != q.HasResults() {
		return r.HasResults()
	}
	return r.StartedAt.Before(q.StartedAt)
}

// line is the runs of a repository in one environment, the runs that
// compare with each other.
type line struct {
	runs []*Run // newest first by Date
	// releases holds the newest run with results of each version, oldest
	// release first.
	releases  []*Run
	versionAt map[string]int // position in releases
	refs      refIndex
}

// refIndex finds the run a ref names among the runs of one repository or of
// the whole snapshot without a scan of the runs.
type refIndex struct {
	ids map[string]*Run
	// names maps a version or a tag to the run that wins it; named to
	// every run with it.
	names map[string]*Run
	named map[string][]*Run
	// commits are sorted by commit, runs of one commit newest first by
	// date, for lookups by hash prefix.
	commits []*Run
	// branches maps a branch to its head; latest is the newest release
	// with results.
	branches map[string]*Run
	latest   *Run
}

// newRefIndex indexes runs, which are newest first by date, by id, version,
// tag and commit. The caller sets branches and latest.
func newRefIndex(runs []*Run) refIndex {
	x := refIndex{
		ids:      make(map[string]*Run, len(runs)),
		names:    make(map[string]*Run),
		named:    make(map[string][]*Run),
		commits:  slices.Clone(runs),
		branches: make(map[string]*Run),
	}
	for _, r := range runs {
		x.ids[r.ID] = r
		for _, name := range []string{r.Version, r.Tag} {
			if name == "" {
				continue
			}
			x.named[name] = append(x.named[name], r)
			if q := x.names[name]; q == nil || better(r, q) {
				x.names[name] = r
			}
		}
	}
	slices.SortStableFunc(x.commits, func(a, b *Run) int { return strings.Compare(a.Commit, b.Commit) })
	return x
}

// resolve returns the run ref names, or nil: by id, "latest", the best run
// whose version, tag or commit ref names, else the head of branch ref.
func (x *refIndex) resolve(ref string) *Run {
	if r, ok := x.ids[ref]; ok {
		return r
	}
	if ref == "latest" {
		return x.latest
	}
	if r := x.fixed(ref); r != nil {
		return r
	}
	return x.branches[ref]
}

// fixed returns the best run whose version, tag or commit ref names, or nil.
func (x *refIndex) fixed(ref string) *Run {
	best := x.names[ref]
	x.eachCommit(ref, func(r *Run) {
		if best == nil || better(r, best) {
			best = r
		}
	})
	return best
}

// first returns the earliest run whose version, tag or commit ref names,
// among those with results when any has them, or nil.
func (x *refIndex) first(ref string) *Run {
	var first *Run
	pick := func(r *Run) {
		if first == nil || earlier(r, first) {
			first = r
		}
	}
	for _, r := range x.named[ref] {
		pick(r)
	}
	x.eachCommit(ref, pick)
	return first
}

// eachCommit calls f with every run whose commit starts with ref, a hash of
// seven hex digits or more.
func (x *refIndex) eachCommit(ref string, f func(*Run)) {
	hash := strings.ToLower(ref)
	if len(hash) < 7 || strings.Trim(hash, "0123456789abcdef") != "" {
		return
	}
	i, _ := slices.BinarySearchFunc(x.commits, hash, func(r *Run, h string) int { return strings.Compare(r.Commit, h) })
	for _, r := range x.commits[i:] {
		if !strings.HasPrefix(r.Commit, hash) {
			return
		}
		f(r)
	}
}

// newestFirst orders repositories by their newest run, newest first.
func newestFirst(a, b *Repository) int {
	return cmp.Or(b.LastRunAt.Compare(a.LastRunAt), strings.Compare(a.Slug, b.Slug))
}
