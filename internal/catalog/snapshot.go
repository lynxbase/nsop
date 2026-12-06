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

// index finds the environments of the repository's runs, orders the
// releases of each, finds where its commits shipped, indexes its refs and
// names its runs.
func (repo *Repository) index() {
	repo.byCommit = make(map[string][]*Run)
	repo.shipped = make(map[string]*Run)
	repo.ids = make(map[string]*Run, len(repo.runs))
	repo.lines = make(map[string]*line)
	hosts := make(map[string]*Host)
	h := sha256.New()
	for _, r := range repo.runs {
		repo.byCommit[r.Commit] = append(repo.byCommit[r.Commit], r)
		repo.ids[r.ID] = r
		e := r.Env()
		id := e.ID()
		host := hosts[id]
		if host == nil {
			host = &Host{ID: id, Env: e, First: r.StartedAt, last: r.StartedAt}
			hosts[id] = host
			repo.hosts = append(repo.hosts, host)
			repo.lines[id] = &line{}
		}
		if r.StartedAt.Before(host.First) {
			host.First = r.StartedAt
		}
		if r.StartedAt.After(host.last) {
			host.Env, host.last = e, r.StartedAt
		}
		r.Host = host
		repo.lines[id].runs = append(repo.lines[id].runs, r)
		if r.Kind == model.KindRelease && r.Version != "" {
			fmt.Fprintf(h, "%s %s\n", r.ID, r.data.token)
		}
	}
	repo.releasesKey = hex.EncodeToString(h.Sum(nil))
	slices.SortFunc(repo.hosts, func(a, b *Host) int {
		return cmp.Or(a.First.Compare(b.First), strings.Compare(a.ID, b.ID))
	})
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
		name := r.ShortCommit()
		if r.Kind == model.KindRelease && r.Version != "" {
			name = r.Version
		}
		r.Ref, r.Address = name, name+"@"+r.Host.ID
		if repo.Resolve(name) != r {
			r.Ref = r.ID
		}
		if repo.ResolveIn(name, r.Host.ID) != r {
			r.Address = r.ID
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

// Resolve returns the run ref names in any repository, or nil, by the rules
// of ResolveIn.
func (s *Snapshot) Resolve(ref string) *Run {
	r, _ := ResolveIn(s.repos, ref)
	return r
}

// ResolveIn returns the run address names in one of repos, or nil. An
// address is a ref, optionally followed by "@" and an environment ID or a
// prefix of it of six hex digits or more: "26.12.2.9@dc4942fac865".
//
// A ref is a run id, a version or release tag, a full or short commit hash
// (seven characters or more), "latest", the newest release with results, or
// else a branch: the run with results of the newest commit on it, a nightly
// or commit run before a release; a run that names no branch is on main.
// Among the runs of one environment that match a version, tag or hash, the
// newest by start time with results wins; a run without results only when
// no other run matches.
//
// Without an environment, a run id names that run; a version, tag or hash
// names the run of the environment that measured it first (the earliest
// start among the matching runs with results, else among all), so that an
// address keeps naming the same run when another environment measures the
// revision later; "latest" and a branch name the newest of what each
// environment resolves them to. Across repositories the runs each
// repository resolves to compete by newerAcross.
//
// An environment prefix that matches several environments of repos is an
// *EnvironmentError; one that matches none is one too, unless the whole
// address names a run as a ref, such as a branch "fix@deadbeef".
func ResolveIn(repos []*Repository, address string) (*Run, error) {
	ref, env := SplitAddress(address)
	var id string
	if env != "" {
		ids := hostIDs(repos, env)
		switch {
		case len(ids) > 1:
			return nil, &EnvironmentError{Prefix: env, IDs: ids}
		case len(ids) == 0:
			if r := resolveBare(repos, address); r != nil {
				return r, nil
			}
			return nil, &EnvironmentError{Prefix: env}
		}
		id = ids[0]
	}
	if id == "" {
		return resolveBare(repos, ref), nil
	}
	var best *Run
	for _, repo := range repos {
		if r := repo.ResolveIn(ref, id); r != nil && (best == nil || newerAcross(r, best)) {
			best = r
		}
	}
	return best, nil
}

func resolveBare(repos []*Repository, ref string) *Run {
	var best *Run
	for _, repo := range repos {
		if r := repo.Resolve(ref); r != nil && (best == nil || newerAcross(r, best)) {
			best = r
		}
	}
	return best
}

// SplitAddress splits an address into its ref and environment: at the last
// "@" when what follows is six to twelve hex digits, else the whole address
// is the ref.
func SplitAddress(address string) (ref, env string) {
	i := strings.LastIndexByte(address, '@')
	if i < 0 {
		return address, ""
	}
	env = strings.ToLower(address[i+1:])
	if len(env) < 6 || len(env) > 12 || strings.Trim(env, "0123456789abcdef") != "" {
		return address, ""
	}
	return address[:i], env
}

// hostIDs returns the IDs of the environments of repos that start with
// prefix, sorted.
func hostIDs(repos []*Repository, prefix string) []string {
	var ids []string
	for _, repo := range repos {
		for _, h := range repo.hosts {
			if strings.HasPrefix(h.ID, prefix) && !slices.Contains(ids, h.ID) {
				ids = append(ids, h.ID)
			}
		}
	}
	slices.Sort(ids)
	return ids
}

// EnvironmentError is an environment prefix of an address that names no
// environment, or several.
type EnvironmentError struct {
	Prefix string
	// IDs are the environments the prefix matches; empty for none.
	IDs []string
}

func (e *EnvironmentError) Error() string {
	if len(e.IDs) == 0 {
		return fmt.Sprintf("no environment %s", e.Prefix)
	}
	return fmt.Sprintf("environment %s is ambiguous: %s", e.Prefix, strings.Join(e.IDs, ", "))
}

// Default returns the run a search of the repository looks in: the newest
// release with results, else its newest run with results, else its newest
// run.
func (repo *Repository) Default() *Run {
	if r := repo.Resolve("latest"); r != nil {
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
// run its parent release. Only runs with results of r's repository in r's
// environment count.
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
// among its ancestors, or nil when r's repository has none in the store in
// r's environment.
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

// line returns the runs of r's repository in r's environment.
func (r *Run) line() *line { return r.repo.lines[r.Host.ID] }

// releasesBefore returns the releases with a date before r's, oldest first.
func (l *line) releasesBefore(r *Run) []*Run {
	n, _ := slices.BinarySearchFunc(l.releases, r, func(q, r *Run) int { return q.Date.Compare(r.Date) })
	return l.releases[:n]
}

// History returns the releases a history of r covers, oldest first, ending
// with r: the six releases up to and including a release; for a nightly or
// commit run, the five releases up to its parent release (or, when the store
// does not have it, the five newest releases older than the run) and the run.
// The releases are those of r's repository in r's environment.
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
// shipped in, or nil when it is in no release of the store: its run in r's
// environment, else the run its version resolves to.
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
