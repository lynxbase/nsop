package catalog

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lynxbase/nsop/internal/store"
)

// The catalog serves the newest complete runs by start time and reads no
// older run.
func TestNewestRuns(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	// write adds a run started n hours after day0, named as the runner
	// names it unless id is given, complete when runJSON is not empty.
	write := func(n int, id, runJSON string) string {
		t.Helper()
		started := day0.Add(time.Duration(n) * time.Hour)
		if id == "" {
			id = started.Format(runIDTime) + fmt.Sprintf("-%07d", n)
		}
		files := map[string]string{"log.txt": "2026-01-01T00:00:00Z runner start\n"}
		if runJSON != "" {
			files["run.json"] = fmt.Sprintf(runJSON, id, strings.Repeat(fmt.Sprint(n%10), 40), started.Format(time.RFC3339))
		}
		for name, content := range files {
			p := filepath.Join(dir, "runs", id, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	const complete = `{"schema":1,"id":%q,"kind":"commit","commit":%q,"status":"failed","startedAt":%q}`
	unfinished := write(-1, "", "")
	broken := write(0, "", "not json")
	r1 := write(1, "", complete)
	r2 := write(2, "", complete)
	r3 := write(3, "", complete)
	// A run named otherwise is ordered by the start in its run.json.
	named := write(4, "named", complete)
	r5 := write(5, "", complete)
	writing := write(6, "", "")

	var logs logBuffer
	cat, err := newCatalog(st, slog.New(slog.NewTextHandler(&logs, nil)), 0, 3)
	if err != nil {
		t.Fatal(err)
	}
	check := func(c *Catalog, runs, pending string) {
		t.Helper()
		snap, err := c.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(snap.Runs()); got != runs {
			t.Errorf("runs %s, want %s", got, runs)
		}
		if got := strings.Join(c.pending, " "); got != pending {
			t.Errorf("incomplete runs %s, want %s", got, pending)
		}
		for _, id := range []string{unfinished, broken, r1, r2, r3, named, r5} {
			if r := snap.Resolve(id); (r != nil) != strings.Contains(runs, id) {
				t.Errorf("Resolve(%s) = %v, served: %v", id, r, strings.Contains(runs, id))
			}
		}
	}
	check(cat, strings.Join([]string{r5, named, r3}, " "), writing)
	if strings.Contains(logs.String(), "skip run") {
		t.Errorf("a run older than the served runs was read:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "msg=\"store holds more runs than are served\" stored=8 served=3") {
		t.Errorf("no line names the runs stored and served:\n%s", logs.String())
	}

	// A newer run pushes the oldest served run out.
	r7 := write(7, "", complete)
	if _, err := cat.Reload(); err != nil {
		t.Fatal(err)
	}
	check(cat, strings.Join([]string{r7, r5, named}, " "), writing)

	// A store with fewer runs than the limit is served whole.
	logs.Reset()
	all, err := newCatalog(st, slog.New(slog.NewTextHandler(&logs, nil)), 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	check(all, strings.Join([]string{r7, r5, named, r3, r2, r1}, " "), strings.Join([]string{writing, unfinished}, " "))
	if strings.Contains(logs.String(), "more runs than are served") {
		t.Errorf("a store served whole logs that it is not:\n%s", logs.String())
	}
}

// logBuffer holds the log lines of a catalog, which it also writes from the
// goroutine that warms it.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func (l *logBuffer) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b.Reset()
}
