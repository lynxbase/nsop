package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// resultDir writes the files of a result directory, without result.json.
func resultDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestResults(t *testing.T) {
	const id = "20261205-jsonbench-lynxdb-1000m-fc37cc5e"
	for kind, st := range testStores(t) {
		t.Run(kind, func(t *testing.T) {
			stageRun(t, st, "r1", map[string]string{RunFile: `{"id":"r1"}`})
			tok0, err := st.Changes()
			if err != nil {
				t.Fatal(err)
			}
			// A failed write leaves files without result.json: not a result.
			put(t, st.b, resultKey(id, "files/stale.txt"), "stale")
			if ids, err := st.ResultIDs(); err != nil || len(ids) != 0 {
				t.Errorf("ResultIDs with an incomplete result = %q, %v", ids, err)
			}

			dir := resultDir(t, map[string]string{"log.txt": "log\n", "files/q2.explain.txt": "plan\n"})
			if err := st.AddResult(id, dir, []byte(`{"schema":1}`)); err != nil {
				t.Fatal(err)
			}
			if ids, err := st.ResultIDs(); err != nil || !slices.Equal(ids, []string{id}) {
				t.Errorf("ResultIDs = %q, %v", ids, err)
			}
			for rel, want := range map[string]string{ResultFile: `{"schema":1}`, "log.txt": "log\n", "files/q2.explain.txt": "plan\n"} {
				if b, err := st.ReadResultFile(id, rel); err != nil || string(b) != want {
					t.Errorf("%s = %q, %v", rel, b, err)
				}
			}
			if _, err := st.ReadResultFile(id, "files/stale.txt"); err == nil {
				t.Error("a file of the incomplete result survived")
			}
			if _, err := st.ReadResultFile(id, "../r1/run.json"); err == nil {
				t.Error("a path out of the result directory was read")
			}
			tok1, err := st.Changes()
			if err != nil || tok1 == tok0 {
				t.Errorf("Changes after a result = %q, %v; was %q", tok1, err, tok0)
			}
			if err := st.AddResult(id, dir, []byte(`{"schema":1,"x":1}`)); !errors.Is(err, ErrResultExists) {
				t.Errorf("second AddResult = %v, want ErrResultExists", err)
			}

			// A rewrite in place keeps result.json; the listed version
			// still changes, and files the new directory lacks go.
			before, err := st.SuiteResults()
			if err != nil {
				t.Fatal(err)
			}
			dir2 := resultDir(t, map[string]string{"log.txt": "log\n", DefinitionFile: "{}"})
			if diff, err := st.ResultDiff(id, dir2); err != nil || !slices.Equal(diff, []string{"files/q2.explain.txt", DefinitionFile}) {
				t.Errorf("ResultDiff = %q, %v", diff, err)
			}
			if err := st.RewriteResult(id, dir2, []byte(`{"schema":1}`)); err != nil {
				t.Fatal(err)
			}
			if diff, err := st.ResultDiff(id, dir2); err != nil || len(diff) != 0 {
				t.Errorf("ResultDiff after the rewrite = %q, %v", diff, err)
			}
			if _, err := st.ReadResultFile(id, "files/q2.explain.txt"); err == nil {
				t.Error("a file the rewritten result lacks survived")
			}
			after, err := st.SuiteResults()
			if err != nil || after[id].Version == before[id].Version {
				t.Errorf("version after a rewrite = %q, %v; was %q", after[id].Version, err, before[id].Version)
			}
			if tok, err := st.Changes(); err != nil || tok == tok1 {
				t.Errorf("Changes after a rewrite = %q, %v", tok, err)
			}

			if err := st.DeleteResult(id); err != nil {
				t.Fatal(err)
			}
			if ids, err := st.ResultIDs(); err != nil || len(ids) != 0 {
				t.Errorf("ResultIDs after DeleteResult = %q, %v", ids, err)
			}
			files, err := st.resultFiles(context.Background(), id)
			if err != nil || len(files) != 0 {
				t.Errorf("files left after DeleteResult: %v, %v", files, err)
			}
			// On disk a store without results has the token of a store
			// that never had suites; a bucket goes by changes.txt.
			if tok2, err := st.Changes(); kind == "dir" && (err != nil || tok2 != tok0) {
				t.Errorf("Changes after the last result went = %q, %v; want %q", tok2, err, tok0)
			}
		})
	}
}

func TestSyncResults(t *testing.T) {
	ctx := context.Background()
	stores := testStores(t)
	src, bucket := stores["dir"], stores["s3"]
	stageRun(t, src, "r1", map[string]string{RunFile: `{"id":"r1"}`})
	for _, id := range []string{"a-1", "b-2"} {
		dir := resultDir(t, map[string]string{"log.txt": "log " + id, "files/x.txt": "x"})
		if err := src.AddResult(id, dir, []byte(`{"id":"`+id+`"}`)); err != nil {
			t.Fatal(err)
		}
	}
	put(t, src.b, resultKey("c-3", "log.txt"), "incomplete")

	sync := func(from, to *Store, opt SyncOptions) SyncResult {
		t.Helper()
		opt.Concurrency = 4
		total, err := Sync(ctx, from, to, opt)
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	if got := sync(src, bucket, SyncOptions{Results: []string{"a-1"}}); got.Files != 3 {
		t.Errorf("sync of one result = %+v, want 3 files", got)
	}
	if ids, _ := bucket.RunIDs(); len(ids) != 0 {
		t.Errorf("sync of one result copied runs %q", ids)
	}
	// The run and result b-2 are copied, a-1 is skipped whole.
	if got := sync(src, bucket, SyncOptions{}); got.Files != 4 || got.Skipped != 3 {
		t.Errorf("sync = %+v, want 4 files, 3 skipped", got)
	}
	back, err := Open(ctx, filepath.Join(t.TempDir(), "back"))
	if err != nil {
		t.Fatal(err)
	}
	sync(bucket, back, SyncOptions{})
	if ids, err := back.ResultIDs(); err != nil || !slices.Equal(ids, []string{"a-1", "b-2"}) {
		t.Errorf("results after a round trip = %q, %v", ids, err)
	}
	if b, err := back.ReadResultFile("b-2", "log.txt"); err != nil || string(b) != "log b-2" {
		t.Errorf("log.txt after a round trip = %q, %v", b, err)
	}

	// A result rewritten in place reaches a target that has it complete,
	// suite.json also when its size stays.
	for _, def := range []string{`{"scoring":"a"}`, `{"scoring":"b"}`} {
		dir := resultDir(t, map[string]string{"log.txt": "log a-1", "files/x.txt": "x", DefinitionFile: def})
		if err := src.RewriteResult("a-1", dir, []byte(`{"id":"a-1"}`)); err != nil {
			t.Fatal(err)
		}
		if got := sync(src, bucket, SyncOptions{Results: []string{"a-1"}}); got.Files != 2 {
			t.Errorf("sync of a rewritten result = %+v, want suite.json and result.json", got)
		}
		if b, err := bucket.ReadResultFile("a-1", DefinitionFile); err != nil || string(b) != def {
			t.Errorf("suite.json after the sync = %q, %v; want %q", b, err, def)
		}
	}
}
