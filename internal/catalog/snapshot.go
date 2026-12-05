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

// Snapshot is the store at one change token: every run, named and ordered.
// It does not change once built.
type Snapshot struct {
	// Token changes whenever the store's change token or a run of the
	// snapshot does.
	Token string

	runs []*Run // newest first by Date
	byID map[string]*Run
	// releases holds the newest run with results of each version, oldest
	// release first.
	releases  []*Run
	versionAt map[string]int // position in releases
	byCommit  map[string][]*Run
	// shipped maps a commit to the release it first shipped in.
	shipped map[string]*Run
	// releasesKey changes whenever a release run is added, removed or
	// changed, which is when commit chains and shipped releases can change.
	releasesKey string
}

func newSnapshot(token string, data []*runData) *Snapshot {
	s := &Snapshot{
		Token:     token,
		byID:      make(map[string]*Run),
		versionAt: make(map[string]int),
		byCommit:  make(map[string][]*Run),
		shipped:   make(map[string]*Run),
	}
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
		s.byID[r.ID] = r
		s.byCommit[r.Commit] = append(s.byCommit[r.Commit], r)
	}
	slices.SortFunc(s.runs, func(a, b *Run) int {
		return cmp.Or(b.Date.Compare(a.Date), b.StartedAt.Compare(a.StartedAt), strings.Compare(b.ID, a.ID))
	})

	newest := make(map[string]*Run)
	h := sha256.New()
	for _, r := range s.runs {
		if r.Kind != model.KindRelease || r.Version == "" {
			continue
		}
		fmt.Fprintf(h, "%s %s\n", r.ID, r.data.token)
		if n := newest[r.Version]; r.HasResults() && (n == nil || r.StartedAt.After(n.StartedAt)) {
			newest[r.Version] = r
		}
	}
	s.releasesKey = hex.EncodeToString(h.Sum(nil))
	for _, r := range newest {
		s.releases = append(s.releases, r)
	}
	slices.SortFunc(s.releases, func(a, b *Run) int {
		return cmp.Or(a.Date.Compare(b.Date), a.StartedAt.Compare(b.StartedAt), strings.Compare(a.ID, b.ID))
	})
	for i, r := range s.releases {
		s.versionAt[r.Version] = i
	}

	// A commit first shipped in the oldest release whose own range holds it.
	for i := len(s.runs) - 1; i >= 0; i-- {
		r := s.runs[i]
		if r.Kind != model.KindRelease || r.Version == "" {
			continue
		}
		for _, c := range r.Commits {
			if _, ok := s.shipped[c.SHA]; !ok {
				s.shipped[c.SHA] = r
			}
		}
	}
	for sha, r := range s.shipped {
		if i, ok := s.versionAt[r.Version]; ok {
			s.shipped[sha] = s.releases[i]
		}
	}

	for _, r := range s.runs {
		r.Ref = r.ShortCommit()
		if r.Kind == model.KindRelease && r.Version != "" {
			r.Ref = r.Version
		}
		if s.Resolve(r.Ref) != r {
			r.Ref = r.ID
		}
	}
	return s
}

// Runs returns every run, newest first by date.
func (s *Snapshot) Runs() []*Run { return s.runs }

// Repo returns the repository of the newest run.
func (s *Snapshot) Repo() model.Repo {
	if len(s.runs) == 0 {
		return model.Repo{}
	}
	return s.runs[0].Repo
}

// Resolve returns the run ref names, or nil. A ref is a run id, a version or
// release tag, a full or short commit hash (seven characters or more),
// "latest", the newest release with results, or else a branch, the newest
// run of it that branchHead finds. When several runs match a version, tag or
// hash, the newest by start time with results wins; a run without results
// only when no other run matches.
func (s *Snapshot) Resolve(ref string) *Run {
	if r, ok := s.byID[ref]; ok {
		return r
	}
	if ref == "latest" {
		if len(s.releases) == 0 {
			return nil
		}
		return s.releases[len(s.releases)-1]
	}
	hash := strings.ToLower(ref)
	isHash := len(hash) >= 7 && strings.Trim(hash, "0123456789abcdef") == ""
	var best *Run
	for _, r := range s.runs {
		if r.Version != ref && r.Tag != ref && (!isHash || !strings.HasPrefix(r.Commit, hash)) {
			continue
		}
		if best == nil || better(r, best) {
			best = r
		}
	}
	if best != nil {
		return best
	}
	return s.branchHead(ref)
}

// branchHead returns the run with results of the newest commit on branch,
// or nil. Nightly and commit runs win over releases. A run that names no
// branch is on main, as its label says.
func (s *Snapshot) branchHead(branch string) *Run {
	var best *Run
	for _, r := range s.runs {
		if !r.HasResults() || cmp.Or(r.Branch, "main") != branch {
			continue
		}
		if best == nil {
			best = r
			continue
		}
		if rel := r.Kind == model.KindRelease; rel != (best.Kind == model.KindRelease) {
			if !rel {
				best = r
			}
			continue
		}
		if commitBefore(best, r) {
			best = r
		}
	}
	return best
}

// better reports whether r wins over q among runs a ref matches.
func better(r, q *Run) bool {
	if r.HasResults() != q.HasResults() {
		return r.HasResults()
	}
	return r.StartedAt.After(q.StartedAt)
}

// Previous returns the run r compares with, or nil: for a release the
// release before it, for a nightly the nightly of the newest earlier commit
// on the same branch, or its parent release when there is none, for a commit
// run its parent release. Only runs with results count.
func (s *Snapshot) Previous(r *Run) *Run {
	switch r.Kind {
	case model.KindRelease:
		if i, ok := s.versionAt[r.Version]; ok {
			if i == 0 {
				return nil
			}
			return s.releases[i-1]
		}
		before := s.releasesBefore(r)
		if len(before) == 0 {
			return nil
		}
		return before[len(before)-1]
	case model.KindNightly:
		var prev *Run
		for _, q := range s.runs {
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
// among its ancestors, or nil when the store has none.
func (s *Snapshot) ParentRelease(r *Run) *Run {
	if r.Parent == nil {
		return nil
	}
	if i, ok := s.versionAt[r.Parent.Version]; ok {
		return s.releases[i]
	}
	return nil
}

// releasesBefore returns the releases with a date before r's, oldest first.
func (s *Snapshot) releasesBefore(r *Run) []*Run {
	n, _ := slices.BinarySearchFunc(s.releases, r, func(q, r *Run) int { return q.Date.Compare(r.Date) })
	return s.releases[:n]
}

// History returns the releases a history of r covers, oldest first, ending
// with r: the six releases up to and including a release; for a nightly or
// commit run, the five releases up to its parent release (or, when the store
// does not have it, the five newest releases older than the run) and the run.
func (s *Snapshot) History(r *Run) []*Run {
	var before []*Run
	if i, ok := s.versionAt[r.Version]; ok && r.Kind == model.KindRelease {
		before = s.releases[:i]
	} else if p := s.ParentRelease(r); p != nil && r.Kind != model.KindRelease {
		before = s.releases[:s.versionAt[p.Version]+1]
	} else {
		before = s.releasesBefore(r)
	}
	before = before[max(0, len(before)-(historyLen-1)):]
	return append(slices.Clone(before), r)
}

// Commits returns the commits in base..head, newest first, from the commit
// lists of head and the releases along its parent chain. It is nil when the
// chain does not reach base's commit.
func (s *Snapshot) Commits(base, head *Run) []model.Commit {
	out := []model.Commit{}
	if base.Commit == head.Commit {
		return out
	}
	cur := head.Run
	for range len(s.runs) + 1 {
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
		next := s.byCommit[cur.Parent.Commit]
		if len(next) == 0 {
			return nil
		}
		cur = next[0].Run
	}
	return nil
}

// Chain returns the commits of r's history that the store knows: its own
// range and those of the releases along its parent chain, newest first.
func (s *Snapshot) Chain(r *Run) []model.Commit {
	var out []model.Commit
	cur := r.Run
	for range len(s.runs) + 1 {
		out = append(out, cur.Commits...)
		if cur.Parent == nil || len(s.byCommit[cur.Parent.Commit]) == 0 {
			break
		}
		cur = s.byCommit[cur.Parent.Commit][0].Run
	}
	return out
}

// Shipped returns the release commit sha first shipped in, or nil when it is
// in no release of the store.
func (s *Snapshot) Shipped(sha string) *Run {
	return s.shipped[sha]
}
