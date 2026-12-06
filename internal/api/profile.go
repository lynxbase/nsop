package api

import (
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"slices"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/source"
)

// defaultSourceLines is how many lines /source returns without a range.
const defaultSourceLines = 400

func shortName(run *catalog.Run, name, file string) string {
	return profile.SplitSymbol(name, file, run.Repo.Module).Short
}

// profileFunction links a function to its source at the commit of run;
// without run, the function has no link.
func profileFunction(run *catalog.Run, f *profile.Function, diff bool) ProfileFunction {
	pf := ProfileFunction{
		Name:   f.Name,
		Short:  f.Short,
		Pkg:    f.Pkg,
		Origin: string(f.Origin),
		Flat:   f.Flat,
		Cum:    f.Cum,
	}
	if run != nil && f.File != "" {
		pf.Link = sourceLink(run.Run, f.File, f.Line, 0)
	}
	if diff {
		pf.BaseFlat, pf.BaseCum = ptr(f.BaseFlat), ptr(f.BaseCum)
	}
	return pf
}

// profileFile returns the benchmark pkg name of run and its profile file that
// sample type t reads.
func profileFile(r *http.Request, run *catalog.Run, t profile.SampleType) (*model.Benchmark, string, error) {
	_, b, err := benchmarkParam(r, run)
	if err != nil {
		return nil, "", err
	}
	file, ok := b.Profiles[t.File()]
	if !ok {
		return nil, "", notFound("benchmark %s %s has no %s profile in run %s", b.Package, b.Name, t.File(), run.Ref)
	}
	return b, file, nil
}

// iterations is the number of benchmark iterations a profile of b covers:
// the sum of b.N over its samples, since the profile spans every -count
// repetition of the benchmark's one go test call.
func iterations(b *model.Benchmark) int64 {
	var n int64
	for _, it := range b.Iterations {
		n += it
	}
	return n
}

// loadProfile parses profile file of run and checks that it has samples of
// type t.
func (s *Server) loadProfile(run *catalog.Run, file string, t profile.SampleType) (*profile.Profile, error) {
	p, err := s.cat.Profile(run, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, notFound("profile %s of run %s is missing", file, run.Ref)
	}
	if err != nil {
		return nil, err
	}
	if !slices.Contains(p.Types(), t) {
		return nil, notFound("profile %s of run %s has no %s samples", file, run.Ref, t)
	}
	return p, nil
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	t, err := sampleTypeParam(r)
	if err != nil {
		return err
	}
	head, file, err := profileFile(r, run, t)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	resp := ProfileResponse{
		Run:       runRef(run),
		Pkg:       q.Get("pkg"),
		Name:      q.Get("name"),
		Type:      string(t),
		Unit:      t.Unit(),
		Runs:      run.Flags.Count,
		File:      t.File() + ".pprof",
		Functions: []ProfileFunction{},
	}
	download := url.Values{"pkg": {resp.Pkg}, "name": {resp.Name}, "type": {t.File()}}
	// A ref names a run within its repository only.
	if len(snap.Repositories()) > 1 {
		download.Set("repo", run.Repository().Slug)
	}
	resp.DownloadURL = Prefix + "/runs/" + url.PathEscape(run.Address) + "/pprof?" + download.Encode()

	var base *catalog.Run
	var baseBench *model.Benchmark
	var baseFile string
	if baseRef := q.Get("base"); baseRef != "" {
		// A base without an environment is a run of the run's environment
		// unless only another has it.
		if base = run.Repository().ResolveIn(baseRef, run.Host.ID); base == nil {
			if base, err = lookupRunIn(run.Repository(), baseRef); err != nil {
				return err
			}
		}
		if baseBench, baseFile, err = profileFile(r, base, t); err != nil {
			return err
		}
	}
	if unchanged(w, r) {
		return nil
	}

	var tree *profile.Tree
	if base != nil {
		if _, err := s.loadProfile(run, file, t); err != nil {
			return err
		}
		if _, err := s.loadProfile(base, baseFile, t); err != nil {
			return err
		}
		headIters, baseIters := iterations(head), iterations(baseBench)
		scale := profile.BaseScale(t, headIters, baseIters)
		if tree, err = s.cat.Diff(run, file, base, baseFile, t, scale); err != nil {
			return err
		}
		resp.Base = ptr(runRef(base))
		resp.BaseTotal = ptr(tree.BaseTotal)
		resp.Iterations, resp.BaseIterations = ptr(headIters), ptr(baseIters)
		resp.BaseScale = ptr(scale)
	} else {
		if _, err := s.loadProfile(run, file, t); err != nil {
			return err
		}
		if tree, err = s.cat.Tree(run, file, t); err != nil {
			return err
		}
	}

	resp.Total = tree.Total
	if tree.DurationNs > 0 {
		resp.DurationNs = ptr(tree.DurationNs)
	}
	if tree.SampleHz > 0 {
		resp.SampleHz = ptr(tree.SampleHz)
	}
	for i := range tree.Functions {
		resp.Functions = append(resp.Functions, profileFunction(run, &tree.Functions[i], resp.Base != nil))
	}
	resp.Root = tree.Root
	return writeJSON(w, r, resp)
}

func (s *Server) profileSource(w http.ResponseWriter, r *http.Request) error {
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	t, err := sampleTypeParam(r)
	if err != nil {
		return err
	}
	fn, err := required(r, "func")
	if err != nil {
		return err
	}
	_, file, err := profileFile(r, run, t)
	if err != nil {
		return err
	}
	p, err := s.loadProfile(run, file, t)
	if err != nil {
		return err
	}
	l, err := p.Source(t, fn, run.Source)
	switch {
	case errors.Is(err, profile.ErrNoFunction):
		return notFound("profile %s of run %s has no function %s", file, run.Ref, fn)
	case errors.Is(err, fs.ErrNotExist):
		return notFound("run %s has no source of %s", run.Ref, fn)
	case err != nil:
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	resp := ProfileSourceResponse{
		Function: profileFunction(run, &l.Function, false),
		Lines:    l.Lines,
	}
	if resp.Lines == nil {
		resp.Lines = []profile.Line{}
	}
	first, last := l.Function.Line, l.Function.Line
	if n := len(l.Lines); n > 0 {
		first, last = l.Lines[0].N, l.Lines[n-1].N
	}
	resp.Link = *sourceLink(run.Run, l.Function.File, first, last)
	return writeJSON(w, r, resp)
}

func (s *Server) source(w http.ResponseWriter, r *http.Request) error {
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	p, err := required(r, "path")
	if err != nil {
		return err
	}
	start, hasStart, err := intParam(r, "start")
	if err != nil {
		return err
	}
	end, hasEnd, err := intParam(r, "end")
	if err != nil {
		return err
	}
	switch {
	case !hasStart && !hasEnd:
		start, end = 1, defaultSourceLines
	case !hasStart:
		start = 1
	case !hasEnd:
		end = max(start, 1) + defaultSourceLines - 1
	}
	if end < start {
		return badRequest("bad parameters: end %d is before start %d", end, start)
	}
	src, err := run.Source(p)
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("run %s has no source %s", run.Ref, p)
	}
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	snip := source.Lines(src, max(start, 1), max(end, 1))
	last := snip.Start + len(snip.Lines) - 1
	resp := SourceResponse{
		Link:       *sourceLink(run.Run, p, snip.Start, last),
		StartLine:  snip.Start,
		Lines:      snip.Lines,
		TotalLines: snip.Total,
	}
	return writeJSON(w, r, resp)
}
