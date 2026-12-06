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
	refs        refIndex
	// suites are the repository's suite results; nil when it has none.
	suites *SuiteRepository
}

// Runs returns the runs of the repository, newest first by date.
func (repo *Repository) Runs() []*Run { return repo.runs }

// Resolve returns the run of the repository that ref names, or nil, by the
// rules of Snapshot.Resolve.
func (repo *Repository) Resolve(ref string) *Run { return repo.refs.resolve(ref) }

// refIndex finds the run a ref names among the runs of one repository or of
// the whole snapshot without a scan of the runs.
type refIndex struct {
	ids map[string]*Run
	// names maps a version or a tag to the run that wins it.
	names map[string]*Run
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
		commits:  slices.Clone(runs),
		branches: make(map[string]*Run),
	}
	for _, r := range runs {
		x.ids[r.ID] = r
		for _, name := range []string{r.Version, r.Tag} {
			if q := x.names[name]; name != "" && (q == nil || better(r, q)) {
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
	best := x.names[ref]
	hash := strings.ToLower(ref)
	if len(hash) >= 7 && strings.Trim(hash, "0123456789abcdef") == "" {
		i, _ := slices.BinarySearchFunc(x.commits, hash, func(r *Run, h string) int { return strings.Compare(r.Commit, h) })
		for _, r := range x.commits[i:] {
			if !strings.HasPrefix(r.Commit, hash) {
				break
			}
			if best == nil || better(r, best) {
				best = r
			}
		}
	}
	if best != nil {
		return best
	}
	return x.branches[ref]
}

// newestFirst orders repositories by their newest run, newest first.
func newestFirst(a, b *Repository) int {
	return cmp.Or(b.LastRunAt.Compare(a.LastRunAt), strings.Compare(a.Slug, b.Slug))
}
