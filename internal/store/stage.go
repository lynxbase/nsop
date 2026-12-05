package store

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
)

// Stage is a run being written. Readers do not see it until Commit. On a
// backend that implements runStager the run is written aside and swapped in
// whole, so a run it replaces stays readable until then. On any other
// backend the files go to their final names and run.json is held back until
// Commit writes it last.
type Stage struct {
	s      *Store
	id     string
	w      stagedRun
	hasRun bool
	done   bool
	unlock func()
}

// Stage starts writing run id. Within one process, writers of the same run
// id wait for each other until Commit or Discard. On an object store an
// existing run of that id disappears at once, by the removal of its
// run.json, and Commit replaces it as a whole.
func (s *Store) Stage(id string) (*Stage, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	unlock := s.lockRun(id)
	w, err := s.stageRun(id)
	if err != nil {
		unlock()
		return nil, fmt.Errorf("stage run %s: %w", id, err)
	}
	return &Stage{s: s, id: id, w: w, unlock: unlock}, nil
}

func (s *Store) stageRun(id string) (stagedRun, error) {
	if rs, ok := s.b.(runStager); ok {
		return rs.stageRun(id)
	}
	if err := s.b.Delete(context.Background(), runKey(id, RunFile)); err != nil {
		return nil, err
	}
	return &objectRun{s: s, id: id, written: make(map[string]bool)}, nil
}

// WriteFile writes r to rel, a slash-separated path in the run directory.
func (st *Stage) WriteFile(rel string, r io.Reader) error {
	if err := checkRel(rel); err != nil {
		return fmt.Errorf("stage run %s: %w", st.id, err)
	}
	if err := st.w.put(context.Background(), rel, r); err != nil {
		return fmt.Errorf("stage run %s: %w", st.id, err)
	}
	if rel == RunFile {
		st.hasRun = true
	}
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

// Commit makes the staged run complete, replacing an existing run of that
// id as a whole.
func (st *Stage) Commit() error {
	if st.done {
		return fmt.Errorf("commit run %s: already committed or discarded", st.id)
	}
	if !st.hasRun {
		return fmt.Errorf("commit run %s: no %s written", st.id, RunFile)
	}
	if err := st.w.commit(context.Background()); err != nil {
		return fmt.Errorf("commit run %s: %w", st.id, err)
	}
	st.done = true
	st.unlock()
	return st.s.Changed("run " + st.id)
}

// Discard drops what the stage wrote unless Commit succeeded. On an object
// store that removes every file of the run, so a run it was replacing is
// gone with it; on a directory store the replaced run stays.
func (st *Stage) Discard() error {
	if st.done {
		return nil
	}
	st.done = true
	defer st.unlock()
	if err := st.w.discard(context.Background()); err != nil {
		return fmt.Errorf("discard run %s: %w", st.id, err)
	}
	return nil
}

// objectRun writes a run in place and holds run.json back until commit.
type objectRun struct {
	s       *Store
	id      string
	runJSON []byte
	written map[string]bool
}

func (o *objectRun) put(ctx context.Context, rel string, r io.Reader) error {
	if rel == RunFile {
		b, err := io.ReadAll(r)
		o.runJSON = b
		return err
	}
	if err := o.s.b.Put(ctx, runKey(o.id, rel), r); err != nil {
		return err
	}
	o.written[rel] = true
	return nil
}

// commit removes the files of a replaced run that were not written again,
// then writes run.json.
func (o *objectRun) commit(ctx context.Context) error {
	stale, err := o.s.runFiles(ctx, o.id)
	if err != nil {
		return err
	}
	for rel := range stale {
		if o.written[rel] {
			continue
		}
		if err := o.s.b.Delete(ctx, runKey(o.id, rel)); err != nil {
			return err
		}
	}
	return o.s.b.Put(ctx, runKey(o.id, RunFile), bytes.NewReader(o.runJSON))
}

func (o *objectRun) discard(ctx context.Context) error {
	files, err := o.s.runFiles(ctx, o.id)
	if err != nil {
		return err
	}
	for rel := range files {
		if err := o.s.b.Delete(ctx, runKey(o.id, rel)); err != nil {
			return err
		}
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
