// Package runner is the micro runner: it runs the Go benchmarks of a
// repository at one commit, one go test call per leaf benchmark, and writes
// a bundle (docs/architecture.md, "Bundle").
package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lynxbase/nsop/internal/model"
	"github.com/lynxbase/nsop/internal/release"
)

// Options configure a run. Repo, Ref and Out are required.
type Options struct {
	Repo string // path or URL of a git repository; never modified
	Ref  string // tag, branch or commit
	Out  string // bundle directory to create; must not exist or be empty

	// Kind is release when a release tag points at the commit and commit
	// otherwise, unless set.
	Kind   model.RunKind
	Branch string

	Packages     []string       // go list patterns, "./..."
	Bench        *regexp.Regexp // top-level benchmark names to run; nil runs all
	Count        int
	Benchtime    string
	Timeout      time.Duration // of one go test call
	MutexProfile bool

	RunnerName  string
	RunnerNote  string
	MachineType string
	Trigger     string
	TriggeredBy string
	GitHub      string // "owner/name"; parsed from the origin URL of Repo when empty

	ReleaseTag *regexp.Regexp // release tags; nil means release.DefaultTagPattern

	// Workdir holds the clone and the test binaries and is reused by the
	// next run. Empty means a temporary directory, removed at the end.
	Workdir string
}

// ErrInterrupted is returned, with the bundle of what was collected, when
// the context is canceled during a run.
var ErrInterrupted = errors.New("interrupted")

// Run runs the benchmarks and writes the bundle to opts.Out. The bundle is
// written, and its directory returned, once the ref has resolved to a commit;
// a failed or interrupted run also returns an error. Canceling ctx stops the
// run after the current go test call.
func Run(ctx context.Context, opts Options) (bundleDir string, err error) {
	if err := checkOut(opts.Out); err != nil {
		return "", err
	}
	if opts.ReleaseTag == nil {
		opts.ReleaseTag = regexp.MustCompile(release.DefaultTagPattern)
	}
	r := &run{opts: opts, log: &logger{}, startedAt: time.Now().UTC()}

	work := opts.Workdir
	if work == "" {
		if work, err = os.MkdirTemp("", "nsop-run-"); err != nil {
			return "", err
		}
		defer func() {
			if err := os.RemoveAll(work); err != nil {
				fmt.Fprintln(os.Stderr, "nsop: remove work directory:", err)
			}
		}()
	}
	r.checkout = filepath.Join(work, "src")
	// Test binaries are built from the checkout and run in their package
	// directory, so the paths given to them must be absolute.
	if r.binDir, err = filepath.Abs(filepath.Join(work, "bin")); err != nil {
		return "", err
	}
	if r.outAbs, err = filepath.Abs(opts.Out); err != nil {
		return "", err
	}

	info, err := r.prepare(ctx)
	if err != nil {
		return "", err
	}
	if err := r.writeBundle(ctx, info); err != nil {
		return "", err
	}
	switch {
	case r.interrupted:
		return opts.Out, ErrInterrupted
	case r.result.Status == model.StatusFailed:
		return opts.Out, fmt.Errorf("run failed: %s", r.result.Failure)
	}
	return opts.Out, nil
}

func checkOut(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("bundle directory %s is not empty", dir)
	}
	return nil
}

type run struct {
	opts      Options
	log       *logger
	startedAt time.Time

	repo     string // Repo as git accepts it: an absolute path or a URL
	origin   string // model.Repo.Origin
	checkout string
	binDir   string
	outAbs   string // opts.Out as an absolute path
	env      environment

	pkgs     []*testPackage // packages with benchmarks
	leaves   []leaf
	manifest []model.ManifestEntry
	// expected counts the leaves found and the benchmarks that failed
	// before a leaf could be named: in the build or the discovery run.
	expected    int
	interrupted bool
	result      model.Run
}

type leaf struct {
	pkg  *testPackage
	name string
}

// prepare clones or fetches the repository, resolves the ref and checks out
// its commit.
func (r *run) prepare(ctx context.Context) (*release.Info, error) {
	r.repo = r.opts.Repo
	if _, err := os.Stat(r.repo); err == nil {
		abs, err := filepath.Abs(r.repo)
		if err != nil {
			return nil, err
		}
		r.repo = abs
	}
	origin := r.repo
	if filepath.IsAbs(r.repo) {
		if remote, err := command(r.repo, "git", "remote", "get-url", "origin"); err == nil && remote != "" {
			origin = remote
		}
	}
	r.origin = withoutCredentials(origin)
	if r.opts.GitHub == "" {
		r.opts.GitHub = release.GitHubRepo(origin)
	}

	if _, err := os.Stat(filepath.Join(r.checkout, ".git")); err == nil {
		r.log.printf("git", "fetch %s into %s", r.repo, r.checkout)
		if _, err := command(r.checkout, "git", "remote", "set-url", "origin", r.repo); err != nil {
			return nil, err
		}
		if _, err := command(r.checkout, "git", "fetch", "--quiet", "--tags", "--force", "origin"); err != nil {
			return nil, err
		}
	} else {
		r.log.printf("git", "clone %s into %s", r.repo, r.checkout)
		if err := os.MkdirAll(filepath.Dir(r.checkout), 0o755); err != nil {
			return nil, err
		}
		if _, err := command("", "git", "clone", "--quiet", "--no-checkout", r.repo, r.checkout); err != nil {
			return nil, err
		}
	}
	info, err := release.Resolve(ctx, r.checkout, r.opts.Ref, r.opts.ReleaseTag)
	if err != nil {
		return nil, err
	}
	if _, err := command(r.checkout, "git", "checkout", "--quiet", "--force", "--detach", info.Commit); err != nil {
		return nil, err
	}
	// Benchmarks may leave files in their package directory.
	if _, err := command(r.checkout, "git", "clean", "-ffdxq"); err != nil {
		return nil, err
	}
	tag, parent := "none", "none"
	if info.Tag != "" {
		tag = info.Tag
	}
	if info.Parent != nil {
		parent = fmt.Sprintf("%s, %d commits since", info.Parent.Tag, len(info.Commits))
	}
	r.log.printf("git", "%s is %s; release tag %s; parent release %s", r.opts.Ref, info.Commit, tag, parent)
	return info, nil
}

// withoutCredentials drops the user and password of a URL, which can carry
// an access token.
func withoutCredentials(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.User == nil || u.Host == "" {
		return s
	}
	u.User = nil
	return u.String()
}

// writeBundle runs the benchmarks and writes everything the bundle holds.
func (r *run) writeBundle(ctx context.Context, info *release.Info) error {
	id := r.startedAt.Format("20060102T150405Z") + "-" + info.Commit[:7]
	r.result = model.Run{
		Schema:      model.SchemaVersion,
		ID:          id,
		Kind:        r.opts.Kind,
		Repo:        model.Repo{GitHub: r.opts.GitHub, Origin: r.origin},
		Commit:      info.Commit,
		Branch:      r.opts.Branch,
		CommitDate:  info.CommitDate,
		Parent:      info.Parent,
		Commits:     info.Commits,
		Trigger:     r.opts.Trigger,
		TriggeredBy: r.opts.TriggeredBy,
		Runner:      model.Runner{Name: r.opts.RunnerName, Note: r.opts.RunnerNote},
		Machine:     model.Machine{Type: r.opts.MachineType},
		Flags: model.Flags{
			Benchtime: r.opts.Benchtime,
			Count:     r.opts.Count,
			Benchmem:  true,
			Packages:  r.opts.Packages,
		},
		StartedAt: r.startedAt,
	}
	if r.result.Kind == "" {
		r.result.Kind = model.KindCommit
		if info.Tag != "" {
			r.result.Kind = model.KindRelease
		}
	}
	if r.result.Kind == model.KindRelease {
		if info.Tag == "" {
			return fmt.Errorf("kind release: no tag matching %s points at %s", r.opts.ReleaseTag, info.Commit)
		}
		r.result.Tag = info.Tag
		r.result.Version = release.Version(info.Tag)
		r.result.ReleaseDate = info.ReleaseDate
	}

	r.log.printf("runner", "run %s of %s into %s", id, r.opts.Ref, r.opts.Out)
	for _, dir := range []string{"raw", "profiles", "sources"} {
		if err := os.MkdirAll(filepath.Join(r.opts.Out, dir), 0o755); err != nil {
			return err
		}
	}
	failure := r.benchmark(ctx)
	r.captureSources()
	r.finish(failure)

	manifest := model.Manifest{Schema: model.SchemaVersion, Benchmarks: r.manifest}
	if manifest.Benchmarks == nil {
		manifest.Benchmarks = []model.ManifestEntry{}
	}
	if err := writeJSON(filepath.Join(r.opts.Out, "benchmarks.json"), manifest); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(r.opts.Out, "run.json"), r.result); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(r.opts.Out, "log.txt"), r.log.buf.Bytes(), 0o644)
}

// benchmark records the environment, then builds, discovers and measures.
// It returns a failure that stopped the run before any benchmark ran.
func (r *run) benchmark(ctx context.Context) string {
	var err error
	if r.env, err = readEnvironment(r.checkout); err != nil {
		r.log.printf("runner", "%v", err)
		return firstLine(err.Error())
	}
	r.result.Repo.Module = r.env.module
	r.result.Machine.CPU = r.env.cpu
	r.result.Machine.Cores = r.env.cores
	r.result.Machine.MemoryBytes = r.env.memoryBytes
	r.result.Go = model.GoEnv{Version: r.env.goVersion, GOOS: r.env.goos, GOARCH: r.env.goarch}
	r.result.GOMAXPROCS = r.env.gomaxprocs
	r.log.printf("runner", "%s %s/%s, GOMAXPROCS %d, %s, module %s", r.env.goVersion, r.env.goos, r.env.goarch, r.env.gomaxprocs, r.env.cpu, r.env.module)

	if err := r.findBenchmarks(ctx); err != nil {
		r.log.printf("runner", "%v", err)
		return firstLine(err.Error())
	}
	r.measure(ctx)
	return ""
}

// findBenchmarks builds a test binary per package with benchmarks and finds
// the leaf benchmarks of each matching top-level benchmark.
func (r *run) findBenchmarks(ctx context.Context) error {
	r.log.printf("runner", "list packages %s", strings.Join(r.opts.Packages, " "))
	pkgs, err := listPackages(r.checkout, r.env.module, r.opts.Packages)
	if err != nil {
		return err
	}
	for _, p := range pkgs {
		if p.Error != nil {
			r.log.printf("runner", "package %s: %s", p.ImportPath, p.Error.Err)
			continue
		}
		funcs, err := benchmarkFuncs(p)
		if err != nil {
			r.log.printf("runner", "package %s: %v", p.ImportPath, err)
			continue
		}
		for _, f := range funcs {
			if r.opts.Bench == nil || r.opts.Bench.MatchString(f) {
				p.funcs = append(p.funcs, f)
			}
		}
		if len(p.funcs) > 0 {
			r.pkgs = append(r.pkgs, p)
		}
	}
	r.log.printf("build", "start: %d of %d packages have matching benchmarks", len(r.pkgs), len(pkgs))
	if err := os.RemoveAll(r.binDir); err != nil {
		return err
	}
	if err := os.MkdirAll(r.binDir, 0o755); err != nil {
		return err
	}
	for i, p := range r.pkgs {
		if ctx.Err() != nil {
			r.interrupted = true
			break
		}
		start := time.Now()
		out, err := build(r.checkout, p, filepath.Join(r.binDir, strconv.Itoa(i)+".test"))
		if err != nil {
			r.log.printf("build", "%s: %v\n%s", p.ImportPath, err, out)
			for _, f := range p.funcs {
				r.manifest = append(r.manifest, model.ManifestEntry{
					Package: p.rel, Name: f, Status: model.EntryFailed,
					Error: "build failed: " + firstLine(out),
				})
			}
			continue
		}
		fmt.Fprintf(os.Stderr, "build %s  %s\n", p.rel, since(start))
		r.discover(ctx, p)
	}
	r.expected = len(r.manifest) + len(r.leaves)
	r.log.printf("build", "end: %d benchmarks to run, %d failed before running", len(r.leaves), len(r.manifest))
	return nil
}

// discover lists the top-level benchmarks of a built package and runs each
// once to learn its leaves: sub-benchmark names are known only at run time.
func (r *run) discover(ctx context.Context, p *testPackage) {
	var stdout bytes.Buffer
	if _, err := r.test(p, &stdout, "-test.list", "^Benchmark"); err != nil {
		r.log.printf(p.rel, "list benchmarks: %v", err)
		r.failFuncs(p, p.funcs, "list benchmarks: "+err.Error())
		return
	}
	var tops []string
	for _, name := range strings.Fields(stdout.String()) {
		if strings.HasPrefix(name, "Benchmark") && (r.opts.Bench == nil || r.opts.Bench.MatchString(name)) {
			tops = append(tops, name)
		}
	}
	for _, top := range tops {
		if ctx.Err() != nil {
			r.interrupted = true
			return
		}
		stdout.Reset()
		stderr, err := r.test(p, &stdout,
			"-test.run", "^$", "-test.bench", leafPattern(top), "-test.benchtime", "1x",
			"-test.timeout", r.opts.Timeout.String(), "-test.v")
		d := parseDiscovery(stdout.Bytes(), r.env.gomaxprocs)
		for _, name := range d.leaves {
			r.leaves = append(r.leaves, leaf{pkg: p, name: name})
		}
		if err == nil && len(d.failed) == 0 {
			if len(d.leaves) == 0 {
				// Without -test.v go test prints nothing for a
				// benchmark that calls b.Skip.
				r.log.printf(p.rel, "%s printed no result: skipped", top)
			}
			continue
		}
		msg := failureLine(stdout.Bytes(), stderr, err)
		r.log.printf(p.rel, "discover %s: %s\n%s", top, msg, stdout.String())
		failed := d.failed
		if len(failed) == 0 {
			failed = []string{top}
		}
		r.failFuncs(p, failed, msg)
	}
}

func (r *run) failFuncs(p *testPackage, names []string, msg string) {
	for _, name := range names {
		r.manifest = append(r.manifest, model.ManifestEntry{
			Package: p.rel, Name: name, Status: model.EntryFailed, Error: msg,
		})
	}
}

// measure runs each leaf on its own, one call at a time.
func (r *run) measure(ctx context.Context) {
	if r.interrupted {
		return
	}
	r.log.printf("runner", "measure start: %d benchmarks, count %d, benchtime %s", len(r.leaves), r.opts.Count, r.opts.Benchtime)
	ran, failed := 0, 0
	for i, l := range r.leaves {
		if ctx.Err() != nil {
			r.interrupted = true
			break
		}
		e := r.measureLeaf(l)
		r.manifest = append(r.manifest, e)
		ran++
		line := fmt.Sprintf("[%d/%d] %s %s  %.1fs", i+1, len(r.leaves), l.pkg.rel, l.name, e.DurationSec)
		if e.Status == model.EntryFailed {
			failed++
			r.log.printf(l.pkg.rel, "%s: %s", l.name, e.Error)
			line += "  FAILED: " + e.Error
		}
		fmt.Fprintln(os.Stderr, line)
	}
	r.log.printf("runner", "measure end: %d benchmarks ran, %d failed", ran, failed)
}

// measureLeaf runs one leaf benchmark with profiles and checks that its
// output holds a result line per count.
func (r *run) measureLeaf(l leaf) model.ManifestEntry {
	n := fmt.Sprintf("%04d", len(r.manifest)+1)
	e := model.ManifestEntry{
		Package:  l.pkg.rel,
		Name:     l.name,
		Output:   "raw/" + n + ".txt",
		Profiles: map[string]string{"cpu": "profiles/" + n + ".cpu.pprof", "mem": "profiles/" + n + ".mem.pprof"},
		Status:   model.EntryOK,
	}
	if r.opts.MutexProfile {
		e.Profiles["mutex"] = "profiles/" + n + ".mutex.pprof"
	}
	// With -test.v go test prints a result line whole once the benchmark
	// has run; without it a benchmark that writes to stdout splits the
	// line between the name and the numbers.
	args := []string{
		"-test.run", "^$",
		"-test.bench", leafPattern(l.name),
		"-test.benchmem",
		"-test.count", strconv.Itoa(r.opts.Count),
		"-test.benchtime", r.opts.Benchtime,
		"-test.timeout", r.opts.Timeout.String(),
		"-test.cpuprofile", filepath.Join(r.outAbs, filepath.FromSlash(e.Profiles["cpu"])),
		"-test.memprofile", filepath.Join(r.outAbs, filepath.FromSlash(e.Profiles["mem"])),
		"-test.v",
	}
	if r.opts.MutexProfile {
		args = append(args, "-test.mutexprofile", filepath.Join(r.outAbs, filepath.FromSlash(e.Profiles["mutex"])))
	}

	start := time.Now()
	var stdout bytes.Buffer
	stderr, err := r.writeTest(l.pkg, e.Output, &stdout, args...)
	e.DurationSec = time.Since(start).Seconds()

	if got := countResults(stdout.Bytes(), l.name, r.env.gomaxprocs); err != nil || got != r.opts.Count {
		e.Status = model.EntryFailed
		e.Error = failureLine(stdout.Bytes(), stderr, err)
		if e.Error == "" {
			e.Error = fmt.Sprintf("printed %d of %d result lines", got, r.opts.Count)
		}
	}
	for key, file := range e.Profiles {
		if fi, err := os.Stat(r.bundlePath(file)); err != nil || fi.Size() == 0 {
			delete(e.Profiles, key)
		}
	}
	return e
}

// writeTest runs a test binary with its standard output going to the bundle
// file out as well as to stdout.
func (r *run) writeTest(p *testPackage, out string, stdout *bytes.Buffer, args ...string) ([]byte, error) {
	f, err := os.Create(r.bundlePath(out))
	if err != nil {
		return nil, err
	}
	stderr, err := r.test(p, io.MultiWriter(f, stdout), args...)
	if cerr := f.Close(); err == nil && cerr != nil {
		return stderr, cerr
	}
	return stderr, err
}

// test runs the test binary of p in its package directory, kills it after
// the timeout of a call and logs what it writes to standard error. The
// binary's own -test.timeout does not cover benchmarks: go test enforces
// it from outside.
func (r *run) test(p *testPackage, stdout io.Writer, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.opts.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.bin, args...)
	cmd.Dir = p.Dir
	cmd.Env = append(os.Environ(), "GOMAXPROCS="+strconv.Itoa(r.env.gomaxprocs))
	cmd.Stdout = stdout
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = 5 * time.Second
	detach(cmd)
	err := cmd.Run()
	if ctx.Err() != nil {
		err = fmt.Errorf("%w after %s", errTimedOut, r.opts.Timeout)
	}
	r.log.printf(p.rel, "%s", stderr.String())
	return stderr.Bytes(), err
}

// captureSources copies every file a profile of the run names and every
// test file of a package with benchmarks into sources/.
func (r *run) captureSources() {
	if r.env.module == "" {
		return
	}
	r.log.printf("runner", "sources start")
	roots := sourceRoots{module: r.env.module, checkout: r.checkout, modCache: r.env.modCache, goroot: r.env.goroot}
	paths := map[string]bool{}
	for _, e := range r.manifest {
		for _, file := range e.Profiles {
			names, err := profileFiles(r.bundlePath(file))
			if err != nil {
				r.log.printf("runner", "read profile %s: %v", file, err)
			}
			for _, name := range names {
				paths[name] = true
			}
		}
	}
	for _, p := range r.pkgs {
		for _, name := range p.testFiles() {
			paths[p.ImportPath+"/"+name] = true
		}
	}
	dir := filepath.Join(r.opts.Out, "sources")
	copied := 0
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		ok, err := roots.copySource(path, dir)
		if err != nil {
			r.log.printf("runner", "capture %s: %v", path, err)
		}
		if ok {
			copied++
		}
	}
	r.log.printf("runner", "sources end: %d files of %d paths", copied, len(paths))
}

// finish sets the status of the run from the manifest.
func (r *run) finish(failure string) {
	expected, ok := r.expected, 0
	var firstErr string
	for _, e := range r.manifest {
		if e.Status == model.EntryOK {
			ok++
		} else if firstErr == "" {
			firstErr = e.Package + " " + e.Name + ": " + e.Error
		}
	}
	r.result.BenchmarksExpected = expected
	r.result.FinishedAt = time.Now().UTC()
	switch {
	case ok == expected && expected > 0:
		r.result.Status = model.StatusOK
	case ok == 0:
		r.result.Status = model.StatusFailed
	default:
		r.result.Status = model.StatusPartial
	}
	switch {
	case failure != "":
		r.result.Failure = failure
	case r.interrupted:
		r.result.Failure = fmt.Sprintf("interrupted after %d of %d benchmarks", ok, expected)
	case expected == 0:
		r.result.Failure = "no benchmarks found"
	case ok < expected:
		r.result.Failure = fmt.Sprintf("%d of %d benchmarks failed, first %s", expected-ok, expected, firstErr)
	}
	r.log.printf("runner", "end: %s, %d of %d benchmarks ok in %s", r.result.Status, ok, expected, since(r.startedAt))
}

func (r *run) bundlePath(file string) string {
	return filepath.Join(r.opts.Out, filepath.FromSlash(file))
}

func since(t time.Time) time.Duration {
	return time.Since(t).Round(100 * time.Millisecond)
}

func writeJSON(file string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(data, '\n'), 0o644)
}
