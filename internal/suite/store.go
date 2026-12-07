package suite

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lynxbase/nsop/internal/store"
)

// Names of the files of a result directory besides result.json.
const (
	DefinitionFile = store.DefinitionFile
	LogFile        = "log.txt"
	FilesDir       = "files"
)

// ErrSlotTaken is returned by Add for a result whose slot holds another
// result of the same date.
var ErrSlotTaken = errors.New("slot taken")

// Stored is a complete suite result of a store.
type Stored struct {
	ID     string
	Result *Result
}

// Encode returns r as nsop stores it: indented JSON with a final newline.
// A result's ID hashes these bytes.
func Encode(r *Result) ([]byte, error) {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// ResultID names the directory of a stored result: the date without
// dashes, the suite, system and scale keys, and the first 8 hex digits of
// the SHA-256 of data, the stored result.json.
// "20261205-jsonbench-lynxdb-1000m-fc37cc5e".
func ResultID(r *Result, data []byte) string {
	sum := sha256.Sum256(data)
	return strings.Join([]string{strings.ReplaceAll(r.Date, "-", ""), r.Suite, r.System.Key, r.Scale.Key, hex.EncodeToString(sum[:4])}, "-")
}

// Slot is what one result stands for. Of the results of one slot the site
// shows the one Pick returns.
type Slot struct {
	Repository, Suite, Scale, System, Environment string
	// Revision is the commit, else "tag " and the tag, of a result of the
	// repository's own system, and "version " and the version of
	// another's.
	Revision string
}

func (r *Result) Slot() Slot {
	s := Slot{
		Repository:  strings.ToLower(r.Repository),
		Suite:       r.Suite,
		Scale:       r.Scale.Key,
		System:      r.System.Key,
		Environment: r.Environment.ID(),
		Revision:    "version " + r.System.Version,
	}
	switch {
	case r.Revision == nil:
	case r.Revision.Commit != "":
		s.Revision = r.Revision.Commit
	default:
		s.Revision = "tag " + r.Revision.Tag
	}
	return s
}

// LoadStored reads every complete result of st, in the order of their IDs. It
// reads them as the server will: fields it does not know are ignored, so a
// store written by a later nsop of the same schema is read. A result that
// cannot be read is reported in errs and left out.
func LoadStored(st *store.Store) (results []Stored, errs []error, err error) {
	ids, err := st.ResultIDs()
	if err != nil {
		return nil, nil, err
	}
	for _, id := range ids {
		b, err := st.ReadResultFile(id, store.ResultFile)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		r := new(Result)
		if err := json.Unmarshal(b, r); err != nil {
			errs = append(errs, fmt.Errorf("result %s: %w", id, err))
			continue
		}
		if r.Schema > SchemaVersion {
			errs = append(errs, fmt.Errorf("result %s: schema %d is newer than this nsop reads (%d); upgrade nsop", id, r.Schema, SchemaVersion))
			continue
		}
		results = append(results, Stored{ID: id, Result: r})
	}
	return results, errs, nil
}

// Added is what Add did.
type Added struct {
	ID     string
	Result *Result
	// Existed is set when the store held the same result, which Add then
	// left alone.
	Existed bool
	// Rewritten are the files other than result.json by which the stored
	// result of the same ID differed, when replace rewrote it in place.
	Rewritten []string
	// Replaced are the IDs of the results of the same slot and date that
	// Add deleted.
	Replaced []string
}

// Add stores the result directory dir in st; see Adder.Add.
func Add(st *store.Store, dir string, replace bool) (*Added, error) {
	return NewAdder(st).Add(dir, replace)
}

// Adder stores result directories in one store. It reads the store's
// results once, when it first needs them, and then keeps them up to date
// with what it stores and deletes, so that storing many results reads a
// bucket once and not once per result.
type Adder struct {
	st     *store.Store
	stored []Stored
	read   bool
}

func NewAdder(st *store.Store) *Adder { return &Adder{st: st} }

// Stored returns the results of the store as LoadStored reads them, with
// those the Adder stored since and without those it deleted.
func (ad *Adder) Stored() ([]Stored, error) {
	if !ad.read {
		stored, _, err := LoadStored(ad.st)
		if err != nil {
			return nil, err
		}
		ad.stored, ad.read = stored, true
	}
	return ad.stored, nil
}

// Add stores the result directory dir: result.json and the files next to
// it (docs/suites.md, "Store layout"). The result is validated, and every
// file it names must be in dir. It is stored encoded as Encode does, under
// ResultID. A store that holds the same result already is left alone,
// unless replace is set and another file of the stored result differs:
// then every file is written again. A result of the same slot and date is
// refused with ErrSlotTaken unless replace is set; then the new result is
// stored and the old one deleted.
func (ad *Adder) Add(dir string, replace bool) (*Added, error) {
	b, err := os.ReadFile(filepath.Join(dir, store.ResultFile))
	if err != nil {
		return nil, err
	}
	r, err := ParseResult(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", store.ResultFile, err)
	}
	if err := CheckDir(dir, r); err != nil {
		return nil, err
	}
	data, err := Encode(r)
	if err != nil {
		return nil, err
	}
	a := &Added{ID: ResultID(r, data), Result: r}
	stored, err := ad.Stored()
	if err != nil {
		return nil, err
	}
	slot := r.Slot()
	var taken []string
	for _, s := range stored {
		if s.ID == a.ID {
			if err := ad.rewrite(a, dir, data, replace); err != nil {
				return nil, err
			}
			return a, nil
		}
		if s.Result.Slot() == slot && s.Result.Date == r.Date {
			taken = append(taken, s.ID)
		}
	}
	if len(taken) > 0 && !replace {
		return nil, fmt.Errorf("%w: %s holds the result of %s %s for %s", ErrSlotTaken, strings.Join(taken, ", "), r.System.Key, describeRevision(r), r.Date)
	}
	if err := ad.st.AddResult(a.ID, dir, data); err != nil {
		return nil, err
	}
	ad.stored = append(ad.stored, Stored{ID: a.ID, Result: r})
	for _, id := range taken {
		if err := ad.st.DeleteResult(id); err != nil {
			return nil, err
		}
		ad.stored = slices.DeleteFunc(ad.stored, func(s Stored) bool { return s.ID == id })
		a.Replaced = append(a.Replaced, id)
	}
	return a, nil
}

// rewrite writes the result a, stored already under its ID, again when
// replace is set and its other files differ from those of dir.
func (ad *Adder) rewrite(a *Added, dir string, data []byte, replace bool) error {
	a.Existed = true
	if !replace {
		return nil
	}
	diff, err := ad.st.ResultDiff(a.ID, dir)
	if err != nil || len(diff) == 0 {
		return err
	}
	if err := ad.st.RewriteResult(a.ID, dir, data); err != nil {
		return err
	}
	a.Existed, a.Rewritten = false, diff
	return nil
}

func describeRevision(r *Result) string {
	switch {
	case r.Revision == nil:
		return cmp.Or(r.System.Version, "(no version)")
	case r.Revision.Tag != "":
		return r.Revision.Tag
	}
	return r.Revision.Commit[:min(7, len(r.Revision.Commit))]
}

// CheckDir reports a file of dir that a result directory does not hold,
// and a file that r names and dir lacks.
func CheckDir(dir string, r *Result) error {
	var p problems
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		switch name := e.Name(); {
		case name == FilesDir && e.IsDir():
		case !e.IsDir() && slices.Contains([]string{store.ResultFile, DefinitionFile, LogFile, OriginalFile}, name):
		default:
			p.add(name, "is not a file of a result directory: result.json, suite.json, log.txt, original.json and files/")
		}
	}
	names := map[string]string{"log": r.Log, "source.original": r.Source.Original}
	for i, q := range r.Queries {
		if q.Files != nil {
			names[index("queries", i)+".files.profile"] = q.Files.Profile
			names[index("queries", i)+".files.explain"] = q.Files.Explain
		}
	}
	for _, field := range slices.Sorted(maps.Keys(names)) {
		rel := names[field]
		if rel == "" {
			continue
		}
		if fi, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil || !fi.Mode().IsRegular() {
			p.add(field, "%s is not in the result directory", rel)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, DefinitionFile)); err == nil {
		var def Definition
		if err := decodeStrict(b, &def); err != nil {
			p.add(DefinitionFile, "%v", err)
		} else {
			checkScoring(&p, DefinitionFile+": scoring", def.Scoring)
		}
	}
	return p.err()
}

// DeclaredQueries returns the query keys of suite suiteKey of repository
// repo as the suite.json of its newest own result declares them, newest by
// commit date, then date; nil when no own result has a suite.json.
func DeclaredQueries(st *store.Store, stored []Stored, repo, suiteKey string) ([]string, error) {
	var own []Stored
	for _, s := range stored {
		if s.Result.Revision != nil && strings.EqualFold(s.Result.Repository, repo) && s.Result.Suite == suiteKey {
			own = append(own, s)
		}
	}
	slices.SortFunc(own, func(a, b Stored) int {
		ra, rb := a.Result.Revision, b.Result.Revision
		if c := cmp.Compare(timeText(ra.CommitDate), timeText(rb.CommitDate)); c != 0 {
			return -c
		}
		return -cmp.Compare(a.Result.Date, b.Result.Date)
	})
	for _, s := range own {
		b, err := st.ReadResultFile(s.ID, DefinitionFile)
		if err != nil {
			continue
		}
		var def Definition
		if err := json.Unmarshal(b, &def); err != nil {
			return nil, fmt.Errorf("result %s: %s: %w", s.ID, DefinitionFile, err)
		}
		keys := make([]string, len(def.Queries))
		for i, q := range def.Queries {
			keys[i] = q.Key
		}
		return keys, nil
	}
	return nil, nil
}

// Format names the format of a result file: "nsop", "clickbench" or
// "jsonbench", recognized by its fields.
func Format(data []byte) (string, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(data), &top); err != nil {
		return "", fmt.Errorf("not a JSON object: %w", err)
	}
	has := func(k string) bool { _, ok := top[k]; return ok }
	switch {
	case has("schema"):
		return FormatNsop, nil
	case has("dataset_size") || has("num_loaded_documents") || has("retains_structure"):
		return FormatJSONBench, nil
	case has("system") && (has("result") || has("error")):
		return FormatClickBench, nil
	}
	return "", errors.New("neither a result of nsop nor of ClickBench or JSONBench; give the format")
}

// Convert converts a published result file of format "clickbench" or
// "jsonbench".
func Convert(format string, data []byte, opt ImportOptions) (*Result, error) {
	switch format {
	case FormatClickBench:
		return ImportClickBench(data, opt)
	case FormatJSONBench:
		return ImportJSONBench(data, opt)
	}
	return nil, fmt.Errorf("format %q is not clickbench or jsonbench", format)
}

// WriteDir writes a result directory with r as result.json and, when
// original is not nil, the published file as original.json.
func WriteDir(dir string, r *Result, original []byte) error {
	b, err := Encode(r)
	if err != nil {
		return err
	}
	if original != nil {
		if err := os.WriteFile(filepath.Join(dir, OriginalFile), original, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dir, store.ResultFile), b, 0o644)
}

func timeText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
