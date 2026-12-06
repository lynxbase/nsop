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

// index orders the releases of the repository, finds where its commits
// shipped, indexes its refs and names its runs.
func (repo *Repository) index() {
	repo.versionAt = make(map[string]int)
	repo.byCommit = make(map[string][]*Run)
	repo.shipped = make(map[string]*Run)
	newest := make(map[string]*Run)
	h := sha256.New()
	for _, r := range repo.runs {
		repo.byCommit[r.Commit] = append(repo.byCommit[r.Commit], r)
		if r.Kind != model.KindRelease || r.Version == "" {
			continue
		}
		fmt.Fprintf(h, "%s %s\n", r.ID, r.data.token)
		if n := newest[r.Version]; r.HasResults() && (n == nil || r.StartedAt.After(n.StartedAt)) {
			newest[r.Version] = r
		}
	}
	repo.releasesKey = hex.EncodeToString(h.Sum(nil))
	for _, r := range newest {
		repo.releases = append(repo.releases, r)
	}
	slices.SortFunc(repo.releases, func(a, b *Run) int {
		return cmp.Or(a.Date.Compare(b.Date), a.StartedAt.Compare(b.StartedAt), strings.Compare(a.ID, b.ID))
	})
	for i, r := range repo.releases {
		repo.versionAt[r.Version] = i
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
		if i, ok := repo.versionAt[r.Version]; ok {
			repo.shipped[sha] = repo.releases[i]
		}
	}

	repo.refs = newRefIndex(repo.runs)
	for _, r := range repo.runs {
		if !r.HasResults() {
			continue
		}
		branch := cmp.Or(r.Branch, "main")
		if q := repo.refs.branches[branch]; q == nil || laterBranchHead(r, q) {
			repo.refs.branches[branch] = r
		}
	}
	if n := len(repo.releases); n > 0 {
		repo.refs.latest = repo.releases[n-1]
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
// Within a repository, when several runs match a version, tag or hash, the
// newest by start time with results wins; a run without results only when
// no other run matches. Across repositories the runs each repository
// resolves ref to compete by newerAcross.
func (s *Snapshot) Resolve(ref string) *Run { return ResolveIn(s.repos, ref) }

// ResolveIn returns the run ref names in one of repos, or nil, by the rules
// of Resolve.
func ResolveIn(repos []*Repository, ref string) *Run {
	var best *Run
	for _, repo := range repos {
		if r := repo.Resolve(ref); r != nil && (best == nil || newerAcross(r, best)) {
			best = r
		}
	}
	return best
}

// Default returns the run a search of the repository looks in: its newest
// release with results, else its newest run with results, else its newest
// run.
func (repo *Repository) Default() *Run {
	if repo.refs.latest != nil {
		return repo.refs.latest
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
// run its parent release. Only runs with results of r's repository count.
func (s *Snapshot) Previous(r *Run) *Run {
	repo := r.repo
	switch r.Kind {
	case model.KindRelease:
		if i, ok := repo.versionAt[r.Version]; ok {
			if i == 0 {
				return nil
			}
			return repo.releases[i-1]
		}
		before := repo.releasesBefore(r)
		if len(before) == 0 {
			return nil
		}
		return before[len(before)-1]
	case model.KindNightly:
		var prev *Run
		for _, q := range repo.runs {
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
// among its ancestors, or nil when r's repository has none in the store.
func (s *Snapshot) ParentRelease(r *Run) *Run {
	if r.Parent == nil {
		return nil
	}
	if i, ok := r.repo.versionAt[r.Parent.Version]; ok {
		return r.repo.releases[i]
	}
	return nil
}

// releasesBefore returns the releases with a date before r's, oldest first.
func (repo *Repository) releasesBefore(r *Run) []*Run {
	n, _ := slices.BinarySearchFunc(repo.releases, r, func(q, r *Run) int { return q.Date.Compare(r.Date) })
	return repo.releases[:n]
}

// History returns the releases a history of r covers, oldest first, ending
// with r: the six releases up to and including a release; for a nightly or
// commit run, the five releases up to its parent release (or, when the store
// does not have it, the five newest releases older than the run) and the run.
// The releases are those of r's repository.
func (s *Snapshot) History(r *Run) []*Run {
	repo := r.repo
	var before []*Run
	if i, ok := repo.versionAt[r.Version]; ok && r.Kind == model.KindRelease {
		before = repo.releases[:i]
	} else if p := s.ParentRelease(r); p != nil && r.Kind != model.KindRelease {
		before = repo.releases[:repo.versionAt[p.Version]+1]
	} else {
		before = repo.releasesBefore(r)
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
// shipped in, or nil when it is in no release of the store.
func (s *Snapshot) Shipped(r *Run, sha string) *Run {
	return r.repo.shipped[sha]
}
