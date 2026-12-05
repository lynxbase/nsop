package store

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

// fakeS3 starts an in-process S3 server with bucket "nsop" and points the
// AWS environment at throwaway credentials, so that no file or variable of
// the machine is used. It returns the endpoint URL.
func fakeS3(t *testing.T) string {
	t.Helper()
	backend := s3mem.New()
	if err := backend.CreateBucket("nsop"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(srv.Close)
	none := filepath.Join(t.TempDir(), "none")
	for k, v := range map[string]string{
		"AWS_ACCESS_KEY_ID": "test", "AWS_SECRET_ACCESS_KEY": "test", "AWS_SESSION_TOKEN": "",
		"AWS_CONFIG_FILE": none, "AWS_SHARED_CREDENTIALS_FILE": none, "AWS_PROFILE": "",
		"AWS_REGION": "", "AWS_DEFAULT_REGION": "", "AWS_ENDPOINT_URL": "", "AWS_ENDPOINT_URL_S3": "",
	} {
		t.Setenv(k, v)
	}
	return srv.URL
}

// testStores returns an empty store of each kind: a directory, and a
// prefix of a bucket on an in-process S3 server reached without a region,
// which also checks the defaults for a custom endpoint.
func testStores(t *testing.T) map[string]*Store {
	t.Helper()
	ctx := context.Background()
	dir, err := Open(ctx, filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	bucket, err := Open(ctx, "s3://nsop/some/prefix?endpoint="+fakeS3(t))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]*Store{"dir": dir, "s3": bucket}
}

func put(t *testing.T, b Backend, key, content string) {
	t.Helper()
	if err := b.Put(context.Background(), key, strings.NewReader(content)); err != nil {
		t.Fatal(err)
	}
}

func list(t *testing.T, b Backend, prefix string, delimited bool) []string {
	t.Helper()
	var keys []string
	err := b.List(context.Background(), prefix, delimited, func(e Entry) error {
		if e.Dir != strings.HasSuffix(e.Key, "/") {
			t.Errorf("entry %q has Dir %v", e.Key, e.Dir)
		}
		keys = append(keys, e.Key)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(keys)
	return keys
}

func TestBackend(t *testing.T) {
	ctx := context.Background()
	for kind, st := range testStores(t) {
		t.Run(kind, func(t *testing.T) {
			b := st.b
			put(t, b, "runs/a/run.json", "{}")
			put(t, b, "runs/a/raw/0001.txt", "BenchmarkX 1 1 ns/op\n")
			put(t, b, "runs/b/run.json", "{}")
			put(t, b, "blobs/ab/abc", "package a\n")

			r, err := b.Get(ctx, "runs/a/raw/0001.txt")
			if err != nil {
				t.Fatal(err)
			}
			got, _ := io.ReadAll(r)
			r.Close()
			if string(got) != "BenchmarkX 1 1 ns/op\n" {
				t.Errorf("Get = %q", got)
			}
			for _, key := range []string{"runs/a/missing.txt", "runs/a/raw", "runs/c/run.json"} {
				if _, err := b.Get(ctx, key); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("Get %s: %v, want ErrNotExist", key, err)
				}
				if _, err := b.Stat(ctx, key); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("Stat %s: %v, want ErrNotExist", key, err)
				}
			}

			want := [][]string{
				{"runs/a/", "runs/b/"},
				{"runs/a/raw/", "runs/a/run.json"},
				{"runs/a/raw/0001.txt", "runs/a/run.json"},
				{"blobs/", "runs/"},
			}
			got2 := [][]string{list(t, b, "runs/", true), list(t, b, "runs/a/", true), list(t, b, "runs/a/", false), list(t, b, "", true)}
			for i := range want {
				if !slices.Equal(got2[i], want[i]) {
					t.Errorf("listing %d = %q, want %q", i, got2[i], want[i])
				}
			}
			if keys := list(t, b, "runs/nothing/", false); len(keys) != 0 {
				t.Errorf("listing of a missing prefix = %q", keys)
			}

			before, err := b.Stat(ctx, "runs/a/run.json")
			if err != nil {
				t.Fatal(err)
			}
			put(t, b, "runs/a/run.json", `{"id":"a"}`)
			after, err := b.Stat(ctx, "runs/a/run.json")
			if err != nil {
				t.Fatal(err)
			}
			if after.Size != 10 || after.Version == before.Version {
				t.Errorf("Stat after overwrite = %+v, before %+v", after, before)
			}
			sum := md5.Sum([]byte(`{"id":"a"}`))
			if after.MD5 != "" && after.MD5 != hex.EncodeToString(sum[:]) {
				t.Errorf("MD5 = %s, want %x", after.MD5, sum)
			}

			for _, key := range []string{"runs/a/raw/0001.txt", "runs/a/raw/0001.txt"} {
				if err := b.Delete(ctx, key); err != nil {
					t.Errorf("Delete %s: %v", key, err)
				}
			}
			if keys := list(t, b, "runs/a/", true); !slices.Equal(keys, []string{"runs/a/run.json"}) {
				t.Errorf("after Delete: %q", keys)
			}
		})
	}
}

// stageRun writes run id with files through a Stage and commits it.
func stageRun(t *testing.T, st *Store, id string, files map[string]string) {
	t.Helper()
	s, err := st.Stage(id)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Discard()
	for rel, content := range files {
		if err := s.WriteFile(rel, strings.NewReader(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestStageCompleteness(t *testing.T) {
	const id = "20261205T174702Z-e394d3a"
	for kind, st := range testStores(t) {
		t.Run(kind, func(t *testing.T) {
			tok0, err := st.Changes()
			if err != nil {
				t.Fatal(err)
			}
			s, err := st.Stage(id)
			if err != nil {
				t.Fatal(err)
			}
			for _, rel := range []string{RunFile, "raw/0001.txt", "raw/0002.txt", LogFile} {
				if err := s.WriteFile(rel, strings.NewReader(rel)); err != nil {
					t.Fatal(err)
				}
			}
			if rs, err := st.RunState(id); err != nil || rs.Complete {
				t.Errorf("staged run: %+v, %v; want not complete", rs, err)
			}
			if _, err := st.Run(id); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Run of a staged run: %v, want ErrNotExist", err)
			}
			if err := s.Commit(); err != nil {
				t.Fatal(err)
			}
			rs, err := st.RunState(id)
			if err != nil || !rs.Complete || !rs.HasLog {
				t.Errorf("committed run: %+v, %v; want complete with log", rs, err)
			}
			tok1, err := st.Changes()
			if err != nil || tok1 == tok0 {
				t.Errorf("Changes after commit = %q, %v; was %q", tok1, err, tok0)
			}

			// A replacement hides the run until it commits and leaves none
			// of the old files.
			s, err = st.Stage(id)
			if err != nil {
				t.Fatal(err)
			}
			if rs, _ := st.RunState(id); rs.Complete {
				t.Error("run is complete while it is being replaced")
			}
			s.WriteFile(RunFile, strings.NewReader("new"))
			s.WriteFile("raw/0001.txt", strings.NewReader("new"))
			if err := s.Commit(); err != nil {
				t.Fatal(err)
			}
			if keys := list(t, st.b, runKey(id, ""), false); !slices.Equal(keys, []string{runKey(id, "raw/0001.txt"), runKey(id, RunFile)}) {
				t.Errorf("replaced run holds %q", keys)
			}

			// A failed write leaves nothing behind.
			s, _ = st.Stage("other")
			s.WriteFile("raw/0001.txt", strings.NewReader("x"))
			if err := s.Discard(); err != nil {
				t.Fatal(err)
			}
			if ids, _ := st.RunIDs(); !slices.Equal(ids, []string{id}) {
				t.Errorf("RunIDs after a discarded stage = %q", ids)
			}
		})
	}
}

// A bucket filled by another tool has no changes.txt; its token is the
// list of runs.
func TestChangesWithoutChangesFile(t *testing.T) {
	st := testStores(t)["s3"]
	put(t, st.b, "runs/a/run.json", "{}")
	tok0, err := st.Changes()
	if err != nil {
		t.Fatal(err)
	}
	put(t, st.b, "runs/b/benchmarks.json", "{}")
	tok1, err := st.Changes()
	if err != nil || tok1 == tok0 {
		t.Errorf("Changes after a new run = %q, %v; was %q", tok1, err, tok0)
	}
}

func TestParseS3Location(t *testing.T) {
	l, err := parseS3Location("s3://bucket/a/b/?endpoint=https://s3.example.com&region=auto&path_style=false&profile=ci")
	if err != nil {
		t.Fatal(err)
	}
	if l.bucket != "bucket" || l.prefix != "a/b/" || l.endpoint != "https://s3.example.com" || l.region != "auto" ||
		l.profile != "ci" || l.pathStyle == nil || *l.pathStyle {
		t.Errorf("parsed %+v", l)
	}
	if l, err := parseS3Location("s3://bucket"); err != nil || l.prefix != "" || l.pathStyle != nil {
		t.Errorf("s3://bucket: %+v, %v", l, err)
	}
	for _, bad := range []string{
		"s3:///prefix",
		"s3://key:secret@bucket/prefix",
		"s3://bucket?secret=x",
		"s3://bucket?endpoint=s3.example.com",
		"s3://bucket?path_style=maybe",
		"s3://bucket?region=a&region=b",
	} {
		if _, err := parseS3Location(bad); err == nil {
			t.Errorf("%s: no error", bad)
		} else if strings.Contains(err.Error(), "secret") && !strings.Contains(bad, "?secret") {
			t.Errorf("%s: error shows the secret: %v", bad, err)
		}
	}
}
