package store

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// SuitesDir holds suite results, one directory per result id
// (docs/suites.md, "Store layout").
const SuitesDir = "suites"

// ResultFile is the file whose presence makes a suite result complete.
const ResultFile = "result.json"

// DefinitionFile is the suite as declared, in the directory of an own
// result: the file of a result most likely to be rewritten.
const DefinitionFile = "suite.json"

// ErrResultExists is returned by AddResult when the store has a complete
// result of that id.
var ErrResultExists = errors.New("result exists")

func resultKey(id, rel string) string { return SuitesDir + "/" + id + "/" + rel }

// SuiteResults returns the complete suite results by id, with what Stat says
// about their result.json, except that Version changes whenever any file
// of the result does: a result rewritten in place keeps its result.json.
// It is one listing of suites/: one request per thousand files on an
// object store.
func (s *Store) SuiteResults() (map[string]Info, error) {
	m := make(map[string]Info)
	files := make(map[string][]string)
	err := s.b.List(context.Background(), SuitesDir+"/", false, func(e Entry) error {
		id, rel, ok := strings.Cut(strings.TrimPrefix(e.Key, SuitesDir+"/"), "/")
		if !ok || CheckID(id) != nil {
			return nil
		}
		if rel == ResultFile {
			m[id] = e.Info
		}
		files[id] = append(files[id], rel+" "+e.Info.Version)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list suite results: %w", err)
	}
	for id, info := range m {
		slices.Sort(files[id])
		sum := sha256.Sum256([]byte(strings.Join(files[id], "\n")))
		info.Version = hex.EncodeToString(sum[:])
		m[id] = info
	}
	return m, nil
}

// ResultIDs returns the ids of the complete suite results in ascending
// order.
func (s *Store) ResultIDs() ([]string, error) {
	m, err := s.SuiteResults()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

// OpenResultFile opens a file of suite result id by its path in the result
// directory, such as "result.json" or "files/q2.explain.txt".
func (s *Store) OpenResultFile(id, rel string) (io.ReadCloser, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	if err := checkRel(rel); err != nil {
		return nil, fmt.Errorf("open file of result %s: %w", id, err)
	}
	r, err := s.b.Get(context.Background(), resultKey(id, rel))
	if err != nil {
		return nil, fmt.Errorf("open file of result %s: %w", id, err)
	}
	return r, nil
}

// ReadResultFile reads a file of suite result id.
func (s *Store) ReadResultFile(id, rel string) ([]byte, error) {
	r, err := s.OpenResultFile(id, rel)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// resultFiles lists every file of result id by its path in the result
// directory.
func (s *Store) resultFiles(ctx context.Context, id string) (map[string]Info, error) {
	files := make(map[string]Info)
	prefix := resultKey(id, "")
	err := s.b.List(ctx, prefix, false, func(e Entry) error {
		files[strings.TrimPrefix(e.Key, prefix)] = e.Info
		return nil
	})
	return files, err
}

// AddResult stores suite result id: every file of directory dir except
// result.json, then result, the content of result.json, last. A complete
// result of that id returns ErrResultExists. In a directory store the
// result is written aside and renamed into place; in a bucket the files of
// an incomplete result of that id, left by a failed write, are deleted
// first.
func (s *Store) AddResult(id, dir string, result []byte) error {
	return s.writeResult(id, dir, result, false)
}

// RewriteResult stores suite result id as AddResult does, over a complete
// result of that id: its files are replaced by those of dir, and files dir
// lacks are removed. In a bucket the old result.json is deleted first, so
// that the result is absent, not mixed, until the new one is written.
func (s *Store) RewriteResult(id, dir string, result []byte) error {
	return s.writeResult(id, dir, result, true)
}

func (s *Store) writeResult(id, dir string, result []byte, rewrite bool) error {
	if err := CheckID(id); err != nil {
		return err
	}
	ctx := context.Background()
	unlock := s.lockRun(SuitesDir + "/" + id)
	defer unlock()
	if _, err := s.b.Stat(ctx, resultKey(id, ResultFile)); err == nil && !rewrite {
		return fmt.Errorf("add result %s: %w", id, ErrResultExists)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("add result %s: %w", id, err)
	}
	rels, err := dirFiles(dir)
	if err != nil {
		return fmt.Errorf("add result %s: %w", id, err)
	}
	if d, ok := s.b.(*dirBackend); ok {
		err = d.addResult(id, dir, rels, result)
	} else {
		err = s.putResult(ctx, id, dir, rels, result)
	}
	if err != nil {
		return fmt.Errorf("add result %s: %w", id, err)
	}
	return s.Changed("result " + id)
}

// dirFiles lists the files of result directory dir but result.json, by
// slash-separated path.
func dirFiles(dir string) ([]string, error) {
	var rels []string
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if !e.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", p)
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); rel != ResultFile {
			if err := checkRel(rel); err != nil {
				return err
			}
			rels = append(rels, rel)
		}
		return nil
	})
	return rels, err
}

// ResultDiff returns, sorted, the files other than result.json that
// directory dir and the stored result id hold with different content, or
// only one of them holds.
func (s *Store) ResultDiff(id, dir string) ([]string, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	ctx := context.Background()
	stored, err := s.resultFiles(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("compare result %s: %w", id, err)
	}
	rels, err := dirFiles(dir)
	if err != nil {
		return nil, fmt.Errorf("compare result %s: %w", id, err)
	}
	var diff []string
	for _, rel := range rels {
		info, ok := stored[rel]
		delete(stored, rel)
		same := false
		if ok {
			if same, err = sameAsStored(ctx, s.b, resultKey(id, rel), info, filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
				return nil, fmt.Errorf("compare result %s: %w", id, err)
			}
		}
		if !same {
			diff = append(diff, rel)
		}
	}
	delete(stored, ResultFile)
	for rel := range stored {
		diff = append(diff, rel)
	}
	slices.Sort(diff)
	return diff, nil
}

// sameAsStored reports whether local file p has the content of object key
// of b, described by info.
func sameAsStored(ctx context.Context, b Backend, key string, info Info, p string) (bool, error) {
	fi, err := os.Stat(p)
	if err != nil || fi.Size() != info.Size {
		return false, err
	}
	f, err := os.Open(p)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	sm, err := contentMD5(ctx, b, key, info)
	return hex.EncodeToString(h.Sum(nil)) == sm, err
}

func (s *Store) putResult(ctx context.Context, id, dir string, rels []string, result []byte) error {
	stale, err := s.resultFiles(ctx, id)
	if err != nil {
		return err
	}
	if _, ok := stale[ResultFile]; ok {
		if err := s.b.Delete(ctx, resultKey(id, ResultFile)); err != nil {
			return err
		}
		delete(stale, ResultFile)
	}
	for rel := range stale {
		if err := s.b.Delete(ctx, resultKey(id, rel)); err != nil {
			return err
		}
	}
	for _, rel := range rels {
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		err = s.b.Put(ctx, resultKey(id, rel), f)
		f.Close()
		if err != nil {
			return err
		}
	}
	return s.b.Put(ctx, resultKey(id, ResultFile), bytes.NewReader(result))
}

// addResult writes the result in a directory beside suites/<id> whose dot
// name keeps it out of listings, then renames it into place, replacing an
// incomplete result of that id.
func (d *dirBackend) addResult(id, dir string, rels []string, result []byte) error {
	suites := filepath.Join(d.dir, SuitesDir)
	if err := os.MkdirAll(suites, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(suites, ".stage-"+id+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, rel := range rels {
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		err = writeFile(stage, rel, f)
		f.Close()
		if err != nil {
			return err
		}
	}
	if err := writeFile(stage, ResultFile, bytes.NewReader(result)); err != nil {
		return err
	}
	dst := filepath.Join(suites, id)
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(stage, dst)
}

// DeleteResult removes suite result id: its result.json first, so that the
// result is gone at once, then its other files.
func (s *Store) DeleteResult(id string) error {
	if err := CheckID(id); err != nil {
		return err
	}
	ctx := context.Background()
	unlock := s.lockRun(SuitesDir + "/" + id)
	defer unlock()
	if err := s.b.Delete(ctx, resultKey(id, ResultFile)); err != nil {
		return fmt.Errorf("delete result %s: %w", id, err)
	}
	files, err := s.resultFiles(ctx, id)
	if err != nil {
		return fmt.Errorf("delete result %s: %w", id, err)
	}
	for rel := range files {
		if err := s.b.Delete(ctx, resultKey(id, rel)); err != nil {
			return fmt.Errorf("delete result %s: %w", id, err)
		}
	}
	return s.Changed("delete result " + id)
}

// resultsToken adds the complete results to a change token: their ids,
// and on disk the version of each result.json. A store without results
// adds nothing, so its token is the one it had before suites existed.
func (s *Store) resultsToken(w io.Writer) error {
	m, err := s.SuiteResults()
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		v := ""
		if !s.remote {
			v = m[id].Version
		}
		fmt.Fprintf(w, "result %s %s\n", path.Join(SuitesDir, id), v)
	}
	return nil
}
