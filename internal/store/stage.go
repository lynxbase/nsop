package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Stage is a run directory being written. It lives under a name that
// listing skips until Commit moves it into place, so readers never see a
// half-written run.
type Stage struct {
	s   *Store
	id  string
	dir string
}

// Stage starts writing run id.
func (s *Store) Stage(id string) (*Stage, error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(s.runsDir(), ".stage-"+id+"-")
	if err != nil {
		return nil, fmt.Errorf("stage run %s: %w", id, err)
	}
	return &Stage{s: s, id: id, dir: dir}, nil
}

// WriteFile writes r to rel, a slash-separated path in the run directory.
func (st *Stage) WriteFile(rel string, r io.Reader) error {
	if err := writeFile(st.dir, rel, r); err != nil {
		return fmt.Errorf("stage run %s: %w", st.id, err)
	}
	return nil
}

// WriteJSON writes v encoded as JSON to rel.
func (st *Stage) WriteJSON(rel string, v any) error {
	if err := writeJSON(st.dir, rel, v); err != nil {
		return fmt.Errorf("stage run %s: %w", st.id, err)
	}
	return nil
}

// Open opens a file written to the stage. Paths that leave the run
// directory are refused.
func (st *Stage) Open(rel string) (*os.File, error) {
	return os.OpenInRoot(st.dir, filepath.FromSlash(rel))
}

// Commit makes the staged directory run id, replacing an existing run of
// that id as a whole.
func (st *Stage) Commit() error {
	st.s.commit.Lock()
	defer st.s.commit.Unlock()

	dst := st.s.RunDir(st.id)
	_, err := os.Stat(dst)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(st.dir, dst); err != nil {
			return fmt.Errorf("commit run %s: %w", st.id, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("commit run %s: %w", st.id, err)
	}

	// Move the old run aside, put the new one in place, then delete the
	// old one. Between the two renames the run is absent, never partial.
	old, err := os.MkdirTemp(st.s.runsDir(), ".old-"+st.id+"-")
	if err != nil {
		return fmt.Errorf("commit run %s: %w", st.id, err)
	}
	aside := filepath.Join(old, st.id)
	if err := os.Rename(dst, aside); err != nil {
		os.Remove(old)
		return fmt.Errorf("commit run %s: %w", st.id, err)
	}
	if err := os.Rename(st.dir, dst); err != nil {
		if rerr := os.Rename(aside, dst); rerr != nil {
			return fmt.Errorf("commit run %s: %w (old run left in %s: %v)", st.id, err, aside, rerr)
		}
		os.Remove(old)
		return fmt.Errorf("commit run %s: %w", st.id, err)
	}
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("commit run %s: remove replaced run: %w", st.id, err)
	}
	return nil
}

// Discard deletes the staged directory. It is a no-op after Commit.
func (st *Stage) Discard() error {
	err := os.RemoveAll(st.dir)
	if err != nil {
		return fmt.Errorf("discard staged run %s: %w", st.id, err)
	}
	return nil
}
