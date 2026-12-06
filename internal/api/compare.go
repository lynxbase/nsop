package api

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/stats"
)

// comparedRuns returns the runs the base and head parameters name, both
// with results and of one repository.
func comparedRuns(r *http.Request) (base, head *catalog.Run, err error) {
	refs := [2]string{}
	for i, name := range []string{"base", "head"} {
		if refs[i], err = required(r, name); err != nil {
			return nil, nil, err
		}
	}
	runs := [2]*catalog.Run{}
	for i, ref := range refs {
		if runs[i], err = lookupRun(r, ref); err != nil {
			return nil, nil, err
		}
	}
	if runs[0].Repository() != runs[1].Repository() {
		return nil, nil, badRequest("Compare works within one repository")
	}
	for _, run := range runs {
		if err := withResults(run); err != nil {
			return nil, nil, err
		}
	}
	return runs[0], runs[1], nil
}

// unitComparison returns the comparison of base and head in the unit the
// metric parameter names, sec/op when it is absent. It is nil when neither
// run has any unit.
func (s *Server) unitComparison(r *http.Request, base, head *catalog.Run) (*stats.Comparison, *stats.UnitComparison, string, error) {
	c, err := s.cat.Compare(base, head)
	if err != nil {
		return nil, nil, "", err
	}
	metric := cmp.Or(r.URL.Query().Get("metric"), secPerOp)
	u := c.Unit(metric)
	if u == nil && len(c.Units) > 0 {
		return nil, nil, "", badRequest("bad parameter metric: %q is not one of %s", metric, strings.Join(c.Units, ", "))
	}
	return c, u, metric, nil
}

func (s *Server) compare(w http.ResponseWriter, r *http.Request) error {
	base, head, err := comparedRuns(r)
	if err != nil {
		return err
	}
	c, u, metric, err := s.unitComparison(r, base, head)
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	headRes, err := head.Results()
	if err != nil {
		return err
	}
	resp := CompareResponse{
		Repo:           repository(head.Repository()),
		Base:           runRef(base),
		Head:           runRef(head),
		Metric:         metric,
		Metrics:        append([]string{}, c.Units...),
		HigherIsBetter: stats.HigherIsBetter(metric),
		Alpha:          stats.Alpha,
		Packages:       []ComparePackage{},
		OnlyBase:       []string{},
		OnlyHead:       []string{},
		Range:          base.ShortCommit() + ".." + head.ShortCommit(),
		RangeURL:       githubURL(head.Repo, "/compare/"+base.Commit+"..."+head.Commit),
		Commits:        commitInfos(head.Repo, snapshot(r).Commits(base, head)),
	}
	if u != nil {
		resp.Summary = CompareSummary{Faster: u.Faster, Slower: u.Slower, Unchanged: u.Unchanged}
		if u.Geomean != nil {
			resp.Summary.GeomeanPct = opt(u.Geomean.Pct)
			resp.Geomean = &CompareGeomean{Base: num(u.Geomean.Base), Head: num(u.Geomean.Head), Pct: num(u.Geomean.Pct)}
		}
		for _, p := range u.Packages {
			cp := ComparePackage{Pkg: p.Package, Changed: p.Faster + p.Slower, Faster: p.Faster, Slower: p.Slower, Unchanged: p.Unchanged, Rows: []CompareRow{}}
			if p.Geomean != nil {
				cp.GeomeanPct = opt(p.Geomean.Pct)
			}
			for _, row := range p.Rows {
				cr := CompareRow{
					Name:     row.Name,
					Procs:    row.Procs,
					Base:     sampleStat(row.Base, row.BaseValues),
					Head:     sampleStat(row.Head, row.HeadValues),
					Delta:    delta(row.Delta),
					P:        num(row.Delta.P),
					Profiles: []string{},
				}
				if i, err := head.Benchmark(row.Package, row.Name); err != nil {
					return err
				} else if i >= 0 {
					b := &headRes.Benchmarks[i]
					cr.Test = locationLink(head.Run, b.Test)
					cr.Profiles = profileTypes(b)
				}
				cp.Rows = append(cp.Rows, cr)
			}
			resp.Summary.Benchmarks += len(p.Rows)
			resp.Packages = append(resp.Packages, cp)
		}
		resp.OnlyBase = keyNames(u.OnlyBase)
		resp.OnlyHead = keyNames(u.OnlyHead)
	}
	return writeJSON(w, r, resp)
}

func sampleStat(s stats.Summary, values []float64) SampleStat {
	return SampleStat{Median: num(s.Median), CIPct: optPtr(s.CIPct), Values: finite(values)}
}

// keyNames lists benchmarks as "pkg name".
func keyNames(keys []stats.Key) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k.Package + " " + k.Name
	}
	return out
}

func (s *Server) benchstat(w http.ResponseWriter, r *http.Request) error {
	base, head, err := comparedRuns(r)
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	b, err := base.Results()
	if err != nil {
		return err
	}
	h, err := head.Results()
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	side := func(r *catalog.Run, res *model.Results) stats.BenchstatRun {
		return stats.BenchstatRun{Label: r.Label, Results: res, GOOS: r.Go.GOOS, GOARCH: r.Go.GOARCH, CPU: r.Machine.CPU}
	}
	if err := stats.WriteBenchstat(&buf, side(base, b), side(head, h), head.Repo.Module); err != nil {
		return err
	}
	disposition(w, r, "inline", head.Repository(), "nsop-"+base.Ref+"-vs-"+head.Ref+"-benchstat.txt")
	writeBody(w, r, "text/plain; charset=utf-8", buf.Bytes())
	return nil
}

// compareCSV writes the rows of the comparison in one metric, in base units.
func (s *Server) compareCSV(w http.ResponseWriter, r *http.Request) error {
	base, head, err := comparedRuns(r)
	if err != nil {
		return err
	}
	_, u, metric, err := s.unitComparison(r, base, head)
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	cw.Write([]string{"package", "name", "procs", "unit", "base", "base_ci_pct", "head", "head_ci_pct", "delta_pct", "p", "significant"})
	if u != nil {
		for _, p := range u.Packages {
			for _, row := range p.Rows {
				cw.Write([]string{
					row.Package, row.Name, strconv.Itoa(row.Procs), metric,
					formatNum(num(row.Base.Median)), formatOpt(optPtr(row.Base.CIPct)),
					formatNum(num(row.Head.Median)), formatOpt(optPtr(row.Head.CIPct)),
					formatOpt(optPtr(row.Delta.Pct)), formatNum(num(row.Delta.P)), strconv.FormatBool(row.Delta.Significant),
				})
			}
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	saveAs(w, r, head.Repository(), "nsop-"+base.Ref+"-vs-"+head.Ref+"-"+fileSafe(metric)+".csv")
	writeBody(w, r, "text/csv; charset=utf-8", buf.Bytes())
	return nil
}

// fileSafe replaces characters that do not belong in a file name:
// "sec/op" is "sec-op".
func fileSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x80 && (r == '.' || r == '_' || r == '-' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9') {
			return r
		}
		return '-'
	}, s)
}
