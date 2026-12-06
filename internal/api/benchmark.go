package api

import (
	"errors"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/lynxbase/nsop/internal/bench"
	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/source"
	"github.com/lynxbase/nsop/internal/stats"
)

func (s *Server) benchmarkDetail(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	i, b, err := benchmarkParam(r, run)
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	key := stats.Key{Package: b.Package, Name: b.Name}
	parent, sub := bench.SplitName(b.Name)
	prev := snap.Previous(run)
	history := snap.History(run)

	d := BenchmarkDetail{
		Repo:            repository(run.Repository()),
		Run:             runRef(run),
		Previous:        runRefPtr(prev),
		Pkg:             b.Package,
		Name:            b.Name,
		Procs:           b.Procs,
		Parent:          parent,
		Sub:             optString(sub),
		Test:            locationLink(run.Run, b.Test),
		Loop:            []string{},
		Command:         benchmarkCommand(run.Flags, b.Package, b.Name),
		Stats:           []MetricStat{},
		Samples:         len(b.Iterations),
		Siblings:        []SiblingRow{},
		HistoryRuns:     historyRefs(history),
		History:         []HistoryPoint{},
		Steps:           []HistoryStep{},
		Distributions:   []Distribution{},
		Profiles:        profileTypes(b),
		GitHubSearchURL: githubSearchURL(run.Repo, parent),
	}

	index, err := functionIndex(run)
	if err != nil {
		return err
	}
	d.Measures = measures(run, index, i)
	if err := s.testSource(&d, run, b, parent, sub); err != nil {
		return err
	}
	if b.Output != "" {
		out, err := readRunFile(run, b.Output)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		d.Output = outputText(string(out))
	}

	unitList := units(b)
	for _, u := range unitList {
		st := stats.Summarize(metricValues(b, u))
		d.Stats = append(d.Stats, MetricStat{Unit: u, Median: num(st.Median), Lo: num(st.Lo), Hi: num(st.Hi), CIPct: optPtr(st.CIPct)})
	}
	bps, sop := metricValues(b, bytesPerSec), metricValues(b, secPerOp)
	if bps != nil && sop != nil {
		d.InputBytes = opt(math.Round(stats.Summarize(bps).Median * stats.Summarize(sop).Median))
	}

	var prevBench *model.Benchmark
	var sec *stats.UnitComparison
	if prev != nil {
		c, err := s.cat.Compare(prev, run)
		if err != nil {
			return err
		}
		sec = c.Unit(secPerOp)
		if sec != nil {
			if row := sec.Row(key); row != nil {
				d.VsPrevious = &VsPrevious{Run: runRef(prev), Delta: delta(row.Delta), P: num(row.Delta.P), N: min(row.Delta.NBase, row.Delta.NHead)}
			}
		}
		if prevBench, err = benchmarkIn(prev, key); err != nil {
			return err
		}
	}
	for _, u := range unitList {
		dist := Distribution{Unit: u, Head: finite(metricValues(b, u))}
		if prevBench != nil {
			dist.Base = finite(metricValues(prevBench, u))
		}
		d.Distributions = append(d.Distributions, dist)
	}

	// History: every release of the history and the run itself.
	histResults := make([]*model.Results, len(history))
	for hi, hr := range history {
		res, err := hr.Results()
		if err != nil {
			return err
		}
		histResults[hi] = res
		point := HistoryPoint{Run: runRef(hr), Metrics: map[string]Interval{}}
		hb, err := benchmarkIn(hr, key)
		if err != nil {
			return err
		}
		if hb != nil {
			for _, u := range units(hb) {
				st := stats.Summarize(metricValues(hb, u))
				point.Metrics[u] = Interval{Median: num(st.Median), Lo: num(st.Lo), Hi: num(st.Hi)}
			}
			if hi < len(history)-1 && d.VsOldest == nil {
				if base := metricValues(hb, secPerOp); base != nil && sop != nil {
					d.VsOldest = &VsOldest{Run: runRef(hr), Delta: delta(stats.CompareSamples(base, sop))}
				}
			}
		}
		d.History = append(d.History, point)
	}
	if d.Steps, err = s.steps(snap, history, histResults, key); err != nil {
		return err
	}

	if sub != "" {
		res, err := run.Results()
		if err != nil {
			return err
		}
		for si := range res.Benchmarks {
			sb := &res.Benchmarks[si]
			sp, ss := bench.SplitName(sb.Name)
			if sb.Package != b.Package || sp != parent || ss == "" {
				continue
			}
			m := metricsOf(sb)
			row := SiblingRow{
				Name: sb.Name, Sub: ss, N: medianIters(sb),
				SecPerOp: m.secPerOp, CIPct: m.ciPct,
				BytesPerSec: m.bytesPerSec, BytesPerOp: m.bytesPerOp, AllocsPerOp: m.allocsOp,
				Custom: m.custom,
			}
			if sec != nil {
				if cr := sec.Row(stats.Key{Package: sb.Package, Name: sb.Name}); cr != nil {
					row.Delta = ptr(delta(cr.Delta))
					row.P = opt(cr.Delta.P)
				}
			}
			if row.History, err = historyMedians(history, stats.Key{Package: sb.Package, Name: sb.Name}); err != nil {
				return err
			}
			d.Siblings = append(d.Siblings, row)
		}
	}
	return writeJSON(w, r, d)
}

// testSource fills what comes from the test file: the Benchmark function's
// code, its loop and the line of its test case.
func (s *Server) testSource(d *BenchmarkDetail, run *catalog.Run, b *model.Benchmark, parent, sub string) error {
	if b.Test == nil || d.Test == nil {
		return nil
	}
	src, err := run.Source(b.Test.File)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	snip := source.Lines(src, b.Test.Line, b.Test.EndLine)
	d.Source = &SourceSnippet{Link: *d.Test, StartLine: snip.Start, Lines: snip.Lines}

	shape, err := bench.Inspect(src, parent, sub)
	if err != nil {
		s.log.Warn("inspect benchmark", "run", run.ID, "file", b.Test.File, "benchmark", b.Name, "err", err)
		return nil
	}
	if shape.Loop != nil {
		d.Loop = shape.Loop
	}
	if shape.CaseLine > 0 {
		line := source.Lines(src, shape.CaseLine, shape.CaseLine)
		if len(line.Lines) == 1 {
			d.CaseLine = &CaseLine{
				Text: strings.TrimSpace(line.Lines[0]),
				Link: *sourceLink(run.Run, b.Test.File, shape.CaseLine, 0),
			}
		}
	}
	return nil
}

// steps lists the significant sec/op changes along history, each with the
// commits of its range that touched the code the head profile ran.
func (s *Server) steps(snap *catalog.Snapshot, history []*catalog.Run, results []*model.Results, key stats.Key) ([]HistoryStep, error) {
	out := []HistoryStep{}
	for _, st := range stats.Steps(results, key, secPerOp) {
		from := -1
		for j := st.Index - 1; j >= 0; j-- {
			if hb, err := benchmarkIn(history[j], key); err != nil {
				return nil, err
			} else if hb != nil && metricValues(hb, secPerOp) != nil {
				from = j
				break
			}
		}
		step := HistoryStep{Ref: history[st.Index].Ref, Pct: num(st.Pct), Commits: []CommitInfo{}}
		head := history[st.Index]
		commits := snap.Commits(history[from], head)
		step.RangeSize = len(commits)
		files, err := s.profiledFiles(head, key)
		if err != nil {
			return nil, err
		}
		var touched []model.Commit
		for _, c := range commits {
			if slices.ContainsFunc(c.Files, func(f string) bool { return files[f] }) {
				touched = append(touched, c)
			}
		}
		if len(touched) == 0 {
			touched = commits
		}
		step.Commits = append(step.Commits, commitInfos(head.Repo, touched)...)
		out = append(out, step)
	}
	return out, nil
}

// profiledFiles returns the repository paths of the files of the benchmarked
// module that the benchmark's CPU profile in run names.
func (s *Server) profiledFiles(run *catalog.Run, key stats.Key) (map[string]bool, error) {
	files := map[string]bool{}
	b, err := benchmarkIn(run, key)
	if err != nil || b == nil {
		return files, err
	}
	file, ok := b.Profiles[profile.CPU.File()]
	if !ok {
		return files, nil
	}
	tree, err := s.cat.Tree(run, file, profile.CPU)
	if err != nil {
		s.log.Warn("read profile", "run", run.ID, "file", file, "err", err)
		return files, nil
	}
	for _, f := range tree.Functions {
		if f.Origin != profile.OriginRepo {
			continue
		}
		if rel, ok := source.RepoPath(f.File, run.Repo.Module); ok {
			files[rel] = true
		}
	}
	return files, nil
}

// benchmarkCommand reproduces one benchmark with a CPU profile:
// go test -run '^$' -bench '^BenchmarkPhrase$/^phrase$' -benchmem -count 10 -cpuprofile cpu.pprof ./pkg/colstore/tokenfilter
func benchmarkCommand(f model.Flags, pkg, name string) string {
	elems := strings.Split(name, "/")
	for i, e := range elems {
		elems[i] = "^" + regexp.QuoteMeta(e) + "$"
	}
	parts := []string{"go test -run '^$' -bench " + shellQuote(strings.Join(elems, "/"))}
	if f.Benchmem {
		parts = append(parts, "-benchmem")
	}
	if f.Count > 0 {
		parts = append(parts, "-count "+strconv.Itoa(f.Count))
	}
	if f.Benchtime != "" && f.Benchtime != "1s" {
		parts = append(parts, "-benchtime "+shellQuote(f.Benchtime))
	}
	dir := "."
	if pkg != "." {
		dir = "./" + path.Clean(pkg)
	}
	parts = append(parts, "-cpuprofile cpu.pprof", shellQuote(dir))
	return strings.Join(parts, " ")
}

func githubSearchURL(repo model.Repo, parent string) *string {
	if repo.GitHub == "" {
		return nil
	}
	q := url.Values{"q": {"repo:" + repo.GitHub + " " + parent}, "type": {"code"}}
	return optString("https://github.com/search?" + q.Encode())
}

// outputText returns go test output without the lines that only name a
// benchmark, which go test -v prints before each result line.
func outputText(out string) string {
	var b strings.Builder
	for line := range strings.Lines(out) {
		name := strings.TrimSpace(line)
		if strings.HasPrefix(name, "Benchmark") && !strings.ContainsAny(name, " \t") {
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}
