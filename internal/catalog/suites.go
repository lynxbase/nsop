package catalog

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
)

// SuiteRepository holds the suite results of one repository
// (docs/suites.md): its suites, and the results of each grouped by scale
// and machine, matched against the runs of the repository.
type SuiteRepository struct {
	// Slug is the slug of the repository's runs when the store has some,
	// else as the newest result writes it.
	Slug string
	// Repository is the repository of runs with this slug; nil when the
	// store has no runs of it.
	Repository *Repository
	// System is the own system, as its newest result names it; nil when
	// the store holds only other systems' results of the repository.
	System *SuiteSystem
	// Suites are ordered by key.
	Suites []*Suite
	// LastDate is the newest date of its results.
	LastDate string

	// byCommit holds the own results by commit; byTag those that record no
	// commit, by tag and by version.
	byCommit map[string][]*SuiteResult
	byTag    map[string][]*SuiteResult
}

// SuiteSystem is a system with results in a suite.
type SuiteSystem struct {
	Key, Name string
	Tags      []string
	// Language is the language of its query texts; empty when the suite
	// keeps none.
	Language string
	// Source is where another system's texts are published, as the suite
	// declares it.
	Source string
	Own    bool
}

// Suite is one suite of a repository with its results.
type Suite struct {
	Key, Title, Dataset, Methodology string
	// DefaultScale is the declared default scale when it has results, else
	// the scale of the newest result.
	DefaultScale string
	// Scales and Machines have results; scales in declared order, then by
	// rows, machines by key.
	Scales   []suite.Scale
	Machines []*Machine
	Queries  []suite.QueryDecl
	// Definition is the suite.json of the newest own result, by commit
	// date, that has one; nil when none has.
	Definition *suite.Definition
	// Results are every result of the suite, newest first (suite.Newer).
	Results []*SuiteResult
	// Systems by key.
	Systems map[string]*SuiteSystem

	repo   *SuiteRepository
	fields map[fieldKey]*Field
}

type fieldKey struct{ scale, machine string }

// Machine is what systems are compared on: an environment's machine.
type Machine struct {
	// Key is Environment.Machine, what URLs carry.
	Key string
	// Label is the key when the environment records a machine type or a
	// name; else the CPU, cores and memory, which an ID does not show:
	// "Apple M4 Pro, 12 cores, 24 GiB".
	Label string
	// Spec holds the cores, memory and disk that the environments of all
	// its results state alike: "32 cores, 125 GiB, gp3 1.5 TB"; empty when
	// they share none.
	Spec string
}

// Field is a suite at one scale and machine: the results that count there
// (suite.Pick).
type Field struct {
	Scale   suite.Scale
	Machine *Machine
	// Own holds the result that counts of each revision of the own system,
	// newest revision first.
	Own []*SuiteResult
	// Others holds the result that counts of each other system, whatever
	// its version, by system name.
	Others []*SuiteResult
}

// SuiteResult is a stored suite result.
type SuiteResult struct {
	ID string
	*suite.Result
	// Definition is the result's suite.json; nil without one.
	Definition *suite.Definition
	Machine    *Machine
	// EnvID is Result.Environment.ID().
	EnvID string
	// Run is, for an own result, the newest run of its repository and
	// revision in its environment, else in any environment; nil when the
	// store has none.
	Run *Run
	// Matched is set when Run is in the result's environment.
	Matched bool
	// Figure is an ok or partial own result's standing among the other
	// systems at its scale and machine; nil otherwise.
	Figure *Figure

	suite *Suite
}

// Figure is the score that places an own result (suite.Scored.Score: the
// combined one, the hot one under searchbench scoring), compared with the
// result that counts of every other system at its scale and machine, and
// its place among them, as the Systems screen ranks it (suite.Order).
// Score is nil when the suite's rules give none.
type Figure struct {
	Score     *float64
	Place, Of int
}

// Scoring returns the rules the suite is scored by: those of its
// Definition, nsop's own without one.
func (st *Suite) Scoring() suite.Scoring {
	if st.Definition == nil {
		return suite.ScoringNsop
	}
	return st.Definition.Scoring
}

// SuiteOf returns the suite the result belongs to.
func (r *SuiteResult) SuiteOf() *Suite { return r.suite }

// Own reports whether the result is of the repository's own system.
func (r *SuiteResult) Own() bool { return r.Revision != nil }

// Version is what the site shows as the result's version: the system's
// version, else the result's date.
func (r *SuiteResult) Version() string { return cmp.Or(r.System.Version, r.Date) }

// RevisionRef is what URLs carry for an own result's revision: the
// version, else the short commit, else the tag.
func (r *SuiteResult) RevisionRef() string {
	rev := r.Revision
	return cmp.Or(rev.Version, shortSHA(rev.Commit), rev.Tag)
}

// revisionKey tells the revisions of the own system apart.
func (r *SuiteResult) revisionKey() string {
	if r.Revision.Commit != "" {
		return r.Revision.Commit
	}
	return "tag " + r.Revision.Tag
}

// revisionTime orders revisions: the commit date, else the result's date.
func (r *SuiteResult) revisionTime() string {
	if d := r.Revision.CommitDate; d != nil {
		return d.UTC().Format(time.RFC3339)
	}
	return r.Date + "T00:00:00Z"
}

func (r *SuiteResult) stored() suite.Stored { return suite.Stored{ID: r.ID, Result: r.Result} }

// newerRevision orders own results newest revision first, then as
// suite.Newer does.
func newerRevision(a, b *SuiteResult) int {
	return cmp.Or(-strings.Compare(a.revisionTime(), b.revisionTime()), suite.Newer(a.stored(), b.stored()))
}

// MatchesRef reports whether ref names the revision of own result r: its
// version, tag, commit or a commit prefix of seven characters or more.
func (r *SuiteResult) MatchesRef(ref string) bool {
	rev := r.Revision
	if ref == "" || rev == nil {
		return false
	}
	return ref == rev.Version || ref == rev.Tag || ref == r.System.Version ||
		len(ref) >= 7 && rev.Commit != "" && strings.HasPrefix(rev.Commit, strings.ToLower(ref))
}

// resultData is what is read of a stored result, shared by the snapshots
// in which its result.json is unchanged.
type resultData struct {
	id, version string
	result      *suite.Result
	def         *suite.Definition
}

// loadResults reads the complete suite results of st, keeping those of old
// whose result.json is unchanged. A result that cannot be read is logged
// and left out.
func loadResults(st *store.Store, log *slog.Logger, old map[string]*resultData) ([]*resultData, error) {
	infos, err := st.SuiteResults()
	if err != nil {
		return nil, err
	}
	var out []*resultData
	for _, id := range slices.Sorted(maps.Keys(infos)) {
		version := infos[id].Version
		if d := old[id]; d != nil && d.version == version {
			out = append(out, d)
			continue
		}
		d, err := readResult(st, id, version)
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted by a replace since the listing
		}
		if err != nil {
			log.Warn("skip suite result", "id", id, "err", err)
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

func readResult(st *store.Store, id, version string) (*resultData, error) {
	b, err := st.ReadResultFile(id, store.ResultFile)
	if err != nil {
		return nil, err
	}
	r := new(suite.Result)
	if err := json.Unmarshal(b, r); err != nil {
		return nil, err
	}
	if r.Schema > suite.SchemaVersion {
		return nil, fmt.Errorf("schema %d is newer than this nsop reads (%d)", r.Schema, suite.SchemaVersion)
	}
	if r.Repository == "" || r.Suite == "" || r.Scale.Key == "" || r.System.Key == "" {
		return nil, errors.New("result.json lacks its repository, suite, scale or system")
	}
	// Results are validated before they are stored, but a store can be
	// written by other means; a time that no score can take would make the
	// answers that compare the result fail.
	if err := r.CheckTimes(); err != nil {
		return nil, fmt.Errorf("result.json: %w", err)
	}
	d := &resultData{id: id, version: version, result: r}
	if r.Revision == nil {
		return d, nil
	}
	b, err = st.ReadResultFile(id, suite.DefinitionFile)
	if errors.Is(err, fs.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	d.def = new(suite.Definition)
	if err := json.Unmarshal(b, d.def); err != nil {
		return nil, fmt.Errorf("%s: %w", suite.DefinitionFile, err)
	}
	return d, nil
}

// indexSuites groups the results of the snapshot by repository and suite,
// picks the results that count, matches own results with runs and computes
// their figures.
func (s *Snapshot) indexSuites(data []*resultData) {
	s.suitesBySlug = make(map[string]*SuiteRepository)
	s.suiteResults = make(map[string]*SuiteResult, len(data))
	suites := make(map[string]map[string]*Suite) // by slug key, then suite key
	var all []*SuiteResult
	for _, d := range data {
		r := &SuiteResult{ID: d.id, Result: d.result, Definition: d.def, EnvID: d.result.Environment.ID()}
		key := slugKey(r.Repository)
		repo := s.suitesBySlug[key]
		if repo == nil {
			repo = &SuiteRepository{Slug: r.Repository, Repository: s.bySlug[key], byCommit: map[string][]*SuiteResult{}, byTag: map[string][]*SuiteResult{}}
			if repo.Repository != nil {
				repo.Slug = repo.Repository.Slug
				repo.Repository.suites = repo
			}
			s.suitesBySlug[key] = repo
			s.suiteRepos = append(s.suiteRepos, repo)
			suites[key] = make(map[string]*Suite)
		}
		st := suites[key][r.Suite]
		if st == nil {
			st = &Suite{Key: r.Suite, Systems: map[string]*SuiteSystem{}, repo: repo, fields: map[fieldKey]*Field{}}
			suites[key][r.Suite] = st
			repo.Suites = append(repo.Suites, st)
		}
		r.suite = st
		st.Results = append(st.Results, r)
		s.suiteResults[r.ID] = r
		all = append(all, r)
	}

	for _, repo := range s.suiteRepos {
		slices.SortFunc(repo.Suites, func(a, b *Suite) int { return strings.Compare(a.Key, b.Key) })
		for _, st := range repo.Suites {
			st.index()
			if len(st.Results) > 0 && st.Results[0].Date > repo.LastDate {
				repo.LastDate = st.Results[0].Date
			}
		}
		repo.index()
	}
	slices.SortFunc(s.suiteRepos, func(a, b *SuiteRepository) int {
		return cmp.Or(-strings.Compare(a.LastDate, b.LastDate), strings.Compare(a.Slug, b.Slug))
	})
	for _, r := range all {
		if r.Own() && r.suite.repo.Repository != nil {
			r.Run, r.Matched = r.suite.repo.Repository.runOf(r)
		}
	}
}

// index orders the suite's results, describes the suite and its systems
// and machines, and picks the results that count at each scale and
// machine.
func (st *Suite) index() {
	slices.SortFunc(st.Results, func(a, b *SuiteResult) int { return suite.Newer(a.stored(), b.stored()) })

	var own []*SuiteResult
	for _, r := range st.Results {
		if r.Own() {
			own = append(own, r)
		}
	}
	slices.SortStableFunc(own, newerRevision)
	for _, r := range own {
		if r.Definition != nil {
			st.Definition = r.Definition
			break
		}
	}
	st.Title = st.Key
	declared := map[string]int{}
	if d := st.Definition; d != nil {
		st.Title, st.Dataset, st.Methodology, st.Queries = cmp.Or(d.Title, d.Key), d.Dataset, d.Methodology, d.Queries
		for i, sc := range d.Scales {
			declared[sc.Key] = i
		}
	}
	if len(st.Queries) == 0 {
		seen := map[string]bool{}
		for _, r := range st.Results {
			for _, q := range r.Queries {
				if !seen[q.Key] {
					seen[q.Key] = true
					st.Queries = append(st.Queries, suite.QueryDecl{Key: q.Key})
				}
			}
		}
	}

	// Systems, as their newest result names them.
	for _, r := range st.Results {
		if st.Systems[r.System.Key] != nil {
			continue
		}
		sys := &SuiteSystem{Key: r.System.Key, Name: cmp.Or(r.System.Name, r.System.Key), Tags: r.System.Tags, Own: r.Own()}
		if d := st.Definition; d != nil {
			if d.System.Key == sys.Key {
				sys.Language = d.System.Language
			}
			for _, o := range d.Systems {
				if o.Key == sys.Key {
					sys.Language, sys.Source = o.Language, o.Source
				}
			}
		}
		st.Systems[sys.Key] = sys
		if sys.Own && st.repo.System == nil {
			st.repo.System = sys
		}
	}

	// Scales and machines with results.
	scales := map[string]suite.Scale{}
	envs := map[string][]model.Environment{}
	for _, r := range st.Results {
		scales[r.Scale.Key] = r.Scale
		m := r.Environment.Machine()
		envs[m] = append(envs[m], r.Environment)
	}
	for _, sc := range scales {
		st.Scales = append(st.Scales, sc)
	}
	slices.SortFunc(st.Scales, func(a, b suite.Scale) int {
		ia, oka := declared[a.Key]
		ib, okb := declared[b.Key]
		switch {
		case oka && okb:
			return cmp.Compare(ia, ib)
		case oka != okb:
			if oka {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Rows, b.Rows), strings.Compare(a.Key, b.Key))
	})
	machines := map[string]*Machine{}
	for key, es := range envs {
		m := describeMachine(key, es)
		machines[key] = m
		st.Machines = append(st.Machines, m)
	}
	slices.SortFunc(st.Machines, func(a, b *Machine) int { return strings.Compare(a.Key, b.Key) })

	if d := st.Definition; d != nil {
		if _, ok := scales[d.DefaultScale]; ok {
			st.DefaultScale = d.DefaultScale
		}
	}
	if st.DefaultScale == "" {
		st.DefaultScale = st.Results[0].Scale.Key
	}

	// The results that count at each scale and machine.
	groups := map[fieldKey]map[string][]suite.Stored{} // by revision or system
	byID := map[string]*SuiteResult{}
	for _, r := range st.Results {
		r.Machine = machines[r.Environment.Machine()]
		byID[r.ID] = r
		k := fieldKey{r.Scale.Key, r.Machine.Key}
		if groups[k] == nil {
			groups[k] = map[string][]suite.Stored{}
			st.fields[k] = &Field{Scale: r.Scale, Machine: r.Machine}
		}
		g := "system " + r.System.Key
		if r.Own() {
			g = "revision " + r.revisionKey()
		}
		groups[k][g] = append(groups[k][g], r.stored())
	}
	for k, g := range groups {
		f := st.fields[k]
		for _, results := range g {
			p, _ := suite.Pick(results)
			r := byID[p.ID]
			if r.Own() {
				f.Own = append(f.Own, r)
			} else {
				f.Others = append(f.Others, r)
			}
		}
		slices.SortFunc(f.Own, newerRevision)
		slices.SortFunc(f.Others, func(a, b *SuiteResult) int {
			return cmp.Or(strings.Compare(st.Systems[a.System.Key].Name, st.Systems[b.System.Key].Name), strings.Compare(a.System.Key, b.System.Key))
		})
	}

	// The figure of every usable own result against the others at its
	// scale and machine.
	keys := st.QueryKeys()
	for _, r := range own {
		if !suite.Usable(r.Result) {
			continue
		}
		f := st.fields[fieldKey{r.Scale.Key, r.Machine.Key}]
		compared := []*suite.Result{r.Result}
		for _, o := range f.Others {
			if suite.Usable(o.Result) {
				compared = append(compared, o.Result)
			}
		}
		scored, _ := suite.Compare(compared, nil, keys, st.Scoring())
		r.Figure = &Figure{Score: scored[0].Score(), Place: suite.Places(scored)[0], Of: len(scored)}
	}
}

// describeMachine names machine key from the environments of its results.
// Its spec holds only the facts every environment states alike, so that
// it is true of every result on the machine whatever their order.
func describeMachine(key string, envs []model.Environment) *Machine {
	common := func(fact func(model.Environment) string) string {
		first := fact(envs[0])
		for _, e := range envs[1:] {
			if fact(e) != first {
				return ""
			}
		}
		return first
	}
	cores := common(func(e model.Environment) string {
		if e.Cores <= 0 {
			return ""
		}
		return fmt.Sprintf("%d cores", e.Cores)
	})
	memory := common(func(e model.Environment) string {
		if e.MemoryBytes <= 0 {
			return ""
		}
		return fmt.Sprintf("%d GiB", (e.MemoryBytes+1<<29)>>30)
	})
	spec := nonEmpty(cores, memory)
	m := &Machine{Key: key, Label: key}
	if common(func(e model.Environment) string { return e.MachineType + e.Name }) == "" {
		cpu := common(func(e model.Environment) string { return e.CPU })
		if label := strings.Join(append(nonEmpty(cpu), spec...), ", "); label != "" {
			m.Label = label
		}
	}
	spec = append(spec, nonEmpty(common(func(e model.Environment) string { return e.Disk }))...)
	m.Spec = strings.Join(spec, ", ")
	return m
}

func nonEmpty(s ...string) []string {
	return slices.DeleteFunc(s, func(x string) bool { return x == "" })
}

// index indexes the own results of the repository by revision.
func (repo *SuiteRepository) index() {
	for _, st := range repo.Suites {
		for _, r := range st.Results {
			switch {
			case !r.Own():
			case r.Revision.Commit != "":
				repo.byCommit[r.Revision.Commit] = append(repo.byCommit[r.Revision.Commit], r)
			default:
				for _, name := range []string{r.Revision.Tag, r.Revision.Version} {
					if name != "" {
						repo.byTag[name] = append(repo.byTag[name], r)
					}
				}
			}
		}
	}
}

// resultsOf returns the own results of the repository that measured the
// revision of run, in any environment, each with how it matches the run.
func (repo *SuiteRepository) resultsOf(run *Run) []matched {
	cands := slices.Clone(repo.byCommit[run.Commit])
	for _, name := range []string{run.Tag, run.Version} {
		for _, r := range repo.byTag[name] {
			if !slices.Contains(cands, r) {
				cands = append(cands, r)
			}
		}
	}
	facts := suite.FactsOfRun(run.Run, repo.Slug)
	var out []matched
	for _, r := range cands {
		switch suite.MatchRun(r.Result, facts) {
		case suite.Matched:
			out = append(out, matched{r, true})
		case suite.OtherEnvironment:
			out = append(out, matched{r, false})
		}
	}
	return out
}

type matched struct {
	r  *SuiteResult
	ok bool
}

// runOf returns the run of own result r: the newest of the repository's
// runs of its revision in its environment, else in any environment.
func (repo *Repository) runOf(r *SuiteResult) (*Run, bool) {
	cands := repo.byCommit[r.Revision.Commit]
	if r.Revision.Commit == "" {
		cands = nil
		for _, run := range repo.runs {
			if name := r.Revision.Tag; name != "" && (run.Tag == name || run.Version == name) || run.Version != "" && run.Version == r.Revision.Version {
				cands = append(cands, run)
			}
		}
	}
	var other *Run
	for _, run := range cands { // newest first
		switch suite.MatchRun(r.Result, suite.FactsOfRun(run.Run, repo.Slug)) {
		case suite.Matched:
			return run, true
		case suite.OtherEnvironment:
			if other == nil {
				other = run
			}
		}
	}
	return other, false
}

// QueryKeys returns the keys of the suite's queries in order.
func (st *Suite) QueryKeys() []string {
	keys := make([]string, len(st.Queries))
	for i, q := range st.Queries {
		keys[i] = q.Key
	}
	return keys
}

// Repo returns the repository the suite belongs to.
func (st *Suite) Repo() *SuiteRepository { return st.repo }

// Field returns the suite at scale and machine, or nil when it has no
// result there.
func (st *Suite) Field(scale, machine string) *Field { return st.fields[fieldKey{scale, machine}] }

// DefaultMachine returns the machine of the newest own result at scale,
// else the first machine with a result at scale; nil when none has.
func (st *Suite) DefaultMachine(scale string) *Machine {
	var newest *SuiteResult
	for _, r := range st.Results {
		if r.Own() && r.Scale.Key == scale && (newest == nil || newerRevision(r, newest) < 0) {
			newest = r
		}
	}
	if newest != nil {
		return newest.Machine
	}
	for _, m := range st.Machines {
		if st.Field(scale, m.Key) != nil {
			return m
		}
	}
	return nil
}

// Machine returns the machine with key, or nil.
func (st *Suite) Machine(key string) *Machine {
	for _, m := range st.Machines {
		if m.Key == key {
			return m
		}
	}
	return nil
}

// Scale returns the scale with key and whether the suite has results at it.
func (st *Suite) Scale(key string) (suite.Scale, bool) {
	for _, sc := range st.Scales {
		if sc.Key == key {
			return sc, true
		}
	}
	return suite.Scale{}, false
}

// Suite returns the suite with key, or nil.
func (repo *SuiteRepository) Suite(key string) *Suite {
	for _, st := range repo.Suites {
		if st.Key == key {
			return st
		}
	}
	return nil
}

// SuiteRepositories returns the repositories with suite results, most
// recently measured first.
func (s *Snapshot) SuiteRepositories() []*SuiteRepository { return s.suiteRepos }

// SuiteRepository returns the suite results of the repository with slug,
// compared without regard to case, or nil.
func (s *Snapshot) SuiteRepository(slug string) *SuiteRepository {
	return s.suitesBySlug[slugKey(slug)]
}

// SuiteResult returns the result with id, or nil.
func (s *Snapshot) SuiteResult(id string) *SuiteResult { return s.suiteResults[id] }

// Suites returns the suite results of the repository; nil when it has
// none.
func (repo *Repository) Suites() *SuiteRepository { return repo.suites }

// RunSuite is what the store holds of one suite at one scale for a run.
type RunSuite struct {
	Suite *Suite
	Scale string
	// Result is the result that counts among those that match the run;
	// when none does, among the results of the run's revision in other
	// environments; nil when there are neither.
	Result *SuiteResult
	// Matched is set when Result matches the run.
	Matched bool
}

// State names what the Releases page shows (docs/suites.md, "Releases"):
// "ok", "partial" or "failed" for a matching result, "other-environment"
// when only results in other environments exist, "not-run" when none
// does.
func (rs RunSuite) State() string {
	switch {
	case rs.Result == nil:
		return "not-run"
	case !rs.Matched:
		return "other-environment"
	}
	return string(rs.Result.Status)
}

// RunSuites returns, for a run of a repository with suite results, one
// entry per suite at its default scale; with every set, one per suite and
// scale of the results of the run's revision instead. It returns nil for a
// run of a repository without suite results.
func (s *Snapshot) RunSuites(run *Run, every bool) []RunSuite {
	repo := run.repo.suites
	if repo == nil {
		return nil
	}
	type key struct {
		suite *Suite
		scale string
	}
	groups := map[key][]matched{}
	for _, m := range repo.resultsOf(run) {
		k := key{m.r.suite, m.r.Scale.Key}
		groups[k] = append(groups[k], m)
	}
	pick := func(ms []matched) RunSuite {
		var in, out []suite.Stored
		byID := map[string]*SuiteResult{}
		for _, m := range ms {
			byID[m.r.ID] = m.r
			if m.ok {
				in = append(in, m.r.stored())
			} else {
				out = append(out, m.r.stored())
			}
		}
		if p, ok := suite.Pick(in); ok {
			return RunSuite{Result: byID[p.ID], Matched: true}
		}
		if p, ok := suite.Pick(out); ok {
			return RunSuite{Result: byID[p.ID]}
		}
		return RunSuite{}
	}
	out := []RunSuite{}
	if !every {
		for _, st := range repo.Suites {
			rs := pick(groups[key{st, st.DefaultScale}])
			rs.Suite, rs.Scale = st, st.DefaultScale
			out = append(out, rs)
		}
		return out
	}
	for _, st := range repo.Suites {
		for _, sc := range st.Scales {
			if ms := groups[key{st, sc.Key}]; len(ms) > 0 {
				rs := pick(ms)
				rs.Suite, rs.Scale = st, sc.Key
				out = append(out, rs)
			}
		}
	}
	return out
}

type resultFileKey struct{ id, rel string }

// ReadResultFile reads a file of result r by its path in the result
// directory. Results are written once, so an object store's files are kept
// in the cache of small files by result ID.
func (c *Catalog) ReadResultFile(r *SuiteResult, rel string) ([]byte, error) {
	if c.objects == nil {
		return c.st.ReadResultFile(r.ID, rel)
	}
	key := resultFileKey{r.ID, rel}
	if b, ok := c.objects.get(key); ok {
		return b, nil
	}
	b, err := c.st.ReadResultFile(r.ID, rel)
	if err == nil {
		c.objects.add(key, b)
	}
	return b, err
}

// Result IDs hold the SHA-256 of result.json, so these keys stay valid
// across reloads, unlike the keys of run profiles. The module is part of
// them: a run of the result's revision stored later names it.
type (
	resultProfileKey struct{ id, file, module string }
	resultTreeKey    struct {
		id, file, module string
		typ              profile.SampleType
	}
)

// ResultProfile returns the pprof file of result r at path file in its
// directory, parsed with module as the main module ("" when unknown).
func (c *Catalog) ResultProfile(r *SuiteResult, file, module string) (*profile.Profile, error) {
	v, err := c.profiles.get(resultProfileKey{r.ID, file, module}, func() (any, error) {
		b, err := c.ReadResultFile(r, file)
		if err != nil {
			return nil, err
		}
		return profile.Parse(bytes.NewReader(b), module)
	})
	if err != nil {
		return nil, err
	}
	return v.(*profile.Profile), nil
}

// ResultTree returns the call tree of type t of a pprof file of result r
// (see ResultProfile). The tree is shared: callers must not modify it.
func (c *Catalog) ResultTree(r *SuiteResult, file, module string, t profile.SampleType) (*profile.Tree, error) {
	v, err := c.profiles.get(resultTreeKey{r.ID, file, module, t}, func() (any, error) {
		p, err := c.ResultProfile(r, file, module)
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
