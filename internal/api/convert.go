package api

import (
	"cmp"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/release"
	"github.com/lynxbase/nsop/internal/source"
	"github.com/lynxbase/nsop/internal/stats"
)

// Units the benchmark table has columns for; any other unit is custom.
const (
	secPerOp    = "sec/op"
	bytesPerSec = "B/s"
	bytesPerOp  = "B/op"
	allocsPerOp = "allocs/op"
)

func isStandardUnit(u string) bool {
	return u == secPerOp || u == bytesPerSec || u == bytesPerOp || u == allocsPerOp
}

func ptr[T any](v T) *T { return &v }

// optString is nil for an empty string.
func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// num keeps NaN and infinities, which JSON cannot carry, out of a value
// the contract requires.
func num(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return x
}

// opt is nil for NaN and infinities.
func opt(x float64) *float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return &x
}

func optPtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	return opt(*p)
}

// finite returns values, or a copy without NaN and infinities when it has
// any. values may be shared and is not modified.
func finite(values []float64) []float64 {
	if !slices.ContainsFunc(values, func(x float64) bool { return math.IsNaN(x) || math.IsInf(x, 0) }) {
		return values
	}
	out := make([]float64, len(values))
	for i, x := range values {
		out[i] = num(x)
	}
	return out
}

func repository(repo *catalog.Repository) Repository {
	out := Repository{
		RepoInfo:     RepoInfo{Module: repo.Repo.Module, GitHub: optString(repo.Repo.GitHub), URL: githubURL(repo.Repo, "")},
		Slug:         repo.Slug,
		Runs:         len(repo.Runs()),
		LastRunAt:    repo.LastRunAt,
		Environments: []RepoEnvironment{},
	}
	for _, h := range repo.Hosts() {
		out.Environments = append(out.Environments, RepoEnvironment{
			ID:          h.ID,
			Runs:        len(repo.RunsIn(h.ID)),
			Environment: environment(h.Env),
		})
	}
	return out
}

// githubURL is the URL of a page of the repository on GitHub, or nil when
// the run does not name its GitHub repository.
func githubURL(repo model.Repo, page string) *string {
	if repo.GitHub == "" {
		return nil
	}
	u := "https://github.com/" + repo.GitHub + page
	return &u
}

func runRef(r *catalog.Run) RunRef {
	ref := RunRef{
		ID:            r.ID,
		Ref:           r.Ref,
		Kind:          string(r.Kind),
		Label:         r.Label,
		Commit:        r.Commit,
		ShortCommit:   r.ShortCommit(),
		Branch:        optString(r.Branch),
		Date:          r.Date,
		Status:        string(r.Status),
		Repo:          r.Repository().Slug,
		EnvironmentID: r.Host.ID,
		Address:       r.Address,
	}
	if r.Kind == model.KindRelease {
		ref.Version = optString(r.Version)
	}
	return ref
}

func runRefPtr(r *catalog.Run) *RunRef {
	if r == nil {
		return nil
	}
	return ptr(runRef(r))
}

// sourceLink links source path p of run at line, or at line..endLine when
// endLine is after line.
func sourceLink(run *model.Run, p string, line, endLine int) *SourceLink {
	l := &SourceLink{Path: p, File: source.Short(p), Line: line, URL: optString(source.Link(run, p, line, endLine))}
	if endLine > line {
		l.EndLine = &endLine
	}
	return l
}

func locationLink(run *model.Run, loc *model.Location) *SourceLink {
	if loc == nil || loc.File == "" {
		return nil
	}
	return sourceLink(run, loc.File, loc.Line, loc.EndLine)
}

func commitURL(repo model.Repo, sha string) *string {
	return githubURL(repo, "/commit/"+sha)
}

var commitLabels = map[release.CommitType]string{
	release.Breaking: "Backward incompatible",
	release.Feat:     "New feature",
	release.Perf:     "Performance",
	release.Fix:      "Bug fix",
}

func commitInfo(repo model.Repo, c model.Commit) CommitInfo {
	typ, subject := release.ParseSubject(c.Subject)
	return CommitInfo{
		SHA:     c.SHA,
		Short:   c.SHA[:min(7, len(c.SHA))],
		Subject: subject,
		Type:    string(typ),
		Label:   optString(commitLabels[typ]),
		Date:    c.Date,
		URL:     commitURL(repo, c.SHA),
	}
}

// commitInfos is nil for an unknown range and never nil otherwise.
func commitInfos(repo model.Repo, commits []model.Commit) []CommitInfo {
	if commits == nil {
		return nil
	}
	out := make([]CommitInfo, len(commits))
	for i, c := range commits {
		out[i] = commitInfo(repo, c)
	}
	return out
}

func delta(d stats.Delta) Delta {
	return Delta{Pct: optPtr(d.Pct), Significant: d.Significant}
}

// profileTypes lists the sample types the profile files of b offer.
func profileTypes(b *model.Benchmark) []string {
	types := []string{}
	for _, t := range profile.SampleTypes {
		if _, ok := b.Profiles[t.File()]; ok {
			types = append(types, string(t))
		}
	}
	return types
}

// metricValues returns the samples of unit in b, or nil.
func metricValues(b *model.Benchmark, unit string) []float64 {
	for _, m := range b.Metrics {
		if m.Unit == unit && len(m.Values) > 0 {
			return m.Values
		}
	}
	return nil
}

// units returns the units of b in tab order: sec/op, B/op, allocs/op, B/s,
// then custom units by name.
func units(b *model.Benchmark) []string {
	return stats.Units(&model.Results{Benchmarks: []model.Benchmark{*b}})
}

// medianIters is the median b.N of b, rounded.
func medianIters(b *model.Benchmark) int64 {
	if len(b.Iterations) == 0 {
		return 0
	}
	n := slices.Clone(b.Iterations)
	slices.Sort(n)
	m := len(n) / 2
	if len(n)%2 == 1 {
		return n[m]
	}
	return int64(math.Round(float64(n[m-1]+n[m]) / 2))
}

// rowMetrics are the medians of a benchmark's standard units and its custom
// units, as a table row shows them.
type rowMetrics struct {
	secPerOp                          float64
	ciPct                             *float64
	bytesPerSec, bytesPerOp, allocsOp *float64
	custom                            []CustomValue
}

func metricsOf(b *model.Benchmark) rowMetrics {
	var m rowMetrics
	m.custom = []CustomValue{}
	for _, u := range units(b) {
		s := stats.Summarize(metricValues(b, u))
		switch u {
		case secPerOp:
			m.secPerOp, m.ciPct = num(s.Median), optPtr(s.CIPct)
		case bytesPerSec:
			m.bytesPerSec = opt(s.Median)
		case bytesPerOp:
			m.bytesPerOp = opt(s.Median)
		case allocsPerOp:
			m.allocsOp = opt(s.Median)
		default:
			m.custom = append(m.custom, CustomValue{Unit: u, Value: num(s.Median)})
		}
	}
	return m
}

// benchmarkIn returns benchmark k of run, or nil when the run lacks it.
func benchmarkIn(run *catalog.Run, k stats.Key) (*model.Benchmark, error) {
	i, err := run.Benchmark(k.Package, k.Name)
	if err != nil || i < 0 {
		return nil, err
	}
	res, err := run.Results()
	if err != nil {
		return nil, err
	}
	return &res.Benchmarks[i], nil
}

func historyRefs(runs []*catalog.Run) []RunRef {
	refs := make([]RunRef, len(runs))
	for i, r := range runs {
		refs[i] = runRef(r)
	}
	return refs
}

// historyMedians returns the median sec/op of benchmark k in each of runs,
// nil where a run lacks it.
func historyMedians(runs []*catalog.Run, k stats.Key) ([]*float64, error) {
	out := make([]*float64, len(runs))
	for i, r := range runs {
		b, err := benchmarkIn(r, k)
		if err != nil {
			return nil, err
		}
		if b == nil {
			continue
		}
		if v := metricValues(b, secPerOp); v != nil {
			out[i] = opt(stats.Summarize(v).Median)
		}
	}
	return out, nil
}

// resolveRun returns the run the path's {ref} names.
func resolveRun(r *http.Request) (*catalog.Run, error) {
	return lookupRun(r, r.PathValue("ref"))
}

// lookupRun returns the run address names in the repository of the repo
// parameter, or without one the newest run it names in any repository.
func lookupRun(r *http.Request, address string) (*catalog.Run, error) {
	repos := snapshot(r).Repositories()
	var scope *catalog.Repository
	if slug := r.URL.Query().Get("repo"); slug != "" {
		if scope = snapshot(r).Repository(slug); scope == nil {
			return nil, unknownRepository(slug)
		}
		repos = []*catalog.Repository{scope}
	}
	return resolveIn(repos, scope, address)
}

// lookupRunIn returns the run of repo that address names.
func lookupRunIn(repo *catalog.Repository, address string) (*catalog.Run, error) {
	return resolveIn([]*catalog.Repository{repo}, repo, address)
}

func resolveIn(repos []*catalog.Repository, scope *catalog.Repository, address string) (*catalog.Run, error) {
	run, err := catalog.ResolveIn(repos, address)
	if err != nil {
		return nil, notFound("%s", err)
	}
	if run != nil {
		return run, nil
	}
	if ref, env := catalog.SplitAddress(address); env != "" {
		if other, _ := catalog.ResolveIn(repos, ref); other != nil {
			return nil, notFound("run %q is not in environment %s", ref, env)
		}
		address = ref
	}
	return nil, unknownRun(repos, scope, address)
}

// unknownRun is the 404 of a ref that names no run of repos; scope is the
// repository the request named, nil for none. When latest or a branch
// names no run, the message says that no run has results to be named.
func unknownRun(repos []*catalog.Repository, scope *catalog.Repository, ref string) error {
	where := "no repository has a"
	if scope != nil {
		where = "repository " + scope.Slug + " has no"
	}
	if ref == "latest" {
		return notFound("%s release with results", where)
	}
	for _, repo := range repos {
		for _, run := range repo.Runs() {
			if cmp.Or(run.Branch, "main") == ref {
				return notFound("%s run with results on branch %s", where, ref)
			}
		}
	}
	if scope != nil {
		return notFound("unknown run %q in repository %s", ref, scope.Slug)
	}
	return notFound("unknown run %q", ref)
}

func unknownRepository(slug string) error {
	return notFound("unknown repository %q", slug)
}

// repositoriesParam returns the repositories the repo parameter names, a
// comma-separated list of slugs, each once; nil when it is absent.
func repositoriesParam(r *http.Request) ([]*catalog.Repository, error) {
	v := r.URL.Query().Get("repo")
	if v == "" {
		return nil, nil
	}
	snap := snapshot(r)
	var out []*catalog.Repository
	for slug := range strings.SplitSeq(v, ",") {
		repo := snap.Repository(strings.TrimSpace(slug))
		if repo == nil {
			return nil, unknownRepository(slug)
		}
		if !slices.Contains(out, repo) {
			out = append(out, repo)
		}
	}
	return out, nil
}

// withResults fails with 404 for a run that has no results.
func withResults(run *catalog.Run) error {
	if !run.HasResults() {
		return notFound("run %s has no results (status %s)", run.Ref, run.Status)
	}
	return nil
}

// required returns query parameter name, failing when it is empty.
func required(r *http.Request, name string) (string, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return "", badRequest("missing parameter %s", name)
	}
	return v, nil
}

// benchmarkParam returns the benchmark the pkg and name parameters name.
func benchmarkParam(r *http.Request, run *catalog.Run) (int, *model.Benchmark, error) {
	pkg, err := required(r, "pkg")
	if err != nil {
		return 0, nil, err
	}
	name, err := required(r, "name")
	if err != nil {
		return 0, nil, err
	}
	if err := withResults(run); err != nil {
		return 0, nil, err
	}
	i, err := run.Benchmark(pkg, name)
	if err != nil {
		return 0, nil, err
	}
	if i < 0 {
		return 0, nil, notFound("run %s has no benchmark %s %s", run.Ref, pkg, name)
	}
	res, err := run.Results()
	if err != nil {
		return 0, nil, err
	}
	return i, &res.Benchmarks[i], nil
}

// sampleTypeParam reads the type parameter, cpu when absent.
func sampleTypeParam(r *http.Request) (profile.SampleType, error) {
	v := cmp.Or(r.URL.Query().Get("type"), string(profile.CPU))
	t, err := profile.ParseSampleType(v)
	if err != nil {
		return "", badRequest("bad parameter type: %q is not one of %s", v, sampleTypeList())
	}
	return t, nil
}

func sampleTypeList() string {
	var names []string
	for _, t := range profile.SampleTypes {
		names = append(names, string(t))
	}
	return strings.Join(names, ", ")
}

func intParam(r *http.Request, name string) (int, bool, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, false, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, false, badRequest("bad parameter %s: %q is not an integer", name, v)
	}
	return n, true, nil
}

// shellQuote quotes s for a POSIX shell when it needs quoting.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:,+@%") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
