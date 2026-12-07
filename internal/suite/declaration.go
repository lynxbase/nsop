package suite

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// DeclarationFile is the name of the declaration at the root of a
// repository.
const DeclarationFile = "nsop.yaml"

// Declaration is nsop.yaml: the repository's own system and its suites.
type Declaration struct {
	Schema int         `yaml:"schema"`
	System SystemDecl  `yaml:"system"`
	Suites []SuiteDecl `yaml:"suites"`
}

// SystemDecl is the repository's own system as the site names it.
type SystemDecl struct {
	Key      string   `yaml:"key" json:"key"`
	Name     string   `yaml:"name" json:"name"`
	Language string   `yaml:"language" json:"language,omitempty"` // the query language of its texts: "PPL"
	Tags     []string `yaml:"tags" json:"tags,omitempty"`
}

// SuiteDecl declares one suite.
type SuiteDecl struct {
	Key         string `yaml:"key"`
	Title       string `yaml:"title"`
	Dataset     string `yaml:"dataset"`
	Methodology string `yaml:"methodology"`
	// Dir is the suite's directory, relative to the repository root. The
	// harness runs in it and the query texts are under Dir/queries.
	Dir     string   `yaml:"dir"`
	Command []string `yaml:"command"`
	// Timeout bounds the harness; nsop stops it after that long.
	Timeout      duration      `yaml:"timeout"`
	DefaultScale string        `yaml:"default-scale"`
	Missing      string        `yaml:"missing"` // a Missing rule; empty for penalty
	Settings     string        `yaml:"settings"`
	Scales       []Scale       `yaml:"scales"`
	Queries      []QueryDecl   `yaml:"queries"`
	Systems      []OtherSystem `yaml:"systems"`
	Measures     []Measure     `yaml:"measures"`
}

// QueryDecl names one query of a suite. Without any, the queries are q1 to
// qN, one per line of the own system's query file.
type QueryDecl struct {
	Key   string `yaml:"key" json:"key"`
	Title string `yaml:"title" json:"title,omitempty"`
	Kind  string `yaml:"kind" json:"kind,omitempty"` // "aggregation", "search"
}

// OtherSystem is a system whose query texts the repository keeps for the
// Query screen.
type OtherSystem struct {
	Key      string `yaml:"key" json:"key"`
	Name     string `yaml:"name" json:"name"`
	Language string `yaml:"language" json:"language"`
	// Source is where the system's texts are published.
	Source string `yaml:"source" json:"source,omitempty"`
}

// duration is a time.Duration written as "12h".
type duration struct{ time.Duration }

// ParseDeclaration parses and validates nsop.yaml. Unknown keys are
// errors.
func ParseDeclaration(data []byte) (*Declaration, error) {
	d := new(Declaration)
	if err := decodeYAML(data, d); err != nil {
		return nil, err
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return d, nil
}

// Validate reports every problem of d that can be seen without the
// repository's files.
func (d *Declaration) Validate() error {
	var p problems
	switch {
	case d.Schema > SchemaVersion:
		p.add("schema", "%d is newer than this nsop reads (%d); upgrade nsop", d.Schema, SchemaVersion)
	case d.Schema < 1:
		p.add("schema", "missing; write schema: 1")
	}
	checkKey(&p, "system.key", d.System.Key)
	if d.System.Name == "" {
		p.add("system.name", "missing")
	}
	if len(d.Suites) == 0 {
		p.add("suites", "no suite is declared")
	}
	seen := make(map[string]bool)
	for i, s := range d.Suites {
		sp := index("suites", i)
		checkKey(&p, sp+".key", s.Key)
		if seen[s.Key] {
			p.add(sp+".key", "%q is declared twice", s.Key)
		}
		seen[s.Key] = true
		s.validate(&p, sp, d.System.Key)
	}
	return p.err()
}

func (s *SuiteDecl) validate(p *problems, sp, own string) {
	if s.Title == "" {
		p.add(sp+".title", "missing")
	}
	if s.Dir == "" || path.Clean(s.Dir) != s.Dir || path.IsAbs(s.Dir) || strings.HasPrefix(s.Dir, "../") || s.Dir == ".." {
		p.add(sp+".dir", "%q is not a directory inside the repository", s.Dir)
	}
	if len(s.Command) == 0 || s.Command[0] == "" {
		p.add(sp+".command", "missing; the program and its arguments, such as [./run.sh]")
	}
	if s.Timeout.Duration < 0 {
		p.add(sp+".timeout", "is negative")
	}
	if len(s.Scales) == 0 {
		p.add(sp+".scales", "no scale is declared")
	}
	scales := make(map[string]bool)
	for j, sc := range s.Scales {
		scp := index(sp+".scales", j)
		checkKey(p, scp+".key", sc.Key)
		if scales[sc.Key] {
			p.add(scp+".key", "%q is declared twice", sc.Key)
		}
		scales[sc.Key] = true
		if sc.Rows <= 0 {
			p.add(scp+".rows", "must be positive")
		}
	}
	if s.DefaultScale != "" && !scales[s.DefaultScale] {
		p.add(sp+".default-scale", "%q is not a declared scale", s.DefaultScale)
	}
	checkMissing(p, sp+".missing", s.Missing)
	queries := make(map[string]bool)
	for j, q := range s.Queries {
		qp := index(sp+".queries", j)
		checkKey(p, qp+".key", q.Key)
		if queries[q.Key] {
			p.add(qp+".key", "%q is declared twice", q.Key)
		}
		queries[q.Key] = true
	}
	systems := map[string]bool{own: true}
	for j, o := range s.Systems {
		op := index(sp+".systems", j)
		checkKey(p, op+".key", o.Key)
		if systems[o.Key] {
			p.add(op+".key", "%q is declared twice or is the repository's own system", o.Key)
		}
		systems[o.Key] = true
		if o.Name == "" {
			p.add(op+".name", "missing")
		}
		if o.Language == "" {
			p.add(op+".language", "missing")
		}
	}
	validateMeasures(p, sp+".measures", s.Measures)
}

// Find returns the suite with key k.
func (d *Declaration) Find(k string) (*SuiteDecl, error) {
	for i := range d.Suites {
		if d.Suites[i].Key == k {
			return &d.Suites[i], nil
		}
	}
	keys := make([]string, len(d.Suites))
	for i, s := range d.Suites {
		keys[i] = s.Key
	}
	return nil, fmt.Errorf("%s declares no suite %q; it declares %s", DeclarationFile, k, strings.Join(keys, ", "))
}

// Definition is suite.json: a suite as declared at one commit, with the
// query text of every system read from the repository. nsop suite run
// writes it next to the result of the repository's own system.
type Definition struct {
	Schema       int           `json:"schema"`
	Key          string        `json:"key"`
	Title        string        `json:"title"`
	Dataset      string        `json:"dataset,omitempty"`
	Methodology  string        `json:"methodology,omitempty"`
	Dir          string        `json:"dir"`
	Command      []string      `json:"command"`
	DefaultScale string        `json:"defaultScale"`
	Missing      string        `json:"missing,omitempty"` // as declared; empty for penalty, as before the key
	Scales       []Scale       `json:"scales"`
	System       SystemDecl    `json:"system"` // the repository's own
	Systems      []OtherSystem `json:"systems,omitempty"`
	Queries      []QueryDecl   `json:"queries"`
	Measures     []Measure     `json:"measures,omitempty"`
	Texts        []Text        `json:"texts"`
}

// Missing is how a suite scores a query of a result without a successful
// attempt of a kind, the suite's missing key.
type Missing string

const (
	// MissingPenalty counts it as a penalty time, as ClickBench does.
	MissingPenalty Missing = "penalty"
	// MissingCoverage leaves it out of the scores, and ranks results with
	// more completed queries first, as SearchBench does.
	MissingCoverage Missing = "coverage"
)

// MissingRule returns the rule a declared missing value names; an empty
// or unknown value is the penalty.
func MissingRule(declared string) Missing {
	if Missing(declared) == MissingCoverage {
		return MissingCoverage
	}
	return MissingPenalty
}

// checkMissing adds a problem unless missing is empty or names a rule.
func checkMissing(p *problems, field, missing string) {
	if missing != "" && missing != string(MissingPenalty) && missing != string(MissingCoverage) {
		p.add(field, "%q is neither penalty nor coverage", missing)
	}
}

// Declared returns what d declares of system key: the language of its
// texts, and for another system where they are published.
func (d *Definition) Declared(key string) (language, source string) {
	if key == d.System.Key {
		return d.System.Language, ""
	}
	for _, o := range d.Systems {
		if o.Key == key {
			return o.Language, o.Source
		}
	}
	return "", ""
}

// Text is the text of one query in one system's language, and where in the
// repository it is.
type Text struct {
	System string `json:"system"`
	Query  string `json:"query"`
	Path   string `json:"path"`
	// Line is set when the file holds one query per line.
	Line int    `json:"line,omitempty"`
	Text string `json:"text"`
}

// Definition reads the query texts of suite k from repo, the repository's
// files, and returns the suite as suite.json holds it.
//
// The texts of a system are in Dir/queries either as a directory named by
// the system key with one file per query, named by the query key and any
// extension (queries/lynxdb/q1.ppl), or as one file named by the system key
// with one query per line in the order of the queries
// (queries/clickhouse.sql). The own system has a text for every query;
// another system lacks the queries it cannot express.
func (d *Declaration) Definition(k string, repo fs.FS) (*Definition, error) {
	s, err := d.Find(k)
	if err != nil {
		return nil, err
	}
	def := &Definition{
		Schema: SchemaVersion, Key: s.Key, Title: s.Title, Dataset: s.Dataset,
		Methodology: s.Methodology, Dir: s.Dir, Command: s.Command,
		DefaultScale: s.DefaultScale, Missing: s.Missing, Scales: s.Scales,
		System:   d.System,
		Systems:  s.Systems,
		Queries:  s.Queries,
		Measures: s.Measures,
	}
	if def.DefaultScale == "" {
		def.DefaultScale = s.Scales[len(s.Scales)-1].Key
	}
	dir := path.Join(s.Dir, "queries")
	entries, err := fs.ReadDir(repo, dir)
	if err != nil {
		return nil, fmt.Errorf("suite %s: read query texts: %w", k, err)
	}
	files := make(map[string]fs.DirEntry) // by system key
	var p problems
	for _, e := range entries {
		sys := e.Name()
		if !e.IsDir() {
			sys = strings.TrimSuffix(sys, path.Ext(sys))
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if sys != d.System.Key && !slices.ContainsFunc(s.Systems, func(o OtherSystem) bool { return o.Key == sys }) {
			p.add(path.Join(dir, e.Name()), "system %q is not declared in suites.systems of suite %s", sys, k)
			continue
		}
		if _, dup := files[sys]; dup {
			p.add(path.Join(dir, e.Name()), "system %s has texts both in a directory and in a file", sys)
			continue
		}
		files[sys] = e
	}
	own, ok := files[d.System.Key]
	if !ok {
		p.add(dir, "no texts of the repository's own system %s", d.System.Key)
	}
	if err := p.err(); err != nil {
		return nil, err
	}
	if len(def.Queries) == 0 {
		if own.IsDir() {
			return nil, &FieldError{Path: path.Join(dir, own.Name()),
				Msg: "is a directory of files per query, so the suite must declare its queries"}
		}
		lines, err := readLines(repo, path.Join(dir, own.Name()))
		if err != nil {
			return nil, err
		}
		for i := range lines {
			def.Queries = append(def.Queries, QueryDecl{Key: fmt.Sprintf("q%d", i+1)})
		}
	}
	for _, sys := range append([]string{d.System.Key}, systemKeys(s.Systems)...) {
		e, ok := files[sys]
		if !ok {
			continue
		}
		texts, err := readTexts(repo, path.Join(dir, e.Name()), e.IsDir(), def.Queries, sys)
		if err != nil {
			p = append(p, err)
			continue
		}
		if sys == d.System.Key && len(texts) < len(def.Queries) {
			for _, q := range def.Queries {
				if !slices.ContainsFunc(texts, func(t Text) bool { return t.Query == q.Key }) {
					p.add(path.Join(dir, e.Name()), "no text of query %s for the repository's own system", q.Key)
				}
			}
		}
		def.Texts = append(def.Texts, texts...)
	}
	return def, p.err()
}

func systemKeys(ss []OtherSystem) []string {
	keys := make([]string, len(ss))
	for i, s := range ss {
		keys[i] = s.Key
	}
	return keys
}

// readTexts reads the texts of one system from a directory of files per
// query or a file of one query per line.
func readTexts(repo fs.FS, name string, isDir bool, queries []QueryDecl, sys string) ([]Text, error) {
	var p problems
	var texts []Text
	if !isDir {
		lines, err := readLines(repo, name)
		if err != nil {
			return nil, err
		}
		if len(lines) != len(queries) {
			return nil, &FieldError{Path: name, Msg: fmt.Sprintf("has %d queries, one per line; the suite has %d", len(lines), len(queries))}
		}
		for i, l := range lines {
			if l.text == "" {
				continue // the system cannot express this query
			}
			texts = append(texts, Text{System: sys, Query: queries[i].Key, Path: name, Line: l.line, Text: l.text})
		}
		return texts, nil
	}
	entries, err := fs.ReadDir(repo, name)
	if err != nil {
		return nil, err
	}
	byQuery := make(map[string]string)
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		q := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		if !slices.ContainsFunc(queries, func(d QueryDecl) bool { return d.Key == q }) {
			p.add(path.Join(name, e.Name()), "query %q is not declared", q)
			continue
		}
		if prev, dup := byQuery[q]; dup {
			p.add(path.Join(name, e.Name()), "query %s also has %s", q, prev)
			continue
		}
		byQuery[q] = e.Name()
	}
	for _, q := range queries {
		f, ok := byQuery[q.Key]
		if !ok {
			continue
		}
		b, err := fs.ReadFile(repo, path.Join(name, f))
		if err != nil {
			return nil, err
		}
		texts = append(texts, Text{System: sys, Query: q.Key, Path: path.Join(name, f), Text: strings.TrimSpace(string(b))})
	}
	return texts, p.err()
}

type line struct {
	line int
	text string
}

// readLines returns the lines of a file of one query per line, numbered
// from 1. A file ends with at most one empty line; an empty line before it
// is a query the system cannot express.
func readLines(repo fs.FS, name string) ([]line, error) {
	b, err := fs.ReadFile(repo, name)
	if err != nil {
		return nil, err
	}
	raw := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	lines := make([]line, len(raw))
	for i, l := range raw {
		lines[i] = line{line: i + 1, text: strings.TrimSpace(l)}
	}
	return lines, nil
}
