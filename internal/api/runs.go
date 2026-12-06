package api

import (
	"archive/zip"
	"bytes"
	"crypto/subtle"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/stats"
	"github.com/lynxbase/nsop/internal/store"
)

// defaultRepositories is the number of repositories whose runs GET /runs
// returns without the repo parameter: the most recently active.
const defaultRepositories = 20

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	all := snap.Repositories()
	shown, err := repositoriesParam(r)
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	if shown == nil {
		shown = all[:min(defaultRepositories, len(all))]
	}
	resp := RunsResponse{Repositories: make([]Repository, len(all)), Shown: make([]string, len(shown)), Runs: []RunSummary{}}
	for i, repo := range all {
		resp.Repositories[i] = repository(repo)
	}
	isShown := make(map[*catalog.Repository]bool, len(shown))
	for i, repo := range shown {
		resp.Shown[i] = repo.Slug
		isShown[repo] = true
		if sr := repo.Suites(); sr != nil {
			for _, st := range sr.Suites {
				resp.Suites = append(resp.Suites, SuiteColumn{Repo: repo.Slug, Suite: st.Key, Title: st.Title, Scale: st.DefaultScale})
			}
		}
	}
	machine := r.URL.Query().Get("machine")
	for _, run := range snap.Runs() {
		if !isShown[run.Repository()] || machine != "" && run.Host.Key != machine {
			continue
		}
		sum := RunSummary{
			RunRef:             runRef(run),
			BenchmarksExpected: run.BenchmarksExpected,
			Failure:            optString(run.Failure),
			HasLog:             run.HasLog,
			Suites:             suiteFigures(snap.RunSuites(run, false)),
		}
		prev := snap.Previous(run)
		sum.Previous = runRefPtr(prev)
		if run.HasResults() {
			res, err := run.Results()
			if err != nil {
				return err
			}
			sum.Benchmarks = len(res.Benchmarks)
			if prev != nil {
				c, err := s.cat.Compare(prev, run)
				if err != nil {
					return err
				}
				o := c.Overview()
				sum.GeomeanPct = optPtr(o.SecPerOp)
				sum.Faster, sum.Slower = &o.Faster, &o.Slower
			}
		}
		resp.Runs = append(resp.Runs, sum)
	}
	return writeJSON(w, r, resp)
}

func (s *Server) runDetail(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	logEntries, err := readLog(run)
	if err != nil {
		return err
	}
	history := snap.History(run)
	d := RunDetail{
		Repo:        repository(run.Repository()),
		Run:         runMeta(run),
		Packages:    []PackageGroup{},
		CustomUnits: []string{},
		HistoryRuns: historyRefs(history),
		Log:         logEntries,
		Suites:      suiteFigures(snap.RunSuites(run, true)),
		Machines:    []MachineRun{},
	}
	for _, q := range snap.OnMachines(run) {
		d.Machines = append(d.Machines, MachineRun{Machine: suiteMachine(q.Host), Run: runRef(q)})
	}
	prev := snap.Previous(run)
	d.Previous = runRefPtr(prev)
	if !run.HasResults() {
		return writeJSON(w, r, d)
	}

	res, err := run.Results()
	if err != nil {
		return err
	}
	d.Run.Benchmarks = len(res.Benchmarks)
	var sec *stats.UnitComparison
	if prev != nil {
		c, err := s.cat.Compare(prev, run)
		if err != nil {
			return err
		}
		o := c.Overview()
		d.Summary = &RunComparison{
			Base:  runRef(prev),
			Alpha: stats.Alpha,
			Geomean: GeomeanChanges{
				SecPerOp:    optPtr(o.SecPerOp),
				BytesPerOp:  optPtr(o.BytesPerOp),
				AllocsPerOp: optPtr(o.AllocsPerOp),
			},
			Faster:    o.Faster,
			Slower:    o.Slower,
			Unchanged: o.Unchanged,
		}
		sec = c.Unit(secPerOp)
	}
	for _, u := range stats.Units(res) {
		if !isStandardUnit(u) {
			d.CustomUnits = append(d.CustomUnits, u)
		}
	}
	index, err := functionIndex(run)
	if err != nil {
		return err
	}

	for i := range res.Benchmarks {
		b := &res.Benchmarks[i]
		if n := len(d.Packages); n == 0 || d.Packages[n-1].Pkg != b.Package {
			files, err := run.TestFiles(b.Package)
			if err != nil {
				return err
			}
			g := PackageGroup{Pkg: b.Package, Files: append([]string{}, files...), Benchmarks: []BenchmarkRow{}}
			if pc := packageComparison(sec, b.Package); pc != nil {
				g.Faster, g.Slower = pc.Faster, pc.Slower
				if pc.Geomean != nil {
					g.GeomeanPct = opt(pc.Geomean.Pct)
				}
			}
			d.Packages = append(d.Packages, g)
		}
		m := metricsOf(b)
		row := BenchmarkRow{
			Name:        b.Name,
			Procs:       b.Procs,
			N:           medianIters(b),
			Samples:     len(b.Iterations),
			SecPerOp:    m.secPerOp,
			CIPct:       m.ciPct,
			BytesPerSec: m.bytesPerSec,
			BytesPerOp:  m.bytesPerOp,
			AllocsPerOp: m.allocsOp,
			Custom:      m.custom,
			Test:        locationLink(run.Run, b.Test),
			Profiles:    profileTypes(b),
		}
		if sec != nil {
			if cr := sec.Row(stats.Key{Package: b.Package, Name: b.Name}); cr != nil {
				row.Delta = ptr(delta(cr.Delta))
			}
		}
		if row.History, err = historyMedians(history, stats.Key{Package: b.Package, Name: b.Name}); err != nil {
			return err
		}
		if ms := measures(run, index, i); len(ms) > 0 {
			row.Src = ms[0].Link
		}
		d.Packages[len(d.Packages)-1].Benchmarks = append(d.Packages[len(d.Packages)-1].Benchmarks, row)
	}
	d.Run.Packages = len(d.Packages)
	return writeJSON(w, r, d)
}

func packageComparison(u *stats.UnitComparison, pkg string) *stats.PackageComparison {
	if u == nil {
		return nil
	}
	for i := range u.Packages {
		if u.Packages[i].Package == pkg {
			return &u.Packages[i]
		}
	}
	return nil
}

// functionIndex returns functions.json of run, or nil when it has none.
func functionIndex(run *catalog.Run) (*model.FunctionIndex, error) {
	index, err := run.Functions()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return index, err
}

// measures returns the functions under test of benchmark i.
func measures(run *catalog.Run, index *model.FunctionIndex, i int) []FunctionLink {
	out := []FunctionLink{}
	if index == nil || i >= len(index.Measures) {
		return out
	}
	for _, fi := range index.Measures[i] {
		if fi < 0 || fi >= len(index.Functions) {
			continue
		}
		f := index.Functions[fi]
		fl := FunctionLink{Name: f.Name, Short: shortName(run, f.Name, f.File)}
		if f.File != "" {
			fl.Link = sourceLink(run.Run, f.File, f.Line, 0)
		}
		out = append(out, fl)
	}
	return out
}

func runMeta(run *catalog.Run) RunMeta {
	m := RunMeta{
		RunRef:      runRef(run),
		Tag:         optString(run.Tag),
		CommitURL:   commitURL(run.Repo, run.Commit),
		Trigger:     optString(run.Trigger),
		TriggeredBy: optString(run.TriggeredBy),
		Runner:      RunnerInfo{Name: run.Runner.Name, Note: optString(run.Runner.Note)},
		Machine: MachineInfo{
			Type:  optString(run.Machine.Type),
			CPU:   run.Machine.CPU,
			Cores: run.Machine.Cores,
		},
		Environment:        environment(run.Env()),
		Go:                 GoInfo{Version: run.Go.Version, GOOS: run.Go.GOOS, GOARCH: run.Go.GOARCH},
		GOMAXPROCS:         run.GOMAXPROCS,
		Flags:              flagsText(run.Flags),
		Count:              run.Flags.Count,
		Command:            runCommand(run.Flags),
		StartedAt:          run.StartedAt,
		BenchmarksExpected: run.BenchmarksExpected,
		Failure:            optString(run.Failure),
	}
	if run.Machine.MemoryBytes > 0 {
		m.Machine.MemoryBytes = ptr(run.Machine.MemoryBytes)
	}
	if !run.FinishedAt.IsZero() {
		m.FinishedAt = ptr(run.FinishedAt)
		m.DurationSec = ptr(run.FinishedAt.Sub(run.StartedAt).Seconds())
	}
	return m
}

func environment(e model.Environment) Environment {
	out := Environment{
		ID:          e.ID(),
		Machine:     e.Machine(),
		Name:        optString(e.Name),
		MachineType: optString(e.MachineType),
		CPU:         optString(e.CPU),
		OS:          optString(e.OS),
		Arch:        optString(e.Arch),
		Nodes:       max(e.Nodes, 1),
		OSVersion:   optString(e.OSVersion),
		Kernel:      optString(e.Kernel),
		Disk:        optString(e.Disk),
		Note:        optString(e.Note),
	}
	if e.Cores > 0 {
		out.Cores = ptr(e.Cores)
	}
	if e.MemoryBytes > 0 {
		out.MemoryBytes = ptr(e.MemoryBytes)
	}
	return out
}

// flagsText is "-benchtime 1s -count 10 -benchmem".
func flagsText(f model.Flags) string {
	var parts []string
	if f.Benchtime != "" {
		parts = append(parts, "-benchtime "+shellQuote(f.Benchtime))
	}
	if f.Count > 0 {
		parts = append(parts, "-count "+strconv.Itoa(f.Count))
	}
	if f.Benchmem {
		parts = append(parts, "-benchmem")
	}
	return strings.Join(parts, " ")
}

// runCommand is the go test command of a whole run:
// go test -run '^$' -bench . -benchmem -count 10 -benchtime 1s ./pkg/...
func runCommand(f model.Flags) string {
	parts := []string{"go test -run '^$' -bench ."}
	if f.Benchmem {
		parts = append(parts, "-benchmem")
	}
	if f.Count > 0 {
		parts = append(parts, "-count "+strconv.Itoa(f.Count))
	}
	if f.Benchtime != "" {
		parts = append(parts, "-benchtime "+shellQuote(f.Benchtime))
	}
	for _, p := range f.Packages {
		parts = append(parts, shellQuote(p))
	}
	return strings.Join(parts, " ")
}

// readLog parses log.txt: "<RFC 3339> <source> <message>" per line. A line
// that does not parse continues the message before it, or starts an entry
// without a source at the run's start time: the runner writes only events,
// but a log uploaded with a bundle may begin with text of another tool.
func readLog(run *catalog.Run) ([]LogEntry, error) {
	entries := []LogEntry{}
	if !run.HasLog {
		return entries, nil
	}
	f, err := run.Open(store.LogFile)
	if errors.Is(err, fs.ErrNotExist) {
		return entries, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		ts, rest, _ := strings.Cut(line, " ")
		t, err := time.Parse(time.RFC3339, ts)
		if err != nil || rest == "" {
			if n := len(entries); n > 0 {
				entries[n-1].Message += "\n" + line
			} else {
				entries = append(entries, LogEntry{Time: run.StartedAt, Message: line})
			}
			continue
		}
		src, msg, _ := strings.Cut(rest, " ")
		entries = append(entries, LogEntry{Time: t, Source: optString(src), Message: msg})
	}
	return entries, nil
}

func (s *Server) runLog(w http.ResponseWriter, r *http.Request) error {
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	b, err := readRunFile(run, store.LogFile)
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("run %s has no log", run.Ref)
	}
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	textDownload(w, r, run.Repository(), "nsop-"+run.Ref+"-log.txt")
	writeBody(w, r, "text/plain; charset=utf-8", b)
	return nil
}

func readRunFile(run *catalog.Run, rel string) ([]byte, error) {
	f, err := run.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// raw writes the go test output of every call of the run in manifest order,
// or with pkg and name that of one benchmark, as BenchmarkDetail.output
// has it.
func (s *Server) raw(w http.ResponseWriter, r *http.Request) error {
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	if q := r.URL.Query(); q.Has("pkg") || q.Has("name") {
		return benchmarkRaw(w, r, run)
	}
	m, err := run.Manifest()
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("run %s has no output", run.Ref)
	}
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	var buf bytes.Buffer
	var seen []string
	for _, e := range m.Benchmarks {
		if e.Output == "" || slices.Contains(seen, e.Output) {
			continue
		}
		seen = append(seen, e.Output)
		b, err := readRunFile(run, e.Output)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		buf.Write(b)
		if len(b) > 0 && b[len(b)-1] != '\n' {
			buf.WriteByte('\n')
		}
	}
	textDownload(w, r, run.Repository(), "nsop-"+run.Ref+"-raw.txt")
	writeBody(w, r, "text/plain; charset=utf-8", buf.Bytes())
	return nil
}

func benchmarkRaw(w http.ResponseWriter, r *http.Request, run *catalog.Run) error {
	_, b, err := benchmarkParam(r, run)
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	var out []byte
	if b.Output != "" {
		out, err = readRunFile(run, b.Output)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	textDownload(w, r, run.Repository(), "nsop-"+run.Ref+"-"+benchmarkFileName(b.Name)+"-raw.txt")
	writeBody(w, r, "text/plain; charset=utf-8", []byte(outputText(string(out))))
	return nil
}

// resultsFile serves results.json of the run as the store holds it.
func (s *Server) resultsFile(w http.ResponseWriter, r *http.Request) error {
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	if err := withResults(run); err != nil {
		return err
	}
	return storedFile(w, r, run, store.ResultsFile)
}

// runFile serves run.json of the run as the store holds it; every run has
// one, failed runs too.
func (s *Server) runFile(w http.ResponseWriter, r *http.Request) error {
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	return storedFile(w, r, run, store.RunFile)
}

// storedFile writes the JSON file name of the run directory as stored, as
// the download nsop-{ref}-{name}.
func storedFile(w http.ResponseWriter, r *http.Request, run *catalog.Run, name string) error {
	b, err := readRunFile(run, name)
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("run %s has no %s", run.Ref, name)
	}
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	saveAs(w, r, run.Repository(), "nsop-"+run.Ref+"-"+name)
	writeBody(w, r, "application/json", b)
	return nil
}

// runCSV writes the benchmark table of the run: one row per benchmark with
// the medians in base units and the sec/op change against previous.
func (s *Server) runCSV(w http.ResponseWriter, r *http.Request) error {
	snap := snapshot(r)
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	if err := withResults(run); err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	res, err := run.Results()
	if err != nil {
		return err
	}
	var sec *stats.UnitComparison
	if prev := snap.Previous(run); prev != nil {
		c, err := s.cat.Compare(prev, run)
		if err != nil {
			return err
		}
		sec = c.Unit(secPerOp)
	}
	var custom []string
	for _, u := range stats.Units(res) {
		if !isStandardUnit(u) {
			custom = append(custom, u)
		}
	}

	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	header := []string{"package", "name", "procs", "n", secPerOp, "ci_pct", bytesPerSec, bytesPerOp, allocsPerOp}
	header = append(header, custom...)
	cw.Write(append(header, "delta_pct", "significant"))
	for i := range res.Benchmarks {
		b := &res.Benchmarks[i]
		m := metricsOf(b)
		rec := []string{b.Package, b.Name, strconv.Itoa(b.Procs), strconv.FormatInt(medianIters(b), 10),
			formatNum(m.secPerOp), formatOpt(m.ciPct), formatOpt(m.bytesPerSec), formatOpt(m.bytesPerOp), formatOpt(m.allocsOp)}
		for _, u := range custom {
			cell := ""
			for _, c := range m.custom {
				if c.Unit == u {
					cell = formatNum(c.Value)
				}
			}
			rec = append(rec, cell)
		}
		pct, sig := "", ""
		if sec != nil {
			if cr := sec.Row(stats.Key{Package: b.Package, Name: b.Name}); cr != nil {
				pct, sig = formatOpt(optPtr(cr.Delta.Pct)), strconv.FormatBool(cr.Delta.Significant)
			}
		}
		cw.Write(append(rec, pct, sig))
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	saveAs(w, r, run.Repository(), "nsop-"+run.Ref+".csv")
	writeBody(w, r, "text/csv; charset=utf-8", buf.Bytes())
	return nil
}

func formatNum(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }

func formatOpt(x *float64) string {
	if x == nil {
		return ""
	}
	return formatNum(*x)
}

// profileFileName names a profile file of a benchmark:
// "BenchmarkPhrase__phrase.cpu.pprof".
func profileFileName(name, kind string) string {
	return benchmarkFileName(name) + "." + kind + ".pprof"
}

// profilesZip streams every profile file of the run as a zip archive with
// entries <pkg>/<benchmark>.<kind>.pprof.
func (s *Server) profilesZip(w http.ResponseWriter, r *http.Request) error {
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	m, err := run.Manifest()
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("run %s has no profiles", run.Ref)
	}
	if err != nil {
		return err
	}
	if unchanged(w, r) {
		return nil
	}
	w.Header().Set("Content-Type", "application/zip")
	saveAs(w, r, run.Repository(), "nsop-"+run.Ref+"-profiles.zip")
	if r.Method == http.MethodHead {
		return nil
	}
	zw := zip.NewWriter(w)
	for _, e := range m.Benchmarks {
		for _, kind := range profile.FileKinds {
			file, ok := e.Profiles[kind]
			if !ok {
				continue
			}
			if err := addZipEntry(zw, run, path.Join(e.Package, profileFileName(e.Name, kind)), file); err != nil {
				// The response has started; all that is left is to cut it.
				s.log.Error("write profiles.zip", "run", run.ID, "file", file, "err", err)
				panic(http.ErrAbortHandler)
			}
		}
	}
	if err := zw.Close(); err != nil {
		s.log.Error("write profiles.zip", "run", run.ID, "err", err)
	}
	return nil
}

func addZipEntry(zw *zip.Writer, run *catalog.Run, name, file string) error {
	f, err := run.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	// Profiles are gzipped already.
	ew, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: run.StartedAt})
	if err != nil {
		return err
	}
	_, err = io.Copy(ew, f)
	return err
}

// pprof serves one profile file; type is a file kind or a sample type, which
// names the file it reads.
func (s *Server) pprof(w http.ResponseWriter, r *http.Request) error {
	run, err := resolveRun(r)
	if err != nil {
		return err
	}
	v := r.URL.Query().Get("type")
	kind, err := profile.ParseFileKind(v)
	if err != nil {
		return badRequest("bad parameter type: %q is not one of %s, mem", v, sampleTypeList())
	}
	_, b, err := benchmarkParam(r, run)
	if err != nil {
		return err
	}
	file, ok := b.Profiles[kind]
	if !ok {
		return notFound("benchmark %s %s has no %s profile in run %s", b.Package, b.Name, kind, run.Ref)
	}
	f, err := run.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return notFound("profile %s of run %s is missing", file, run.Ref)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	if unchanged(w, r) {
		return nil
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	saveAs(w, r, run.Repository(), profileFileName(b.Name, kind))
	if r.Method == http.MethodHead {
		return nil
	}
	if _, err := io.Copy(w, f); err != nil {
		s.log.Error("write profile", "run", run.ID, "file", file, "err", err)
	}
	return nil
}

// maxUpload bounds the body of POST /runs.
const maxUpload = importer.MaxArchiveBytes

// uploaded is the answer to POST /runs.
type uploaded struct {
	// Run is nil for a run older than the runs the server serves.
	Run        *RunRef `json:"run"`
	Benchmarks int     `json:"benchmarks"`
}

// authorizeUpload checks the bearer token of an upload.
func (s *Server) authorizeUpload(w http.ResponseWriter, r *http.Request) error {
	if s.uploadToken == "" {
		return notFound("uploads are off")
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(s.uploadToken)) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="nsop"`)
		return &httpError{http.StatusUnauthorized, "missing or wrong bearer token"}
	}
	return nil
}

// upload imports a bundle sent as a gzipped tar archive.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) error {
	if err := s.authorizeUpload(w, r); err != nil {
		return err
	}
	// The importer reports a cut stream as an invalid archive; a body that
	// used up the limit was cut here.
	body := &io.LimitedReader{R: r.Body, N: maxUpload + 1}
	imp, err := s.imp.ImportArchive(body)
	var invalid *importer.InvalidBundleError
	switch {
	case err != nil && body.N <= 0:
		return &httpError{http.StatusRequestEntityTooLarge, fmt.Sprintf("archive larger than %d bytes", maxUpload)}
	case errors.As(err, &invalid):
		return badRequest("invalid bundle: %s", strings.Join(invalid.Problems, "; "))
	case err != nil:
		return err
	}
	snap, err := s.cat.Reload()
	if err != nil {
		return err
	}
	b, err := json.Marshal(uploaded{Run: runRefPtr(snap.Resolve(imp.Run.ID)), Benchmarks: imp.Benchmarks})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	w.Write(b)
	return nil
}
