package suite

import (
	"math"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/lynxbase/nsop/internal/model"
)

// SchemaVersion is written to result.json and suite.json. A reader refuses
// a file with a higher schema.
const SchemaVersion = 1

// Result is result.json: one system at one version, in one environment, at
// one scale of one suite. docs/suites.md describes every field.
type Result struct {
	Schema int `json:"schema"`
	// Repository is the slug of the repository the suite belongs to:
	// "lynxbase/lynxdb".
	Repository string `json:"repository"`
	Suite      string `json:"suite"`
	Scale      Scale  `json:"scale"`
	System     System `json:"system"`
	// Revision is set when the system is the repository's own, measured at
	// one of its commits; nil for another system.
	Revision    *Revision         `json:"revision,omitempty"`
	Environment model.Environment `json:"environment"`

	// Date is the UTC day the measurement finished: "2026-12-05".
	Date       string     `json:"date"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Status     Status     `json:"status"`
	// Failure says in one line why the result is failed or partial.
	Failure string `json:"failure,omitempty"`
	Source  Source `json:"source"`

	Load    *Load    `json:"load,omitempty"`
	Storage *Storage `json:"storage,omitempty"`
	// Measures defines every measure that Values of the result or of a
	// query hold.
	Measures []Measure          `json:"measures,omitempty"`
	Values   map[string]float64 `json:"values,omitempty"`
	Queries  []QueryResult      `json:"queries"`
	Notes    string             `json:"notes,omitempty"`
	// Log is the path of the harness log in the result directory.
	Log string `json:"log,omitempty"`
}

type Status string

const (
	StatusOK      Status = "ok"      // the harness finished; queries may have failed one by one
	StatusPartial Status = "partial" // the harness stopped after some queries
	StatusFailed  Status = "failed"  // nothing was measured
)

// Scale is a size of a suite's dataset.
type Scale struct {
	Key  string `json:"key"`  // "1000m"
	Rows int64  `json:"rows"` // rows of the dataset at this scale
}

// System is the measured system. Proprietary, Tuned and RetainsStructure
// are nil when the source does not say.
type System struct {
	Key     string `json:"key"`  // "clickhouse"
	Name    string `json:"name"` // "ClickHouse"
	Version string `json:"version,omitempty"`
	// Tags as ClickBench writes them: language, kind, lineage.
	Tags []string `json:"tags,omitempty"`
	// Settings says what differs from the suite's defaults; empty when
	// nothing does.
	Settings         string `json:"settings,omitempty"`
	Proprietary      *bool  `json:"proprietary,omitempty"`
	Tuned            *bool  `json:"tuned,omitempty"`
	RetainsStructure *bool  `json:"retainsStructure,omitempty"`
	Hardware         string `json:"hardware,omitempty"` // "cpu", "gpu"
}

// Revision is the commit of the repository that a result of its own system
// measured. A result records the commit, the tag or both.
type Revision struct {
	Commit     string     `json:"commit,omitempty"` // full hash
	Tag        string     `json:"tag,omitempty"`
	Version    string     `json:"version,omitempty"` // as run.json writes it: "26.12.2.9"
	Branch     string     `json:"branch,omitempty"`
	CommitDate *time.Time `json:"commitDate,omitempty"`
}

// Source says how the result came into the store.
type Source struct {
	Kind   SourceKind `json:"kind"`
	Format string     `json:"format"` // "nsop", "clickbench", "jsonbench"
	// URL is where an imported file was published; Scripts where the
	// scripts that produced it are.
	URL     string `json:"url,omitempty"`
	Scripts string `json:"scripts,omitempty"`
	// License is an SPDX identifier: "CC-BY-NC-SA-4.0".
	License string `json:"license,omitempty"`
	// Original is the path of the imported file, kept as it was, in the
	// result directory.
	Original string `json:"original,omitempty"`
	// Ignored lists fields of the original file that the import does not
	// map.
	Ignored []string `json:"ignored,omitempty"`
}

type SourceKind string

const (
	SourceRun    SourceKind = "run"    // nsop suite run
	SourceImport SourceKind = "import" // nsop suite import
)

// Formats a result comes in.
const (
	FormatNsop       = "nsop"
	FormatClickBench = "clickbench"
	FormatJSONBench  = "jsonbench"
)

type Load struct {
	Seconds *float64 `json:"seconds,omitempty"`
	// Rows is the number of rows the system holds after the load.
	Rows *int64 `json:"rows,omitempty"`
}

type Storage struct {
	// Bytes is everything the system stores: data, indexes, logs.
	Bytes      *int64 `json:"bytes,omitempty"`
	DataBytes  *int64 `json:"dataBytes,omitempty"`
	IndexBytes *int64 `json:"indexBytes,omitempty"`
}

// Measure defines a measure beyond the built-in ones (time, load time,
// storage size, rows).
type Measure struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Unit   string `json:"unit"`
	Better string `json:"better"`
	Scope  string `json:"scope"`
}

var (
	units   = []string{"seconds", "bytes", "rows", "count", "ratio", "per-second"}
	betters = []string{"lower", "higher"}
	scopes  = []string{"result", "query"}
)

// QueryResult holds the attempts of one query. Cold and Hot list the time
// of each attempt in seconds, in the order they ran; a null is an attempt
// that failed.
type QueryResult struct {
	Key    string     `json:"key"`
	Cold   []*float64 `json:"cold,omitempty"`
	Hot    []*float64 `json:"hot,omitempty"`
	Error  string     `json:"error,omitempty"`
	Answer *Answer    `json:"answer,omitempty"`
	// Values holds the query's measures, as the harness took them.
	Values map[string]float64 `json:"values,omitempty"`
	Stages []Stage            `json:"stages,omitempty"`
	Files  *QueryFiles        `json:"files,omitempty"`
}

// Answer is what the harness found when it checked the answer.
type Answer struct {
	Rows  *int64 `json:"rows,omitempty"`
	Check string `json:"check,omitempty"` // "match", "mismatch"; empty when not checked
}

// Stage is a share of a query's time, from the system's own account of it.
type Stage struct {
	Label   string  `json:"label"`
	Seconds float64 `json:"seconds"`
}

// QueryFiles are paths in the result directory.
type QueryFiles struct {
	Profile string `json:"profile,omitempty"` // a pprof CPU profile
	Explain string `json:"explain,omitempty"` // plain text
}

// DecodeResult decodes result.json without validating it, as a harness
// writes it before nsop adds what it knows. Fields the format does not have
// are errors.
func DecodeResult(data []byte) (*Result, error) {
	r := new(Result)
	if err := decodeStrict(data, r); err != nil {
		return nil, err
	}
	return r, nil
}

// ParseResult parses and validates result.json. Fields the format does not
// have are errors.
func ParseResult(data []byte) (*Result, error) {
	r := new(Result)
	if err := decodeStrict(data, r); err != nil {
		return nil, err
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return r, nil
}

var (
	keyPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	slugPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9._-]+)+$`)
	commitPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	datePattern   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// IsSlug reports whether s is a repository slug as result.json needs one:
// two or more elements separated by slashes, such as lynxbase/lynxdb.
func IsSlug(s string) bool { return slugPattern.MatchString(s) }

// Validate reports every problem of r, one FieldError each.
func (r *Result) Validate() error {
	var p problems
	switch {
	case r.Schema > SchemaVersion:
		p.add("schema", "%d is newer than this nsop reads (%d); upgrade nsop", r.Schema, SchemaVersion)
	case r.Schema < 1:
		p.add("schema", "missing")
	}
	if !IsSlug(r.Repository) {
		p.add("repository", "%q is not a repository slug such as lynxbase/lynxdb", r.Repository)
	}
	checkKey(&p, "suite", r.Suite)
	checkKey(&p, "scale.key", r.Scale.Key)
	if r.Scale.Rows <= 0 {
		p.add("scale.rows", "must be positive")
	}
	checkKey(&p, "system.key", r.System.Key)
	if r.System.Name == "" {
		p.add("system.name", "missing")
	}
	if rev := r.Revision; rev != nil {
		if rev.Commit == "" && rev.Tag == "" {
			p.add("revision", "needs a commit, a tag or both")
		}
		if rev.Commit != "" && !commitPattern.MatchString(rev.Commit) {
			p.add("revision.commit", "%q is not a full lowercase commit hash", rev.Commit)
		}
	}
	validateEnvironment(&p, "environment", r.Environment)
	if !datePattern.MatchString(r.Date) {
		p.add("date", "%q is not a day such as 2026-12-05", r.Date)
	} else if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
		p.add("date", "%q is not a day of the calendar", r.Date)
	}
	if r.StartedAt != nil && r.FinishedAt != nil && r.FinishedAt.Before(*r.StartedAt) {
		p.add("finishedAt", "is before startedAt")
	}
	r.validateStatus(&p)
	r.Source.validate(&p)
	r.checkTimes(&p)
	if r.Load != nil {
		nonNegativeInt(&p, "load.rows", r.Load.Rows)
	}
	if r.Storage != nil {
		nonNegativeInt(&p, "storage.bytes", r.Storage.Bytes)
		nonNegativeInt(&p, "storage.dataBytes", r.Storage.DataBytes)
		nonNegativeInt(&p, "storage.indexBytes", r.Storage.IndexBytes)
	}
	scopeOf := validateMeasures(&p, "measures", r.Measures)
	validateValues(&p, "values", r.Values, scopeOf, "result")
	if r.Log != "" {
		checkFile(&p, "log", r.Log)
	}
	seen := make(map[string]bool)
	for i, q := range r.Queries {
		path := index("queries", i)
		checkKey(&p, path+".key", q.Key)
		if seen[q.Key] {
			p.add(path+".key", "%q appears twice", q.Key)
		}
		seen[q.Key] = true
		q.validate(&p, path, scopeOf)
	}
	return p.err()
}

func (r *Result) validateStatus(p *problems) {
	switch r.Status {
	case StatusOK:
		if len(r.Queries) == 0 {
			p.add("queries", "an ok result needs at least one query")
		}
	case StatusPartial:
		if r.Failure == "" {
			p.add("failure", "a partial result says why it stopped")
		}
		if !slices.ContainsFunc(r.Queries, QueryResult.measured) {
			p.add("status", "partial, but no query was measured; use failed")
		}
	case StatusFailed:
		if r.Failure == "" {
			p.add("failure", "a failed result says why")
		}
	default:
		p.add("status", "%q is not ok, partial or failed", r.Status)
	}
}

func (s Source) validate(p *problems) {
	switch s.Kind {
	case SourceRun, SourceImport:
	default:
		p.add("source.kind", "%q is not run or import", s.Kind)
	}
	switch s.Format {
	case FormatNsop, FormatClickBench, FormatJSONBench:
	default:
		p.add("source.format", "%q is not nsop, clickbench or jsonbench", s.Format)
	}
	if s.Original != "" {
		checkFile(p, "source.original", s.Original)
	}
}

func validateEnvironment(p *problems, path string, e model.Environment) {
	if e.Cores < 0 {
		p.add(path+".cores", "is negative")
	}
	if e.MemoryBytes < 0 {
		p.add(path+".memoryBytes", "is negative")
	}
	if e.Nodes < 0 {
		p.add(path+".nodes", "is negative")
	}
}

// measured reports whether the query has an attempt that succeeded.
func (q QueryResult) measured() bool {
	return slices.ContainsFunc(q.Cold, notNil) || slices.ContainsFunc(q.Hot, notNil)
}

func notNil(v *float64) bool { return v != nil }

// CheckTimes reports the load time and attempts of r that are not times in
// seconds (isSeconds). The scores of other times are not finite numbers.
func (r *Result) CheckTimes() error {
	var p problems
	r.checkTimes(&p)
	return p.err()
}

func (r *Result) checkTimes(p *problems) {
	if r.Load != nil && r.Load.Seconds != nil && !isSeconds(*r.Load.Seconds) {
		p.add("load.seconds", "%v is not a time in seconds", *r.Load.Seconds)
	}
	for i, q := range r.Queries {
		for _, kind := range []struct {
			name  string
			times []*float64
		}{{"cold", q.Cold}, {"hot", q.Hot}} {
			for j, t := range kind.times {
				if t != nil && !isSeconds(*t) {
					p.add(index(field(index("queries", i), kind.name), j), "%v is not a time in seconds", *t)
				}
			}
		}
	}
}

func (q QueryResult) validate(p *problems, path string, scopeOf map[string]string) {
	if !q.measured() && q.Error == "" {
		p.add(path, "no attempt succeeded and error is empty")
	}
	if a := q.Answer; a != nil {
		nonNegativeInt(p, path+".answer.rows", a.Rows)
		switch a.Check {
		case "", "match", "mismatch":
		default:
			p.add(path+".answer.check", "%q is not match or mismatch", a.Check)
		}
	}
	validateValues(p, path+".values", q.Values, scopeOf, "query")
	for j, s := range q.Stages {
		if s.Label == "" {
			p.add(index(path+".stages", j)+".label", "missing")
		}
		if s.Seconds < 0 || math.IsNaN(s.Seconds) || math.IsInf(s.Seconds, 0) {
			p.add(index(path+".stages", j)+".seconds", "%v is not a time in seconds", s.Seconds)
		}
	}
	if f := q.Files; f != nil {
		if f.Profile != "" {
			checkFile(p, path+".files.profile", f.Profile)
		}
		if f.Explain != "" {
			checkFile(p, path+".files.explain", f.Explain)
		}
	}
}

// validateMeasures checks measure definitions and returns the scope of
// each key.
func validateMeasures(p *problems, path string, ms []Measure) map[string]string {
	scopeOf := make(map[string]string)
	for i, m := range ms {
		mp := index(path, i)
		if !measureKey.MatchString(m.Key) {
			p.add(mp+".key", "%q is not a measure key such as memory or concurrentQps", m.Key)
		}
		if _, dup := scopeOf[m.Key]; dup {
			p.add(mp+".key", "%q is defined twice", m.Key)
		}
		if m.Title == "" {
			p.add(mp+".title", "missing")
		}
		if !slices.Contains(units, m.Unit) {
			p.add(mp+".unit", "%q is not one of %v", m.Unit, units)
		}
		if !slices.Contains(betters, m.Better) {
			p.add(mp+".better", "%q is not lower or higher", m.Better)
		}
		if !slices.Contains(scopes, m.Scope) {
			p.add(mp+".scope", "%q is not result or query", m.Scope)
		}
		scopeOf[m.Key] = m.Scope
	}
	return scopeOf
}

var measureKey = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)

func validateValues(p *problems, path string, values map[string]float64, scopeOf map[string]string, scope string) {
	for _, k := range sortedKeysF(values) {
		v := values[k]
		switch s, ok := scopeOf[k]; {
		case !ok:
			p.add(field(path, k), "measure %q is not defined in measures", k)
		case s != scope:
			p.add(field(path, k), "measure %q has scope %s", k, s)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			p.add(field(path, k), "is not a finite number")
		}
	}
}

func sortedKeysF(m map[string]float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func checkKey(p *problems, path, key string) {
	if !keyPattern.MatchString(key) {
		p.add(path, "%q is not a key: lowercase letters, digits, '.', '_' and '-'", key)
	}
}

// checkFile reports a path that is not clean and inside the result
// directory.
func checkFile(p *problems, at, rel string) {
	if path.Clean(rel) != rel || !filepath.IsLocal(rel) || strings.Contains(rel, `\`) || rel == "result.json" {
		p.add(at, "%q is not a file of the result directory", rel)
	}
}

// maxSeconds bounds a time of a result, about 32 years, so that the ratios
// and penalties of the scores (score.go) stay finite numbers.
const maxSeconds = 1e9

// isSeconds reports whether v is a time of a result: 0 to maxSeconds.
func isSeconds(v float64) bool { return v >= 0 && v <= maxSeconds }

func nonNegativeInt(p *problems, path string, v *int64) {
	if v != nil && *v < 0 {
		p.add(path, "is negative")
	}
}
