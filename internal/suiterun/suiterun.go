// Package suiterun runs a suite: it checks out a revision of a repository,
// starts the suite's harness as the harness protocol of docs/suites.md
// says, and writes the result directory from what the harness measured and
// what nsop knows.
package suiterun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lynxbase/nsop/internal/catalog"
	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/release"
	"github.com/lynxbase/nsop/internal/runner"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
)

// DefaultTimeout bounds a harness whose suite declares no timeout.
const DefaultTimeout = 6 * time.Hour

// DefaultGrace is how long a harness has between SIGTERM and SIGKILL.
const DefaultGrace = time.Minute

// Options configure a suite run. Repo, Ref, Suite, Scale and Out are
// required.
type Options struct {
	Repo, Ref    string
	Suite, Scale string
	// Out is the result directory to write; it must not exist or be empty.
	Out string
	// Queries are the keys of the queries to run; empty means all.
	Queries []string
	// Binary is a built binary of the revision, passed as NSOP_BINARY.
	Binary string
	// Timeout overrides the suite's.
	Timeout time.Duration
	// Grace is the time between SIGTERM and SIGKILL; 0 means DefaultGrace.
	Grace time.Duration
	Env   runner.EnvOptions

	// Branch is the branch the revision belongs to; empty means the branch
	// Ref names, else main.
	Branch, GitHub string
	ReleaseTag     *regexp.Regexp
	// Workdir holds the checkout and the harness's output directory and is
	// reused by the next run. Empty means a temporary directory.
	Workdir string
}

// RefusedError is returned when the harness exits with status 2: it
// refused the suite or the scale, and nothing is recorded.
type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return "the harness refused to run: " + e.Reason }

// Run runs the suite and writes the result directory to opts.Out: files/,
// suite.json, log.txt and result.json, last. Canceling ctx stops the
// harness as a timeout does, and the result records what was measured. It
// returns the result whatever its status; an error means nothing was
// written.
func Run(ctx context.Context, opts Options) (*suite.Result, error) {
	if entries, err := os.ReadDir(opts.Out); err == nil && len(entries) > 0 {
		return nil, fmt.Errorf("result directory %s is not empty", opts.Out)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	work := opts.Workdir
	if work == "" {
		var err error
		if work, err = os.MkdirTemp("", "nsop-suite-"); err != nil {
			return nil, err
		}
		defer os.RemoveAll(work)
	}
	work, err := filepath.Abs(work)
	if err != nil {
		return nil, err
	}
	r := &run{opts: opts, log: &runner.Logger{}, startedAt: time.Now().UTC().Truncate(time.Second)}
	if err := r.prepare(ctx, work); err != nil {
		return nil, err
	}
	if err := r.check(); err != nil {
		return nil, err
	}
	if err := r.harness(ctx); err != nil {
		return nil, err
	}
	return r.write()
}

type run struct {
	opts      Options
	log       *runner.Logger
	startedAt time.Time

	src     *runner.Source
	repo    string // slug
	module  string // of go.mod at the root of the checkout
	def     *suite.Definition
	decl    *suite.SuiteDecl
	scale   suite.Scale
	queries []string
	env     model.Environment
	out     string // the harness's NSOP_OUT
	timeout time.Duration

	// What the harness did.
	exitCode   int
	stopped    string // why nsop stopped it: "stopped after 6h0m0s", "interrupted"
	lastStderr string
	finishedAt time.Time
}

// prepare checks out the revision, reads the suite and the environment.
func (r *run) prepare(ctx context.Context, work string) error {
	var err error
	r.src, err = runner.CheckOut(ctx, r.log, r.opts.Repo, r.opts.Ref, filepath.Join(work, "src"), r.opts.GitHub, r.opts.ReleaseTag)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(r.src.Dir, suite.DeclarationFile))
	if err != nil {
		return fmt.Errorf("%s at %s: %w", suite.DeclarationFile, r.opts.Ref, err)
	}
	d, err := suite.ParseDeclaration(b)
	if err != nil {
		return fmt.Errorf("%s at %s: %w", suite.DeclarationFile, r.opts.Ref, err)
	}
	if r.decl, err = d.Find(r.opts.Suite); err != nil {
		return err
	}
	i := slices.IndexFunc(r.decl.Scales, func(s suite.Scale) bool { return s.Key == r.opts.Scale })
	if i < 0 {
		keys := make([]string, len(r.decl.Scales))
		for j, s := range r.decl.Scales {
			keys[j] = s.Key
		}
		return fmt.Errorf("suite %s declares no scale %q; it declares %s", r.decl.Key, r.opts.Scale, strings.Join(keys, ", "))
	}
	r.scale = r.decl.Scales[i]
	if r.def, err = d.Definition(r.decl.Key, os.DirFS(r.src.Dir)); err != nil {
		return err
	}
	for _, q := range r.def.Queries {
		r.queries = append(r.queries, q.Key)
	}
	if len(r.opts.Queries) > 0 {
		for _, q := range r.opts.Queries {
			if !slices.Contains(r.queries, q) {
				return fmt.Errorf("suite %s declares no query %q", r.decl.Key, q)
			}
		}
		r.queries = slices.DeleteFunc(r.queries, func(q string) bool { return !slices.Contains(r.opts.Queries, q) })
	}
	r.module = modulePath(r.src.Dir)
	r.repo = catalog.Slug(model.Repo{GitHub: r.src.GitHub, Origin: r.src.Origin, Module: r.module})
	r.env = runner.ReadEnvironment(r.opts.Env)
	r.timeout = cmpOr(r.opts.Timeout, r.decl.Timeout.Duration, DefaultTimeout)
	r.out = filepath.Join(work, "out")
	if err := os.RemoveAll(r.out); err != nil {
		return err
	}
	if err := os.MkdirAll(r.out, 0o755); err != nil {
		return err
	}
	at := r.src.Info.Commit[:7]
	if r.src.Info.Tag != "" {
		at = r.src.Info.Tag + " (" + at + ")"
	}
	r.log.Printf("nsop", "%s %s of %s at %s", r.decl.Key, r.scale.Key, r.repo, at)
	r.log.Printf("nsop", "environment %s: %s", r.env.ID(), runner.Describe(r.env))
	return nil
}

// check refuses a run whose result could only be invalid, before the
// harness measures for hours: it validates what nsop records of the run.
func (r *run) check() error {
	if !suite.IsSlug(r.repo) {
		from := "the origin " + r.src.Origin
		switch {
		case r.src.GitHub != "":
			from = "--github"
		case r.module != "":
			from = "the module path"
		}
		return fmt.Errorf("the repository's slug %q, from %s, is not one such as lynxbase/lynxdb, which a suite result needs; give --github owner/name", r.repo, from)
	}
	res := r.failed("not run")
	res.FinishedAt, res.Date = res.StartedAt, r.startedAt.Format(time.DateOnly)
	if err := res.Validate(); err != nil {
		return fmt.Errorf("the result of the run would be invalid:\n%w", err)
	}
	return nil
}

// modulePath is the module path of go.mod at the root of dir, or "".
func modulePath(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(b)) {
		if m, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			m = strings.TrimSpace(m)
			if u, err := strconv.Unquote(m); err == nil {
				return u
			}
			return m
		}
	}
	return ""
}

func cmpOr[T comparable](vals ...T) T {
	var zero T
	for _, v := range vals {
		if v != zero {
			return v
		}
	}
	return zero
}

// harness runs the harness until it exits, the timeout passes or ctx is
// canceled, and records how it ended. Exit status 2 returns a
// RefusedError.
func (r *run) harness(ctx context.Context) error {
	dir := filepath.Join(r.src.Dir, filepath.FromSlash(r.decl.Dir))
	cmd := exec.Command(r.decl.Command[0], r.decl.Command[1:]...)
	cmd.Dir = dir
	// The variables of the protocol that are unset when they do not apply
	// do not come from nsop's own environment.
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == "NSOP_TAG" || name == "NSOP_VERSION" || name == "NSOP_BINARY"
	})
	cmd.Env = append(env,
		"NSOP_SUITE="+r.decl.Key,
		"NSOP_SCALE="+r.scale.Key,
		"NSOP_SCALE_ROWS="+strconv.FormatInt(r.scale.Rows, 10),
		"NSOP_QUERIES="+strings.Join(r.queries, ","),
		"NSOP_OUT="+r.out,
		"NSOP_CHECKOUT="+r.src.Dir,
		"NSOP_COMMIT="+r.src.Info.Commit,
		"NSOP_TIMEOUT="+strconv.Itoa(int(r.timeout.Seconds())),
	)
	if tag := r.src.Info.Tag; tag != "" {
		cmd.Env = append(cmd.Env, "NSOP_TAG="+tag, "NSOP_VERSION="+release.Version(tag))
	}
	if r.opts.Binary != "" {
		bin, err := filepath.Abs(r.opts.Binary)
		if err != nil {
			return err
		}
		cmd.Env = append(cmd.Env, "NSOP_BINARY="+bin)
	}
	out := &harnessLog{log: r.log}
	stdout, stderr := &lineWriter{out: out}, &lineWriter{out: out}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	// A process the harness left behind that keeps its output open does
	// not hold nsop up for longer than this.
	cmd.WaitDelay = 5 * time.Second
	setGroup(cmd)
	r.log.Printf("nsop", "run %s in %s, timeout %s", strings.Join(r.decl.Command, " "), r.decl.Dir, r.timeout)
	begin := time.Now()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the harness: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(r.timeout)
	defer timer.Stop()
	var waitErr error
	select {
	case waitErr = <-done:
	case <-timer.C:
		r.stopped = "stopped after " + r.timeout.String()
		waitErr = r.stop(cmd, done)
	case <-ctx.Done():
		r.stopped = "interrupted"
		waitErr = r.stop(cmd, done)
	}
	signalGroup(cmd, killSignal) // what the harness left running
	stdout.flush()
	stderr.flush()
	out.flush()
	r.lastStderr = stderr.last
	r.finishedAt = time.Now().UTC().Truncate(time.Second)
	r.exitCode = cmd.ProcessState.ExitCode()
	if waitErr != nil && !errors.As(waitErr, new(*exec.ExitError)) && !errors.Is(waitErr, exec.ErrWaitDelay) {
		r.log.Printf("nsop", "wait for the harness: %v", waitErr)
	}
	if r.stopped == "" {
		r.log.Printf("nsop", "the harness exited with status %d after %s", r.exitCode, time.Since(begin).Round(time.Second))
	}
	if r.exitCode == 2 && r.stopped == "" {
		return &RefusedError{Reason: cmpOr(r.lastStderr, "exit status 2")}
	}
	return nil
}

// stop sends SIGTERM to the harness's process group, gives it the grace
// period to write result.json and stop what it started, then sends SIGKILL.
func (r *run) stop(cmd *exec.Cmd, done <-chan error) error {
	grace := cmpOr(r.opts.Grace, DefaultGrace)
	r.log.Printf("nsop", "%s: SIGTERM to the harness, SIGKILL in %s", r.stopped, grace)
	signalGroup(cmd, termSignal)
	select {
	case err := <-done:
		return err
	case <-time.After(grace):
	}
	r.log.Printf("nsop", "SIGKILL to the harness")
	signalGroup(cmd, killSignal)
	return <-done
}

// write assembles the result from what the harness wrote and writes the
// result directory.
func (r *run) write() (*suite.Result, error) {
	if err := os.MkdirAll(r.opts.Out, 0o755); err != nil {
		return nil, err
	}
	if err := r.copyFiles(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(r.out)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.Name() != store.ResultFile && e.Name() != suite.FilesDir {
			r.log.Printf("nsop", "ignored %s: the harness writes result.json and files/", e.Name())
		}
	}
	def, err := json.MarshalIndent(r.def, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(r.opts.Out, suite.DefinitionFile), append(def, '\n'), 0o644); err != nil {
		return nil, err
	}

	// The log is written before the directory is checked, which needs it,
	// and again with the outcome.
	logFile := filepath.Join(r.opts.Out, suite.LogFile)
	if err := os.WriteFile(logFile, r.log.Bytes(), 0o644); err != nil {
		return nil, err
	}
	res, err := r.assemble()
	if err == nil {
		err = errors.Join(res.Validate(), suite.CheckDir(r.opts.Out, res))
	}
	if err != nil {
		r.log.Printf("nsop", "the result is invalid:\n%v", err)
		why := "invalid result.json: " + strings.ReplaceAll(err.Error(), "\n", "; ")
		if err := r.keepHarnessResult(); err != nil {
			return nil, err
		}
		res = r.failed(why + "; the harness's result.json is kept as " + HarnessResultFile)
	}
	r.log.Printf("nsop", "result %s: %s", res.Status, summary(res))
	if err := os.WriteFile(logFile, r.log.Bytes(), 0o644); err != nil {
		return nil, err
	}
	b, err := suite.Encode(res)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(r.opts.Out, store.ResultFile), b, 0o644); err != nil {
		return nil, err
	}
	return res, nil
}

// HarnessResultFile is where the result directory of an invalid result
// keeps the result.json the harness wrote, so that what it measured can be
// recovered without measuring again.
const HarnessResultFile = suite.FilesDir + "/harness-result.json"

// keepHarnessResult copies the harness's result.json to HarnessResultFile.
func (r *run) keepHarnessResult() error {
	b, err := os.ReadFile(filepath.Join(r.out, store.ResultFile))
	if err != nil {
		return err
	}
	dst := filepath.Join(r.opts.Out, filepath.FromSlash(HarnessResultFile))
	if _, err := os.Stat(dst); err == nil {
		r.log.Printf("nsop", "replaced %s, which the harness wrote, with its result.json", HarnessResultFile)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

// copyFiles copies the regular files of files/ in the harness's output to
// the result directory. A store holds only regular files, so anything else,
// such as a symbolic link, is left out with a line in the log.
func (r *run) copyFiles() error {
	src := filepath.Join(r.out, suite.FilesDir)
	if fi, err := os.Lstat(src); err != nil {
		return nil
	} else if !fi.IsDir() {
		r.log.Printf("nsop", "ignored %s: not a directory", suite.FilesDir)
		return nil
	}
	return filepath.WalkDir(src, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(r.out, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(r.opts.Out, rel)
		switch {
		case e.IsDir():
			return os.MkdirAll(dst, 0o755)
		case !e.Type().IsRegular():
			r.log.Printf("nsop", "ignored %s: not a regular file", filepath.ToSlash(rel))
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(dst)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	})
}

// base is the result with the facts nsop knows and no measurement.
func (r *run) base() *suite.Result {
	info := r.src.Info
	rev := &suite.Revision{Commit: info.Commit, Tag: info.Tag, Branch: cmpOr(r.opts.Branch, info.Branch, "main"), CommitDate: &info.CommitDate}
	if info.Tag != "" {
		rev.Version = release.Version(info.Tag)
	}
	started, finished := r.startedAt, r.finishedAt
	return &suite.Result{
		Schema:     suite.SchemaVersion,
		Repository: r.repo,
		Suite:      r.decl.Key,
		Scale:      r.scale,
		System: suite.System{Key: r.def.System.Key, Name: r.def.System.Name, Tags: r.def.System.Tags,
			Version: cmpOr(rev.Version, info.Commit[:7]), Settings: r.decl.Settings},
		Revision:    rev,
		Environment: r.env,
		Date:        finished.Format(time.DateOnly),
		StartedAt:   &started,
		FinishedAt:  &finished,
		Source:      suite.Source{Kind: suite.SourceRun, Format: suite.FormatNsop},
		Measures:    slices.Clone(r.decl.Measures),
		Queries:     []suite.QueryResult{},
		Log:         suite.LogFile,
	}
}

// failed is a result without measurements that says why.
func (r *run) failed(why string) *suite.Result {
	res := r.base()
	res.Status, res.Failure = suite.StatusFailed, why
	return res
}

// assemble merges what the harness wrote into what nsop knows: the
// harness reports measurements, nsop the identity of the result. The error
// says why the harness's result.json is invalid.
func (r *run) assemble() (*suite.Result, error) {
	res := r.base()
	b, err := os.ReadFile(filepath.Join(r.out, store.ResultFile))
	if errors.Is(err, os.ErrNotExist) {
		return r.failed(cmpOr(r.stopped, r.exitText()) + "; the harness wrote no result.json"), nil
	} else if err != nil {
		return r.failed(err.Error()), nil
	}
	h, err := suite.DecodeResult(b)
	if err != nil {
		return nil, err
	}
	for name, set := range map[string]bool{
		"repository": h.Repository != "", "suite": h.Suite != "", "scale": h.Scale != suite.Scale{},
		"system.key": h.System.Key != "", "system.name": h.System.Name != "", "revision": h.Revision != nil,
		"date": h.Date != "", "startedAt": h.StartedAt != nil, "finishedAt": h.FinishedAt != nil,
		"status": h.Status != "", "source": h.Source.Kind != "" || h.Source.Format != "", "log": h.Log != "",
	} {
		if set {
			r.log.Printf("nsop", "the harness wrote %s, which nsop sets; replaced", name)
		}
	}
	if h.System.Version != "" {
		res.System.Version = h.System.Version
	}
	if h.System.Settings != "" {
		res.System.Settings = h.System.Settings
	}
	if h.Environment != (model.Environment{}) {
		res.Environment = h.Environment
	}
	res.Load, res.Storage, res.Values, res.Notes, res.Failure = h.Load, h.Storage, h.Values, h.Notes, h.Failure
	for _, m := range h.Measures {
		if slices.ContainsFunc(res.Measures, func(d suite.Measure) bool { return d.Key == m.Key }) {
			r.log.Printf("nsop", "the harness defines measure %s, which the suite declares; kept the declaration", m.Key)
			continue
		}
		res.Measures = append(res.Measures, m)
	}

	byKey := make(map[string]suite.QueryResult)
	for _, q := range h.Queries {
		if !slices.Contains(r.queries, q.Key) {
			return nil, fmt.Errorf("query %q was not asked for", q.Key)
		}
		byKey[q.Key] = q
	}
	missing, measured := 0, 0
	for _, k := range r.queries {
		q, ok := byKey[k]
		if !ok {
			q = suite.QueryResult{Key: k, Error: "not run"}
			missing++
		}
		if slices.ContainsFunc(q.Cold, notNil) || slices.ContainsFunc(q.Hot, notNil) {
			measured++
		}
		res.Queries = append(res.Queries, q)
	}

	stopped := r.stopped != "" || r.exitCode != 0
	why := r.stopped
	if why == "" && r.exitCode != 0 {
		why = cmpOr(h.Failure, r.lastStderr, r.exitText())
	}
	if why == "" && missing > 0 {
		why = fmt.Sprintf("%d of %d queries not run", missing, len(r.queries))
	}
	switch {
	case !stopped && missing == 0:
		res.Status = suite.StatusOK
	case measured > 0:
		res.Status, res.Failure = suite.StatusPartial, why
	default:
		res.Status, res.Failure = suite.StatusFailed, why
	}
	return res, nil
}

func (r *run) exitText() string {
	if r.exitCode < 0 {
		return "the harness was killed"
	}
	return fmt.Sprintf("the harness exited with status %d", r.exitCode)
}

func notNil(v *float64) bool { return v != nil }

// Bounds of the harness's output in log.txt. The server reads a log whole
// and keeps files of up to 8 MiB in its cache of small files, so the log
// keeps up to 4 MiB of the first lines and 4 MiB of the last, timestamps
// included. A longer line is cut into lines of maxLineBytes.
const (
	maxHeadBytes = 4 << 20
	maxTailBytes = 4 << 20
	maxLineBytes = 64 << 10
	// linePrefix is what the log adds to a line of the harness.
	linePrefix = len("2006-01-02T15:04:05Z harness \n")
)

// harnessLog logs the lines of the harness's standard output and error up
// to maxHeadBytes, then keeps the last maxTailBytes of them, which flush
// adds to the log after a line saying how much was left out. Every line is
// echoed to stderr when it comes.
type harnessLog struct {
	log *runner.Logger

	mu                    sync.Mutex
	head                  int // bytes of the log taken by the first lines
	tail                  []tailLine
	tailBytes             int
	leftOut, leftOutLines int
}

type tailLine struct {
	at   time.Time
	text string
}

func (h *harnessLog) line(s string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tail == nil && h.head+len(s)+linePrefix <= maxHeadBytes {
		h.head += len(s) + linePrefix
		h.log.Printf("harness", "%s", s)
		return
	}
	h.log.Echo("harness", s)
	h.tail = append(h.tail, tailLine{time.Now(), s})
	h.tailBytes += len(s) + linePrefix
	for h.tailBytes > maxTailBytes {
		n := len(h.tail[0].text) + linePrefix
		h.tailBytes -= n
		h.leftOut += n
		h.leftOutLines++
		h.tail = h.tail[1:]
	}
}

// flush adds the last lines to the log.
func (h *harnessLog) flush() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.leftOutLines > 0 {
		h.log.Printf("nsop", "%d lines (%d bytes) of the harness's output left out", h.leftOutLines, h.leftOut)
	}
	for _, l := range h.tail {
		h.log.Append(l.at, "harness", l.text)
	}
	h.tail = nil
}

// lineWriter passes what the harness writes to one stream to out, a line
// at a time, and keeps the last line that is not empty.
type lineWriter struct {
	out  *harnessLog
	mu   sync.Mutex
	buf  []byte
	last string
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 && len(w.buf) < maxLineBytes {
			break
		}
		if i < 0 || i > maxLineBytes {
			w.line(string(w.buf[:maxLineBytes]))
			w.buf = w.buf[maxLineBytes:]
			continue
		}
		w.line(string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

func (w *lineWriter) line(s string) {
	if s = strings.TrimRight(s, "\r"); strings.TrimSpace(s) != "" {
		w.out.line(s)
		w.last = strings.TrimSpace(s)
	}
}

// flush passes on a last line without a newline.
func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > 0 {
		w.line(string(w.buf))
		w.buf = nil
	}
}

// summary is one line on what the result holds.
func summary(res *suite.Result) string {
	measured := 0
	for _, q := range res.Queries {
		if slices.ContainsFunc(q.Cold, notNil) || slices.ContainsFunc(q.Hot, notNil) {
			measured++
		}
	}
	parts := []string{fmt.Sprintf("%d of %d queries measured", measured, len(res.Queries))}
	if res.Load != nil && res.Load.Seconds != nil {
		parts = append(parts, fmt.Sprintf("load %.1f s", *res.Load.Seconds))
	}
	if res.Storage != nil && res.Storage.Bytes != nil {
		parts = append(parts, fmt.Sprintf("storage %d bytes", *res.Storage.Bytes))
	}
	if res.Failure != "" {
		parts = append(parts, res.Failure)
	}
	return strings.Join(parts, ", ")
}
