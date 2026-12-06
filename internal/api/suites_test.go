package api

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exampleResult is the result directory of docs/suites/examples whose ID is
// 20261205-jsonbench-lynxdb-1000m-fc37cc5e.
const exampleResult = "../../docs/suites/examples/results/lynxdb-26.12.2.9"

// resultArchive packs the files of the example result under top, a
// directory name or "", with the contents of replace instead of its own.
func resultArchive(t *testing.T, top string, replace map[string]string) []byte {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(exampleResult, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(exampleResult, p)
		b, err := os.ReadFile(p)
		files[filepath.ToSlash(filepath.Join(top, rel))] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range replace {
		files[filepath.ToSlash(filepath.Join(top, name))] = content
	}
	return bundleArchive(t, files)
}

// resultWith is the example's result.json with old replaced by new.
func resultWith(t *testing.T, old, new string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(exampleResult, "result.json"))
	if err != nil || !bytes.Contains(b, []byte(old)) {
		t.Fatalf("result.json without %s: %v", old, err)
	}
	return map[string]string{"result.json": strings.Replace(string(b), old, new, 1)}
}

func TestUploadResult(t *testing.T) {
	srv := newTestServer(t, "secret")
	for _, c := range []struct {
		name   string
		body   []byte
		status int
		want   string
	}{
		{"in a directory", resultArchive(t, "lynxdb", nil), http.StatusCreated, `{"id":"20261205-jsonbench-lynxdb-1000m-fc37cc5e","stored":true}`},
		{"no result.json", bundleArchive(t, map[string]string{"log.txt": "x"}), http.StatusBadRequest, "no result.json"},
		{"invalid result", resultArchive(t, "", resultWith(t, `"status": "ok"`, `"status": "done"`)),
			http.StatusBadRequest, `status: \"done\" is not ok, partial or failed`},
		{"a file it does not name", resultArchive(t, "", map[string]string{"notes.md": "x"}),
			http.StatusBadRequest, "notes.md: is not a file of a result directory"},
	} {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+Prefix+"/suites/results", bytes.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer secret")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.status || !strings.Contains(string(b), c.want) {
			t.Errorf("%s: %d %s, want %d with %s", c.name, resp.StatusCode, b, c.status, c.want)
		}
	}
}
