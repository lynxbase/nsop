package api

import (
	"cmp"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
)

func (s *Server) listSuites(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	repos := snap.SuiteRepositories()
	if v := r.URL.Query().Get("repo"); v != "" {
		repos = nil
		for slug := range strings.SplitSeq(v, ",") {
			slug = strings.TrimSpace(slug)
			repo := snap.SuiteRepository(slug)
			if repo == nil && snap.Repository(slug) == nil {
				return unknownRepository(slug)
			}
			if repo != nil && !slices.Contains(repos, repo) {
				repos = append(repos, repo)
			}
		}
	}
	if unchanged(w, r) {
		return nil
	}
	resp := SuitesResponse{Repositories: []SuiteRepository{}}
	for _, repo := range repos {
		out := SuiteRepository{Repo: repo.Slug, Suites: []SuiteInfo{}}
		if repo.System != nil {
			out.System = ptr(suiteSystem(repo.System))
		}
		for _, st := range repo.Suites {
			out.Suites = append(out.Suites, suiteInfo(st))
		}
		resp.Repositories = append(resp.Repositories, out)
	}
	return writeJSON(w, r, resp)
}

func (s *Server) suiteView(w http.ResponseWriter, r *http.Request) error {
	st, f, err := suiteField(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	v, err := st.View(f, catalog.ViewOptions{
		Systems: listParam(q.Get("systems")),
		Types:   listParam(q.Get("types")),
		Version: q.Get("version"),
		Second:  q.Get("second"),
	})
	if err != nil {
		return suiteError(err)
	}
	if unchanged(w, r) {
		return nil
	}
	resp := SuiteView{
		Repo:     st.Repo().Slug,
		Suite:    suiteInfo(st),
		Scale:    ScaleInfo{f.Scale.Key, f.Scale.Rows},
		Machine:  suiteMachine(f.Machine),
		Systems:  []SuiteSystem{},
		Versions: []RevisionRef{},
		Ranked:   []RankedResult{},
		Failed:   []SuiteResult{},
	}
	for _, sys := range v.Systems {
		resp.Systems = append(resp.Systems, suiteSystem(sys))
	}
	for _, own := range f.Own {
		resp.Versions = append(resp.Versions, *revisionRef(own))
	}
	if v.Version != nil {
		resp.Version = ptr(v.Version.RevisionRef())
	}
	if v.Second != nil {
		resp.Second = ptr(v.Second.RevisionRef())
	}
	keys := st.QueryKeys()
	for _, rk := range v.Ranked {
		out := RankedResult{
			Result: suiteResult(rk.Result),
			Second: rk.Second,
			Load:   cell(rk.Load),
			Cold:   make(map[string]*Cell, len(keys)),
			Hot:    make(map[string]*Cell, len(keys)),
			Completed: Completed{
				Cold: rk.Completed.Cold, Hot: rk.Completed.Hot, Of: rk.Completed.Of,
			},
			Scores: SuiteScores{
				Combined: rk.Scores.Combined,
				Cold:     rk.Scores.Cold,
				Hot:      rk.Scores.Hot,
				Load:     rk.Scores.Load,
				Storage:  rk.Scores.Storage,
			},
			Place: rk.Place,
		}
		out.Storage = cell(rk.Storage)
		if l := rk.Result.Load; l != nil && l.Rows != nil && f.Scale.Rows > 0 {
			out.Quality = &Quality{Rows: *l.Rows, Pct: float64(*l.Rows) / float64(f.Scale.Rows) * 100}
		}
		for i, k := range keys {
			out.Cold[k] = cell(rk.Cold[i])
			out.Hot[k] = cell(rk.Hot[i])
		}
		resp.Ranked = append(resp.Ranked, out)
	}
	for _, res := range v.Failed {
		resp.Failed = append(resp.Failed, suiteResult(res))
	}
	return writeJSON(w, r, resp)
}

func (s *Server) suiteQuery(w http.ResponseWriter, r *http.Request) error {
	st, f, err := suiteField(r)
	if err != nil {
		return err
	}
	key := r.PathValue("query")
	v, err := st.QueryView(f, key, r.URL.Query().Get("version"))
	if err != nil {
		return suiteError(err)
	}
	if v == nil {
		return notFound("suite %s has no query %s", st.Key, key)
	}
	if unchanged(w, r) {
		return nil
	}
	resp := QueryView{
		Repo:     st.Repo().Slug,
		Suite:    suiteInfo(st),
		Query:    queryInfo(v.Query),
		Scale:    ScaleInfo{f.Scale.Key, f.Scale.Rows},
		Machine:  suiteMachine(f.Machine),
		Systems:  []SuiteSystem{},
		Texts:    []QueryText{},
		Rows:     []QueryRow{},
		History:  []SuiteHistoryPoint{},
		Measures: []MeasureInfo{},
	}
	for _, sys := range v.Systems {
		resp.Systems = append(resp.Systems, suiteSystem(sys))
	}
	for _, t := range v.Texts {
		resp.Texts = append(resp.Texts, queryText(v, t))
	}
	for _, row := range v.Rows {
		out := QueryRow{
			Result: suiteResult(row.Result),
			Cold:   attempts(row.Query.Cold),
			Hot:    attempts(row.Query.Hot),
			Best:   row.Hot,
			Ratio:  row.Ratio,
			Error:  optString(row.Query.Error),
		}
		if a := row.Query.Answer; a != nil {
			out.Answer = Answer{Rows: a.Rows, Check: optString(a.Check)}
		}
		resp.Rows = append(resp.Rows, out)
	}
	for _, row := range v.History {
		p := SuiteHistoryPoint{Revision: *revisionRef(row.Result), Hot: row.Hot, Cold: row.Cold, Values: map[string]float64{}}
		if row.Query != nil {
			for k, val := range row.Query.Values {
				p.Values[k] = val
			}
		}
		resp.History = append(resp.History, p)
	}
	for _, m := range v.Measures {
		resp.Measures = append(resp.Measures, MeasureInfo{Key: m.Key, Title: m.Title, Unit: m.Unit, Better: m.Better})
	}
	if row := v.FastestHot; row != nil {
		resp.FastestHot = &SystemValue{System: row.Result.System.Key, Value: *row.Hot}
	}
	if row := v.FastestCold; row != nil {
		resp.FastestCold = &SystemValue{System: row.Result.System.Key, Value: *row.Cold}
	}
	resp.Insight = insight(v.Shown, key)
	if in := resp.Insight; in != nil && in.Profile != nil {
		in.ProfileTypes = s.resultProfileTypes(v.Shown, key)
	}
	return writeJSON(w, r, resp)
}

// insight is what the harness wrote of query key in own result r beyond
// its times; nil when it wrote nothing.
func insight(r *catalog.SuiteResult, key string) *QueryInsight {
	if r == nil {
		return nil
	}
	i := slices.IndexFunc(r.Queries, func(q suite.QueryResult) bool { return q.Key == key })
	if i < 0 {
		return nil
	}
	q := r.Queries[i]
	if len(q.Stages) == 0 && q.Files == nil {
		return nil
	}
	out := &QueryInsight{Result: r.ID, Stages: []SuiteStage{}, ProfileTypes: []string{}}
	for _, st := range q.Stages {
		out.Stages = append(out.Stages, SuiteStage{Label: st.Label, Seconds: st.Seconds})
	}
	if f := q.Files; f != nil {
		if f.Explain != "" {
			out.Explain = ptr(resultFilePath(r, f.Explain))
		}
		if f.Profile != "" {
			out.Profile = ptr(Prefix + "/suites/" + url.PathEscape(r.Result.Suite) + "/results/" + r.ID + "/queries/" + url.PathEscape(key) + "/profile")
			out.Pprof = ptr(resultFilePath(r, f.Profile))
		}
	}
	return out
}

// resultProfileTypes lists the sample types of the pprof file of query key
// of r in the order of profile.SampleTypes, so cpu, the default of the
// type parameter, comes first when the file has it. A file that cannot be
// read or parsed has none; the profile route reports why.
func (s *Server) resultProfileTypes(r *catalog.SuiteResult, key string) []string {
	types := []string{}
	i := slices.IndexFunc(r.Queries, func(q suite.QueryResult) bool { return q.Key == key })
	file := r.Queries[i].Files.Profile
	p, err := s.cat.ResultProfile(r, file, resultModule(r))
	if err != nil {
		s.log.Warn("read profile", "result", r.ID, "file", file, "err", err)
		return types
	}
	for _, t := range p.Types() {
		types = append(types, string(t))
	}
	return types
}

// resultModule is the main module of r's repository, "" when unknown.
func resultModule(r *catalog.SuiteResult) string {
	if r.Run != nil {
		return r.Run.Repo.Module
	}
	return ""
}

func (s *Server) suiteResultFile(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	id, rel := r.PathValue("id"), r.PathValue("path")
	res := snap.SuiteResult(id)
	if res == nil || res.Result.Suite != r.PathValue("suite") {
		return notFound("no suite result %s of suite %s", id, r.PathValue("suite"))
	}
	if !fs.ValidPath(rel) || rel == "." {
		return notFound("result %s has no file %s", id, rel)
	}
	b, err := s.cat.ReadResultFile(res, rel)
	if errors.Is(err, store.ErrOutside) {
		s.log.Warn("result file is a link out of the store", "result", id, "file", rel)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("result %s has no file %s", id, rel)
	}
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	contentType := "text/plain; charset=utf-8"
	switch {
	case path.Ext(rel) == ".json":
		contentType = "application/json"
	case !utf8.Valid(b):
		contentType = "application/octet-stream"
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": id + "-" + path.Base(rel)}))
	}
	writeBody(w, r, contentType, b)
	return nil
}

// suiteField returns the suite of the path and the scale and machine of
// the scale and machine parameters, by default the suite's default scale
// and the machine of its newest own result there. The repo parameter names
// the repository; without it, the most recently measured repository with
// the suite.
func suiteField(r *http.Request) (*catalog.Suite, *catalog.Field, error) {
	snap := snapshot(r)
	key := r.PathValue("suite")
	q := r.URL.Query()
	var st *catalog.Suite
	if slug := q.Get("repo"); slug != "" {
		repo := snap.SuiteRepository(slug)
		if repo == nil {
			if snap.Repository(slug) == nil {
				return nil, nil, unknownRepository(slug)
			}
			return nil, nil, notFound("repository %s has no suite results", slug)
		}
		st = repo.Suite(key)
	} else {
		for _, repo := range snap.SuiteRepositories() {
			if st = repo.Suite(key); st != nil {
				break
			}
		}
	}
	if st == nil {
		return nil, nil, notFound("no results of suite %q", key)
	}
	scale := q.Get("scale")
	if scale == "" {
		scale = st.DefaultScale
	} else if _, ok := st.Scale(scale); !ok {
		return nil, nil, notFound("suite %s has no results at scale %q", key, scale)
	}
	var m *catalog.Machine
	if name := q.Get("machine"); name != "" {
		if m = st.Machine(name); m == nil {
			return nil, nil, notFound("suite %s has no results on machine %q", key, name)
		}
	} else if m = st.DefaultMachine(scale); m == nil {
		return nil, nil, notFound("suite %s has no results at scale %s", key, scale)
	}
	f := st.Field(scale, m.Key)
	if f == nil {
		return nil, nil, notFound("suite %s has no results at scale %s on machine %s", key, scale, m.Key)
	}
	return st, f, nil
}

func suiteError(err error) error {
	var unknown *catalog.UnknownRevisionError
	if errors.As(err, &unknown) {
		return notFound("%s", err)
	}
	return err
}

// listParam splits a comma-separated parameter; nil when it is empty.
func listParam(v string) []string {
	var out []string
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func suiteInfo(st *catalog.Suite) SuiteInfo {
	out := SuiteInfo{
		Key:          st.Key,
		Title:        st.Title,
		Dataset:      optString(st.Dataset),
		Methodology:  optString(st.Methodology),
		DefaultScale: st.DefaultScale,
		Scoring:      st.Scoring().Name(),
		Scales:       []ScaleInfo{},
		Machines:     []SuiteMachine{},
		Queries:      []QueryInfo{},
	}
	for _, sc := range st.Scales {
		out.Scales = append(out.Scales, ScaleInfo{sc.Key, sc.Rows})
	}
	for _, m := range st.Machines {
		out.Machines = append(out.Machines, suiteMachine(m))
	}
	for _, q := range st.Queries {
		out.Queries = append(out.Queries, queryInfo(q))
	}
	return out
}

func suiteMachine(m *catalog.Machine) SuiteMachine {
	return SuiteMachine{Key: m.Key, Label: m.Label, Spec: optString(m.Spec)}
}

func queryInfo(q suite.QueryDecl) QueryInfo {
	return QueryInfo{Key: q.Key, Label: strings.ToUpper(q.Key), Title: optString(q.Title), Kind: optString(q.Kind)}
}

func suiteSystem(sys *catalog.SuiteSystem) SuiteSystem {
	return SuiteSystem{Key: sys.Key, Name: sys.Name, Tags: append([]string{}, sys.Tags...), Language: optString(sys.Language), Own: sys.Own}
}

// revisionRef is nil for a result of another system.
func revisionRef(r *catalog.SuiteResult) *RevisionRef {
	rev := r.Revision
	if rev == nil {
		return nil
	}
	out := &RevisionRef{
		Commit:  optString(rev.Commit),
		Tag:     optString(rev.Tag),
		Version: optString(rev.Version),
		Ref:     r.RevisionRef(),
		Run:     runRefPtr(r.Run),
		Matched: r.Matched,
	}
	if rev.Commit != "" {
		out.ShortCommit = ptr(rev.Commit[:min(7, len(rev.Commit))])
	}
	return out
}

func suiteResult(r *catalog.SuiteResult) SuiteResult {
	out := SuiteResult{
		ID:          r.ID,
		System:      r.System.Key,
		Version:     r.Version(),
		Revision:    revisionRef(r),
		Environment: environment(r.Environment),
		Date:        r.Date,
		Status:      string(r.Status),
		Failure:     optString(r.Failure),
		Settings:    optString(r.System.Settings),
		Source: SuiteSource{
			Kind:    string(r.Source.Kind),
			Format:  r.Source.Format,
			URL:     optString(r.Source.URL),
			Scripts: scriptsURL(r),
			License: optString(r.Source.License),
		},
		Files: SuiteFiles{Result: resultFilePath(r, "result.json")},
	}
	if r.Source.Original != "" {
		out.Files.Original = ptr(resultFilePath(r, r.Source.Original))
	}
	if r.Log != "" {
		out.Files.Log = ptr(resultFilePath(r, r.Log))
	}
	return out
}

// scriptsURL is where the scripts that produced result r are: the recorded
// source.scripts, else for a result nsop ran the suite's directory where
// suiteFiles says the suite's files are; nil when it is not known.
func scriptsURL(r *catalog.SuiteResult) *string {
	if r.Source.Scripts != "" {
		return &r.Source.Scripts
	}
	if r.Source.Kind != suite.SourceRun || !r.Own() || r.Definition == nil || r.Definition.Dir == "" {
		return nil
	}
	repo, rev, ok := suiteFiles(r)
	if !ok {
		return nil
	}
	return ptr(repo + "/tree/" + rev + "/" + r.Definition.Dir)
}

// githubTree is a directory at a revision on GitHub: the repository's URL
// and the revision, which may hold slashes.
var githubTree = regexp.MustCompile(`^(https://github\.com/[^/]+/[^/]+)/tree/(.+)$`)

// suiteFiles is where the files of the suite of own result r are on
// GitHub, as the repository's URL and a revision. When source.scripts is
// set, it names the suite's directory, so the files are in that repository
// at that revision, which is another repository for a suite kept outside
// the system's own. Else they are in the repository of the store's runs at
// r's commit, else its tag. ok is false when the place is not known.
func suiteFiles(r *catalog.SuiteResult) (repo, rev string, ok bool) {
	if s := r.Source.Scripts; s != "" {
		if r.Definition == nil {
			return "", "", false
		}
		at, found := strings.CutSuffix(s, "/"+r.Definition.Dir)
		m := githubTree.FindStringSubmatch(at)
		if !found || m == nil {
			return "", "", false
		}
		return m[1], m[2], true
	}
	runs := r.SuiteOf().Repo().Repository
	if runs == nil || runs.Repo.GitHub == "" {
		return "", "", false
	}
	return "https://github.com/" + runs.Repo.GitHub, cmp.Or(r.Revision.Commit, r.Revision.Tag), true
}

// resultFilePath is the path of a file of result r under the API.
func resultFilePath(r *catalog.SuiteResult, rel string) string {
	return Prefix + "/suites/" + url.PathEscape(r.Result.Suite) + "/results/" + r.ID + "/" + rel
}

func cell(c *suite.Cell) *Cell {
	if c == nil {
		return nil
	}
	out := &Cell{Value: c.Value, Best: c.Best, Penalty: c.Penalty, AttemptFailed: c.AttemptFailed}
	if !c.Unranked {
		out.Ratio = &c.Ratio
	}
	return out
}

func attempts(as []*float64) []*float64 {
	if as == nil {
		return []*float64{}
	}
	return as
}

// queryText is a text of the suite.json of v, with its language and where
// it is published as the suite.json declares them: for the own system the
// file on GitHub where suiteFiles says the files of the result shown are,
// for another system its declared source.
func queryText(v *catalog.QueryView, t suite.Text) QueryText {
	out := QueryText{System: t.System, Text: t.Text}
	language, source := v.Definition.Declared(t.System)
	out.Language, out.Source = optString(language), optString(source)
	if r := v.Shown; t.System == v.Definition.System.Key && r != nil && t.Path != "" {
		if repo, rev, ok := suiteFiles(r); ok {
			u := repo + "/blob/" + rev + "/" + t.Path
			if t.Line > 0 {
				u += "#L" + strconv.Itoa(t.Line)
			}
			out.Source = &u
		}
	}
	return out
}

// suiteFigures returns nil for no figures, so that the field is absent.
func suiteFigures(rss []catalog.RunSuite) []SuiteFigure {
	var out []SuiteFigure
	for _, rs := range rss {
		f := SuiteFigure{Suite: rs.Suite.Key, Title: rs.Suite.Title, Scale: rs.Scale, State: rs.State(), Metric: "combined"}
		if rs.Suite.Scoring() == suite.ScoringSearchBench {
			f.Metric = "hot"
		}
		if r := rs.Result; r != nil {
			f.Result = &r.ID
			m := suiteMachine(r.Machine)
			f.Machine = &m
			f.Failure = optString(r.Failure)
			if rs.Matched && r.Figure != nil {
				f.Score, f.Place, f.Of = r.Figure.Score, &r.Figure.Place, &r.Figure.Of
			}
		}
		out = append(out, f)
	}
	return out
}

// queryProfile is the profile view of the pprof file the harness wrote for
// one query of a result. The file holds what the harness profiled, usually
// the CPU of the system's server while the query ran.
func (s *Server) queryProfile(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	id, key := r.PathValue("id"), r.PathValue("query")
	res := snap.SuiteResult(id)
	if res == nil || res.Result.Suite != r.PathValue("suite") {
		return notFound("no suite result %s of suite %s", id, r.PathValue("suite"))
	}
	t, err := sampleTypeParam(r)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(res.Queries, func(q suite.QueryResult) bool { return q.Key == key })
	if i < 0 {
		return notFound("result %s has no query %s", id, key)
	}
	files := res.Queries[i].Files
	if files == nil || files.Profile == "" {
		return notFound("query %s of result %s has no profile", key, id)
	}
	module := resultModule(res)
	p, err := s.cat.ResultProfile(res, files.Profile, module)
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("profile %s of result %s is missing", files.Profile, id)
	}
	if err != nil {
		return err
	}
	if !slices.Contains(p.Types(), t) {
		return notFound("profile %s of result %s has no %s samples", files.Profile, id, t)
	}
	if unchanged(w, r) {
		return nil
	}
	tree, err := s.cat.ResultTree(res, files.Profile, module, t)
	if err != nil {
		return err
	}
	resp := QueryProfile{
		Result:      id,
		Suite:       res.Result.Suite,
		Query:       key,
		Type:        string(t),
		Unit:        t.Unit(),
		Total:       tree.Total,
		File:        files.Profile,
		DownloadURL: resultFilePath(res, files.Profile),
		Functions:   []ProfileFunction{},
		Root:        tree.Root,
	}
	if tree.DurationNs > 0 {
		resp.DurationNs = ptr(tree.DurationNs)
	}
	if tree.SampleHz > 0 {
		resp.SampleHz = ptr(tree.SampleHz)
	}
	// The run of the result's revision, when the store has one, links
	// functions to their source at that commit.
	for i := range tree.Functions {
		resp.Functions = append(resp.Functions, profileFunction(res.Run, &tree.Functions[i], false))
	}
	return writeJSON(w, r, resp)
}
