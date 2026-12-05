package store

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
)

// Stage is a run being written. Its files go to their final names, but
// run.json is held back until Commit writes it last, so readers treat the
// run as absent until then.
type Stage struct {
	s       *Store
	id      string
	runJSON []byte
	written map[string]bool
	done    bool
	unlock  func()
}

// Stage starts writing run id. An existing run of that id disappears from
// the store at once, by the removal of its run.json, and Commit replaces it
// as a whole. Within one process, writers of the same run id wait for each
// other until Commit or Discard.
func (s *Store) Stage(id string) (*Stage, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	unlock := s.lockRun(id)
	if err := s.b.Delete(context.Background(), runKey(id, RunFile)); err != nil {
		unlock()
		return nil, fmt.Errorf("stage run %s: %w", id, err)
	}
	return &Stage{s: s, id: id, written: make(map[string]bool), unlock: unlock}, nil
}

// WriteFile writes r to rel, a slash-separated path in the run directory.
func (st *Stage) WriteFile(rel string, r io.Reader) error {
	if err := checkRel(rel); err != nil {
		return fmt.Errorf("stage run %s: %w", st.id, err)
	}
	if rel == RunFile {
		b, err := io.ReadAll(r)
		if err != nil {
			return fmt.Errorf("stage run %s: %w", st.id, err)
		}
		st.runJSON = b
		return nil
	}
	if err := st.s.b.Put(context.Background(), runKey(st.id, rel), r); err != nil {
		return fmt.Errorf("stage run %s: %w", st.id, err)
	}
	st.written[rel] = true
	return nil
}

// WriteJSON writes v encoded as JSON to rel.
func (st *Stage) WriteJSON(rel string, v any) error {
	b, err := marshal(v)
	if err != nil {
		return fmt.Errorf("stage run %s: %s: %w", st.id, rel, err)
	}
	return st.WriteFile(rel, bytes.NewReader(b))
}

// Commit removes the files of a replaced run that this stage did not
// write, then writes run.json, which makes the run complete.
func (st *Stage) Commit() error {
	if st.done {
		return fmt.Errorf("commit run %s: already committed or discarded", st.id)
	}
	if st.runJSON == nil {
		return fmt.Errorf("commit run %s: no %s written", st.id, RunFile)
	}
	ctx := context.Background()
	stale, err := st.s.runFiles(ctx, st.id)
	if err != nil {
		return fmt.Errorf("commit run %s: %w", st.id, err)
	}
	for rel := range stale {
		if st.written[rel] {
			continue
		}
		if err := st.s.b.Delete(ctx, runKey(st.id, rel)); err != nil {
			return fmt.Errorf("commit run %s: %w", st.id, err)
		}
	}
	if err := st.s.b.Put(ctx, runKey(st.id, RunFile), bytes.NewReader(st.runJSON)); err != nil {
		return fmt.Errorf("commit run %s: %w", st.id, err)
	}
	st.done = true
	st.unlock()
	return st.s.Changed("run " + st.id)
}

// Discard removes every file of the run unless Commit succeeded. A run it
// was replacing is gone with it.
func (st *Stage) Discard() error {
	if st.done {
		return nil
	}
	st.done = true
	defer st.unlock()
	ctx := context.Background()
	files, err := st.s.runFiles(ctx, st.id)
	if err == nil {
		for rel := range files {
			if err = st.s.b.Delete(ctx, runKey(st.id, rel)); err != nil {
				break
			}
		}
	}
	if err != nil {
		return fmt.Errorf("discard run %s: %w", st.id, err)
	}
	return nil
}

// runFiles lists every file of run id by its path in the run directory.
func (s *Store) runFiles(ctx context.Context, id string) (map[string]Info, error) {
	files := make(map[string]Info)
	prefix := runKey(id, "")
	err := s.b.List(ctx, prefix, false, func(e Entry) error {
		files[strings.TrimPrefix(e.Key, prefix)] = e.Info
		return nil
	})
	return files, err
}
