package suiterun

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/release"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
)

const declaration = `schema: 1
system: { key: toy, name: Toy, language: SQL }
suites:
  - key: events
    title: Events
    dataset: generated
    dir: bench
    command: [./run.sh]
    scales: [{ key: 1k, rows: 1000 }]
    queries: [{ key: q1, title: One }, { key: q2, title: Two }, { key: q3, title: Three }]
`

// The harness does what MODE says; it writes result.json after each query.
const harness = `#!/bin/sh
if [ "$MODE" = refuse ]; then echo "no dataset for $NSOP_SCALE" >&2; exit 2; fi
if [ "$MODE" = binary ]; then echo "binary ${NSOP_BINARY:-unset}" >&2; exit 2; fi
echo '{"suite": "other", "queries": [{"key": "q1", "cold": [0.5], "hot": [0.25]}]}' > "$NSOP_OUT/r"
mv "$NSOP_OUT/r" "$NSOP_OUT/result.json"
case "$MODE" in
hang) sleep 30 ;;
loud) awk 'BEGIN { s = sprintf("%60000s", ""); gsub(/ /, "x", s); for (i = 0; i < 200; i++) print i, s; print "last line" }'
  head -c 1000000 /dev/zero | tr '\0' y >&2 ;;
link) mkdir -p "$NSOP_OUT/files"; echo plan > "$NSOP_OUT/files/q1.explain.txt"; ln -s /etc/hosts "$NSOP_OUT/files/hosts" ;;
fail) echo "q2: out of memory" >&2; exit 1 ;;
invalid) echo '{"queries": [{"key": "q1", "cold": "fast"}]}' > "$NSOP_OUT/result.json"; exit 0 ;;
negative) echo '{"load": {"rows": -5}, "queries": [{"key": "q1", "cold": [0.5]}]}' > "$NSOP_OUT/result.json"; exit 0 ;;
esac
echo '{"queries": [{"key": "q1", "cold": [0.5]}, {"key": "q2", "cold": [0.1]}]}' > "$NSOP_OUT/result.json"
`

func toyRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"nsop.yaml": declaration, "bench/run.sh": harness, "bench/queries/toy.sql": "SELECT 1;\nSELECT 2;\nSELECT 3;\n"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "toy"}, {"tag", "v1.0.0"}} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestRun(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := toyRepo(t)
	for _, c := range []struct {
		mode      string
		interrupt bool
		status    suite.Status
		failure   string
		errors    []string // the error of each query
	}{
		{mode: "ok", status: suite.StatusPartial, failure: "1 of 3 queries not run", errors: []string{"", "", "not run"}},
		{mode: "fail", status: suite.StatusPartial, failure: "q2: out of memory", errors: []string{"", "not run", "not run"}},
		{mode: "hang", status: suite.StatusPartial, failure: "stopped after 1s", errors: []string{"", "not run", "not run"}},
		{mode: "hang", interrupt: true, status: suite.StatusPartial, failure: "interrupted", errors: []string{"", "not run", "not run"}},
		{mode: "invalid", status: suite.StatusFailed, failure: "invalid result.json: queries[0].cold: is a JSON string, want a list"},
		{mode: "negative", status: suite.StatusFailed, failure: "invalid result.json: load.rows: is negative"},
	} {
		t.Setenv("MODE", c.mode)
		ctx, cancel := context.WithCancel(context.Background())
		work, timeout := t.TempDir(), time.Second
		if c.interrupt {
			// Interrupt once the harness has measured q1.
			timeout = time.Minute
			go func() {
				for ctx.Err() == nil {
					if _, err := os.Stat(filepath.Join(work, "out", "result.json")); err == nil {
						cancel()
					}
					time.Sleep(20 * time.Millisecond)
				}
			}()
		}
		out := filepath.Join(t.TempDir(), "result")
		start := time.Now()
		res, err := Run(ctx, Options{Repo: repo, Ref: "v1.0.0", Suite: "events", Scale: "1k", Out: out, Workdir: work,
			Timeout: timeout, Grace: 500 * time.Millisecond, ReleaseTag: regexp.MustCompile(release.DefaultTagPattern)})
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", c.mode, err)
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s: took %s; the sleep the harness started was not stopped", c.mode, took)
		}
		var errs []string
		for _, q := range res.Queries {
			errs = append(errs, q.Error)
		}
		if res.Status != c.status || !strings.HasPrefix(res.Failure, c.failure) || strings.Join(errs, ",") != strings.Join(c.errors, ",") {
			t.Errorf("%s: %s %q, query errors %q; want %s %q, %q", c.mode, res.Status, res.Failure, errs, c.status, c.failure, c.errors)
		}
		// What nsop knows replaces what the harness wrote, and the stored
		// result is the one returned.
		if res.Suite != "events" || res.Repository == "" || res.Revision.Version != "1.0.0" {
			t.Errorf("%s: suite %q, repository %q, revision %+v", c.mode, res.Suite, res.Repository, res.Revision)
		}
		b, err := os.ReadFile(filepath.Join(out, "result.json"))
		if err != nil {
			t.Fatal(err)
		}
		if stored, err := suite.ParseResult(b); err != nil || stored.Status != res.Status {
			t.Errorf("%s: stored result: %v", c.mode, err)
		}
		for _, name := range []string{"suite.json", "log.txt"} {
			if _, err := os.Stat(filepath.Join(out, name)); err != nil {
				t.Errorf("%s: %v", c.mode, err)
			}
		}
		// What the harness measured stays in the failed result, in the store
		// too.
		if c.status == suite.StatusFailed {
			harness, _ := os.ReadFile(filepath.Join(work, "out", "result.json"))
			kept, err := os.ReadFile(filepath.Join(out, "files", "harness-result.json"))
			if err != nil || !bytes.Equal(kept, harness) || !strings.HasSuffix(res.Failure, "; the harness's result.json is kept as files/harness-result.json") {
				t.Errorf("%s: kept %q, %v, failure %q; want the harness's %q", c.mode, kept, err, res.Failure, harness)
			}
			st, err := store.Open(context.Background(), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			a, err := suite.Add(st, out, false)
			if err != nil {
				t.Fatalf("%s: store the failed result: %v", c.mode, err)
			}
			if b, err := st.ReadResultFile(a.ID, "files/harness-result.json"); err != nil || !bytes.Equal(b, harness) {
				t.Errorf("%s: stored %q, %v", c.mode, b, err)
			}
		}
	}

	t.Setenv("MODE", "refuse")
	_, err := Run(context.Background(), Options{Repo: repo, Ref: "main", Suite: "events", Scale: "1k", Out: filepath.Join(t.TempDir(), "result")})
	var refused *RefusedError
	if !errors.As(err, &refused) || refused.Reason != "no dataset for 1k" {
		t.Errorf("refusing harness: %v", err)
	}
	_, err = Run(context.Background(), Options{Repo: repo, Ref: "main", Suite: "events", Scale: "1m", Out: filepath.Join(t.TempDir(), "result")})
	if err == nil || !strings.Contains(err.Error(), `declares no scale "1m"; it declares 1k`) {
		t.Errorf("unknown scale: %v", err)
	}
}

// TestInvalidBeforeHarness runs a repository whose origin is a path of one
// element, which names no repository a result can record.
func TestInvalidBeforeHarness(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := toyRepo(t)
	if out, err := exec.Command("git", "-C", repo, "remote", "add", "origin", "/repo").CombinedOutput(); err != nil {
		t.Fatalf("git remote add: %v\n%s", err, out)
	}
	t.Setenv("MODE", "ok")
	work, out := t.TempDir(), filepath.Join(t.TempDir(), "result")
	_, err := Run(context.Background(), Options{Repo: repo, Ref: "main", Suite: "events", Scale: "1k", Out: out, Workdir: work})
	if want := `the repository's slug "repo", from the origin /repo, is not one such as lynxbase/lynxdb, which a suite result needs; give --github owner/name`; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
	if _, err := os.Stat(filepath.Join(work, "out", "result.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the harness ran: %v", err)
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the result directory was written: %v", err)
	}
}

// TestHarnessEnvironment runs the harness without --binary in an
// environment that has NSOP_BINARY.
func TestHarnessEnvironment(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := toyRepo(t)
	t.Setenv("MODE", "binary")
	t.Setenv("NSOP_BINARY", "/usr/local/bin/toy")
	_, err := Run(context.Background(), Options{Repo: repo, Ref: "main", Suite: "events", Scale: "1k", Out: filepath.Join(t.TempDir(), "result")})
	var refused *RefusedError
	if !errors.As(err, &refused) || refused.Reason != "binary unset" {
		t.Errorf("the harness saw %v, want NSOP_BINARY unset", err)
	}
}

// TestBranch checks the branch a result records: the branch --ref names,
// main for a tag or a commit, and the given branch whatever the ref.
func TestBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := toyRepo(t)
	if out, err := exec.Command("git", "-C", repo, "branch", "perf/in-subquery").CombinedOutput(); err != nil {
		t.Fatalf("git branch: %v\n%s", err, out)
	}
	t.Setenv("MODE", "ok")
	for _, c := range []struct{ ref, branch, want string }{
		{"perf/in-subquery", "", "perf/in-subquery"},
		{"v1.0.0", "", "main"},
		{"perf/in-subquery", "release-1", "release-1"},
	} {
		res, err := Run(context.Background(), Options{Repo: repo, Ref: c.ref, Branch: c.branch, Suite: "events", Scale: "1k", Out: filepath.Join(t.TempDir(), "result")})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Revision.Branch; got != c.want {
			t.Errorf("--ref %s --branch %q: branch %q, want %q", c.ref, c.branch, got, c.want)
		}
	}
}

// TestHarnessLink runs a harness that leaves a symbolic link in files/.
func TestHarnessLink(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := toyRepo(t)
	t.Setenv("MODE", "link")
	out := filepath.Join(t.TempDir(), "result")
	if _, err := Run(context.Background(), Options{Repo: repo, Ref: "main", Suite: "events", Scale: "1k", Out: out}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(out, "files", "hosts")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("files/hosts in the result directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "files", "q1.explain.txt")); err != nil {
		t.Error(err)
	}
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := suite.Add(st, out, false); err != nil {
		t.Errorf("store the result: %v", err)
	}
}

// TestHarnessOutputBounds runs a harness that writes 12 MB of lines and a
// line of 1 MB without a newline.
func TestHarnessOutputBounds(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := toyRepo(t)
	t.Setenv("MODE", "loud")
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = devnull
	t.Cleanup(func() { os.Stderr = stderr; devnull.Close() })
	out := filepath.Join(t.TempDir(), "result")
	if _, err := Run(context.Background(), Options{Repo: repo, Ref: "main", Suite: "events", Scale: "1k", Out: out}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	const limit = 8<<20 + 64<<10
	log := string(b)
	if len(b) > limit || !strings.Contains(log, "harness 0 xxx") || !strings.Contains(log, "harness last line") ||
		!strings.Contains(log, "of the harness's output left out") || !strings.Contains(log, "harness yyy") {
		t.Errorf("log.txt of %d bytes, want the head, a line on what was left out and the tail within %d bytes", len(b), limit)
	}
	for line := range strings.Lines(log) {
		if len(line) > maxLineBytes+linePrefix {
			t.Errorf("a line of %d bytes in log.txt, want lines cut after %d", len(line), maxLineBytes)
			break
		}
	}
}
