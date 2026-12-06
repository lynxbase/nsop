package catalog

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/lynxbase/nsop/internal/model"
)

// historyLen is the number of releases a history covers, the run included.
const historyLen = 6

// Snapshot is the store at one change token: its newest runs (see New),
// named, ordered and grouped by repository. It does not change once built.
type Snapshot struct {
	// Token changes whenever the store's change token or a run of the
	// snapshot does.
	Token string

	runs   []*Run        // newest first by Date
	repos  []*Repository // most recently active first
	bySlug map[string]*Repository

	// Suite results; empty when the store holds none.
	suiteRepos   []*SuiteRepository // most recently measured first
	suitesBySlug map[string]*SuiteRepository
	suiteResults map[string]*SuiteResult
}

func newSnapshot(token string, data []*runData) *Snapshot {
	s := &Snapshot{Token: token, bySlug: make(map[string]*Repository)}
	for _, d := range data {
		r := &Run{Run: d.run, data: d, Date: d.run.StartedAt, HasLog: d.hasLog}
		if r.Kind == model.KindRelease && r.ReleaseDate != nil {
			r.Date = *r.ReleaseDate
		}
		if r.Kind == model.KindRelease && r.Version != "" {
			r.Label = r.Version
		} else {
			branch := cmp.Or(r.Branch, "main")
			r.Label = branch + " @ " + r.ShortCommit()
		}
		s.runs = append(s.runs, r)
	}
	slices.SortFunc(s.runs, func(a, b *Run) int {
		return cmp.Or(b.Date.Compare(a.Date), b.StartedAt.Compare(a.StartedAt), strings.Compare(b.ID, a.ID))
	})
	for _, r := range s.runs {
		slug := Slug(r.Repo)
		repo := s.bySlug[slugKey(slug)]
		if repo == nil {
			repo = &Repository{}
			s.bySlug[slugKey(slug)] = repo
			s.repos = append(s.repos, repo)
		}
		if repo.runs == nil || r.StartedAt.After(repo.LastRunAt) {
			repo.Slug, repo.Repo, repo.LastRunAt = slug, r.Repo, r.StartedAt
		}
		repo.runs = append(repo.runs, r)
		r.repo = repo
	}
	slices.SortFunc(s.repos, newestFirst)
	for _, repo := range s.repos {
		repo.index()
	}
	return s
}

// index finds the machines of the repository's runs, orders the releases
// of each machine, finds where its commits shipped, indexes its refs and
// names its runs.
func (repo *Repository) index() {
	repo.byCommit = make(map[string][]*Run)
	repo.shipped = make(map[string]*Run)
	keys := make([]string, len(repo.runs))
	envs := make(map[string][]model.Environment)
	h := sha256.New()
	var newest *Run
	for i, r := range repo.runs {
		repo.byCommit[r.Commit] = append(repo.byCommit[r.Commit], r)
		e := r.Env()
		keys[i] = e.Machine()
		envs[keys[i]] = append(envs[keys[i]], e)
		if newest == nil || r.HasResults() != newest.HasResults() && r.HasResults() ||
			r.HasResults() == newest.HasResults() && r.StartedAt.After(newest.StartedAt) {
			newest = r
		}
		if r.Kind == model.KindRelease && r.Version != "" {
			fmt.Fprintf(h, "%s %s\n", r.ID, r.data.token)
		}
	}
	repo.releasesKey = hex.EncodeToString(h.Sum(nil))

	machines := make(map[string]*Machine, len(envs))
	for key, es := range envs {
		machines[key] = describeMachine(key, es)
		repo.machines = append(repo.machines, machines[key])
	}
	slices.SortFunc(repo.machines, func(a, b *Machine) int { return strings.Compare(a.Key, b.Key) })
	repo.lines = make(map[string]*line, len(machines))
	for i, r := range repo.runs {
		r.Host = machines[keys[i]]
		l := repo.lines[keys[i]]
		if l == nil {
			l = &line{}
			repo.lines[keys[i]] = l
		}
		l.runs = append(l.runs, r)
	}
	repo.def = newest.Host
	for _, l := range repo.lines {
		l.index()
	}

	// A commit first shipped in the oldest release whose own range holds it.
	for i := len(repo.runs) - 1; i >= 0; i-- {
		r := repo.runs[i]
		if r.Kind != model.KindRelease || r.Version == "" {
			continue
		}
		for _, c := range r.Commits {
			if _, ok := repo.shipped[c.SHA]; !ok {
				repo.shipped[c.SHA] = r
			}
		}
	}
	for sha, r := range repo.shipped {
		if q := repo.Resolve(r.Version); q != nil && q.Version == r.Version {
			repo.shipped[sha] = q
		}
	}

	for _, r := range repo.runs {
		r.Ref = r.ShortCommit()
		if r.Kind == model.KindRelease && r.Version != "" {
			r.Ref = r.Version
		}
		if repo.Resolve(r.Ref) != r {
			r.Ref = r.ID
		}
	}
}

// index orders the releases of the line and indexes its refs.
func (l *line) index() {
	l.versionAt = make(map[string]int)
	newest := make(map[string]*Run)
	for _, r := range l.runs {
		if r.Kind != model.KindRelease || r.Version == "" {
			continue
		}
		if n := newest[r.Version]; r.HasResults() && (n == nil || r.StartedAt.After(n.StartedAt)) {
			newest[r.Version] = r
		}
	}
	for _, r := range newest {
		l.releases = append(l.releases, r)
	}
	slices.SortFunc(l.releases, func(a, b *Run) int {
		return cmp.Or(a.Date.Compare(b.Date), a.StartedAt.Compare(b.StartedAt), strings.Compare(a.ID, b.ID))
	})
	for i, r := range l.releases {
		l.versionAt[r.Version] = i
	}

	l.refs = newRefIndex(l.runs)
	for _, r := range l.runs {
		if !r.HasResults() {
			continue
		}
		branch := cmp.Or(r.Branch, "main")
		if q := l.refs.branches[branch]; q == nil || laterBranchHead(r, q) {
			l.refs.branches[branch] = r
		}
	}
	if n := len(l.releases); n > 0 {
		l.refs.latest = l.releases[n-1]
	}
}

// Runs returns every run of the snapshot, newest first by date.
func (s *Snapshot) Runs() []*Run { return s.runs }

// Repositories returns the repositories with runs, most recently active
// first: by the start of their newest run.
func (s *Snapshot) Repositories() []*Repository { return s.repos }

// Repository returns the repository with slug, compared without regard to
// case, or nil.
func (s *Snapshot) Repository(slug string) *Repository { return s.bySlug[slugKey(slug)] }

// Resolve returns the run ref names in any repository, or nil. A ref is a
// run id, a version or release tag, a full or short commit hash (seven
// characters or more), "latest", the newest release with results, or else a
// branch: the run with results of the newest commit on it, a nightly or
// commit run before a release; a run that names no branch is on main.
// Within a repository a ref names a run on its default machine
// (Repository.DefaultMachine) when it names one there with results, else a
// run on another machine; "latest" and a branch name the newest release and
// branch head of the machine. Among the runs of one machine that match a
// version, tag or hash, the newest by start time with results wins; a run
// without results only when no other run matches. Across repositories the
// runs each repository resolves ref to compete by newerAcross.
func (s *Snapshot) Resolve(ref string) *Run { return ResolveIn(s.repos, ref, "") }

// ResolveIn returns the run ref names in one of repos, or nil, by the rules
// of Resolve; with machine, the run on the machine with that key.
func ResolveIn(repos []*Repository, ref, machine string) *Run {
	var best *Run
	for _, repo := range repos {
		r := repo.Resolve(ref)
		if machine != "" {
			r = repo.ResolveOn(ref, machine)
		}
		if r != nil && (best == nil || newerAcross(r, best)) {
			best = r
		}
	}
	return best
}

// Default returns the run a search of the repository looks in: the newest
// release with results on its default machine, else its newest run with
// results, else its newest run.
func (repo *Repository) Default() *Run {
	if r := repo.lines[repo.def.Key].refs.latest; r != nil {
		return r
	}
	for _, r := range repo.runs {
		if r.HasResults() {
			return r
		}
	}
	return repo.runs[0]
}

// laterBranchHead reports whether r is a later head of their branch than q:
// a nightly or commit run wins over a release, then the newer commit.
func laterBranchHead(r, q *Run) bool {
	if rel := r.Kind == model.KindRelease; rel != (q.Kind == model.KindRelease) {
		return !rel
	}
	return commitBefore(q, r)
}

// better reports whether r wins over q among runs of one repository a ref
// matches. Runs of one version share their release date, so the later start
// decides: a run again of a release replaces the first.
func better(r, q *Run) bool {
	if r.HasResults() != q.HasResults() {
		return r.HasResults()
	}
	return r.StartedAt.After(q.StartedAt)
}

// newerAcross reports whether r wins over q among runs of different
// repositories a ref matches: a run with results, then the later Date, the
// date the run lists order by (the release date of a release), then the
// later start.
func newerAcross(r, q *Run) bool {
	if r.HasResults() != q.HasResults() {
		return r.HasResults()
	}
	if c := r.Date.Compare(q.Date); c != 0 {
		return c > 0
	}
	return r.StartedAt.After(q.StartedAt)
}

// Previous returns the run r compares with, or nil: for a release the
// release before it, for a nightly the nightly of the newest earlier commit
// on the same branch, or its parent release when there is none, for a commit
// run its parent release. Only runs with results of r's repository on r's
// machine count.
func (s *Snapshot) Previous(r *Run) *Run {
	l := r.line()
	switch r.Kind {
	case model.KindRelease:
		if i, ok := l.versionAt[r.Version]; ok {
			if i == 0 {
				return nil
			}
			return l.releases[i-1]
		}
		before := l.releasesBefore(r)
		if len(before) == 0 {
			return nil
		}
		return before[len(before)-1]
	case model.KindNightly:
		var prev *Run
		for _, q := range l.runs {
			if q.Kind == model.KindNightly && q.Branch == r.Branch && q.HasResults() &&
				q.Commit != r.Commit && commitBefore(q, r) && (prev == nil || commitBefore(prev, q)) {
				prev = q
			}
		}
		if prev == nil {
			return s.ParentRelease(r)
		}
		return prev
	default:
		return s.ParentRelease(r)
	}
}

// commitBefore reports whether q's commit is older than r's; runs of
// commits with one date order by start time.
func commitBefore(q, r *Run) bool {
	if !q.CommitDate.Equal(r.CommitDate) {
		return q.CommitDate.Before(r.CommitDate)
	}
	return q.StartedAt.Before(r.StartedAt)
}

// ParentRelease returns the run of r's parent release, the newest release
// among its ancestors, or nil when r's repository has none in the store on
// r's machine.
func (s *Snapshot) ParentRelease(r *Run) *Run {
	if r.Parent == nil {
		return nil
	}
	l := r.line()
	if i, ok := l.versionAt[r.Parent.Version]; ok {
		return l.releases[i]
	}
	return nil
}

// line returns the runs of r's repository on r's machine.
func (r *Run) line() *line { return r.repo.lines[r.Host.Key] }

// releasesBefore returns the releases with a date before r's, oldest first.
func (l *line) releasesBefore(r *Run) []*Run {
	n, _ := slices.BinarySearchFunc(l.releases, r, func(q, r *Run) int { return q.Date.Compare(r.Date) })
	return l.releases[:n]
}

// History returns the releases a history of r covers, oldest first, ending
// with r: the six releases up to and including a release; for a nightly or
// commit run, the five releases up to its parent release (or, when the store
// does not have it, the five newest releases older than the run) and the run.
// The releases are those of r's repository on r's machine.
func (s *Snapshot) History(r *Run) []*Run {
	l := r.line()
	var before []*Run
	if i, ok := l.versionAt[r.Version]; ok && r.Kind == model.KindRelease {
		before = l.releases[:i]
	} else if p := s.ParentRelease(r); p != nil && r.Kind != model.KindRelease {
		before = l.releases[:l.versionAt[p.Version]+1]
	} else {
		before = l.releasesBefore(r)
	}
	before = before[max(0, len(before)-(historyLen-1)):]
	return append(slices.Clone(before), r)
}

// Commits returns the commits in base..head, newest first, from the commit
// lists of head and the releases along its parent chain. It is nil when the
// chain does not reach base's commit, and when base and head are runs of
// different repositories.
func (s *Snapshot) Commits(base, head *Run) []model.Commit {
	if base.repo != head.repo {
		return nil
	}
	repo := head.repo
	out := []model.Commit{}
	if base.Commit == head.Commit {
		return out
	}
	cur := head.Run
	for range len(repo.runs) + 1 {
		for _, c := range cur.Commits {
			if c.SHA == base.Commit {
				return out
			}
			out = append(out, c)
		}
		if cur.Parent == nil {
			return nil
		}
		if cur.Parent.Commit == base.Commit {
			return out
		}
		next := repo.byCommit[cur.Parent.Commit]
		if len(next) == 0 {
			return nil
		}
		cur = next[0].Run
	}
	return nil
}

// Chain returns the commits of r's history that the store knows: its own
// range and those of the releases of its repository along its parent chain,
// newest first.
func (s *Snapshot) Chain(r *Run) []model.Commit {
	repo := r.repo
	var out []model.Commit
	cur := r.Run
	for range len(repo.runs) + 1 {
		out = append(out, cur.Commits...)
		if cur.Parent == nil || len(repo.byCommit[cur.Parent.Commit]) == 0 {
			break
		}
		cur = repo.byCommit[cur.Parent.Commit][0].Run
	}
	return out
}

// Shipped returns the release of r's repository that commit sha first
// shipped in, or nil when it is in no release of the store: its run on r's
// machine, else the run its version resolves to.
func (s *Snapshot) Shipped(r *Run, sha string) *Run {
	rel := r.repo.shipped[sha]
	if rel == nil {
		return nil
	}
	l := r.line()
	if i, ok := l.versionAt[rel.Version]; ok {
		return l.releases[i]
	}
	return rel
}

// OnMachines returns the run of r's revision on each machine of its
// repository that measured it, ordered by machine key: r itself on r's
// machine, and on another the run r's version (a release) or commit
// resolves to there.
func (s *Snapshot) OnMachines(r *Run) []*Run {
	rev := r.Commit
	if r.Kind == model.KindRelease && r.Version != "" {
		rev = r.Version
	}
	var out []*Run
	for _, m := range r.repo.machines {
		q := r
		if m != r.Host {
			q = r.repo.ResolveOn(rev, m.Key)
		}
		if q != nil && q.Commit == r.Commit {
			out = append(out, q)
		}
	}
	return out
}
