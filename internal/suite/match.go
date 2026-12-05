package suite

import (
	"strings"

	"github.com/lynxbase/nsop/internal/model"
)

// RunFacts is what matching needs of a micro benchmark run.
type RunFacts struct {
	Repository  string // slug
	Commit      string // full hash
	Tag         string
	Version     string
	Environment Environment
}

// FactsOfRun returns the facts of run r of the repository with slug repo.
func FactsOfRun(r *model.Run, repo string) RunFacts {
	return RunFacts{
		Repository:  repo,
		Commit:      r.Commit,
		Tag:         r.Tag,
		Version:     r.Version,
		Environment: EnvironmentOfRun(r),
	}
}

// Match is the outcome of matching a result with a run.
type Match int

const (
	// Matched: the result belongs next to the run.
	Matched Match = iota
	// NotOwn: the result is of another system than the repository's own,
	// which is never shown next to a run.
	NotOwn
	// OtherRepository: the result belongs to another repository.
	OtherRepository
	// OtherRevision: the result measured another commit.
	OtherRevision
	// OtherEnvironment: the result measured the run's commit in another
	// environment.
	OtherEnvironment
)

func (m Match) String() string {
	return [...]string{"matched", "not own", "other repository", "other revision", "other environment"}[m]
}

// MatchRun says whether result r belongs next to the run with facts f. It
// does when r is of the repository's own system, both name the same
// repository (slugs compared without regard to case), they measured the
// same revision and they ran in the same environment (equal
// Environment.ID).
//
// The same revision is the same commit when r records one. A result that
// records only a tag, which an operator can import by hand, has the same
// revision as a run with that tag, or with that version when the tag is
// written as one ("v26.12.2.9-stable" or "26.12.2.9").
//
// Checks run in this order, so a result of another commit in another
// environment is OtherRevision.
func MatchRun(r *Result, f RunFacts) Match {
	switch {
	case r.Revision == nil:
		return NotOwn
	case !strings.EqualFold(r.Repository, f.Repository):
		return OtherRepository
	case !sameRevision(r.Revision, f):
		return OtherRevision
	case r.Environment.ID() != f.Environment.ID():
		return OtherEnvironment
	}
	return Matched
}

func sameRevision(rev *Revision, f RunFacts) bool {
	if rev.Commit != "" {
		return rev.Commit == f.Commit
	}
	return f.Tag != "" && rev.Tag == f.Tag ||
		f.Version != "" && (rev.Tag == f.Version || rev.Version == f.Version)
}
