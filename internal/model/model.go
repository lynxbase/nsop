// Package model holds the types of the files in the results store.
//
// A run directory is written in two steps. The runner writes run.json,
// benchmarks.json, log.txt, raw/, profiles/ and sources/ (a bundle). The
// importer adds results.json, functions.json and sources.json, and moves the
// files under sources/ into the shared blob directory. docs/architecture.md
// describes the layout.
package model

import "time"

// SchemaVersion is written to every JSON file of the store.
const SchemaVersion = 1

type RunKind string

const (
	KindRelease RunKind = "release" // a release tag
	KindNightly RunKind = "nightly" // a scheduled run on a branch
	KindCommit  RunKind = "commit"  // any other commit: a branch, a pull request
)

type RunStatus string

const (
	StatusQueued  RunStatus = "queued"
	StatusRunning RunStatus = "running"
	StatusOK      RunStatus = "ok"
	StatusPartial RunStatus = "partial" // some benchmarks did not finish
	StatusFailed  RunStatus = "failed"  // no usable results
)

// Run is run.json: what was run, where and how.
type Run struct {
	Schema int `json:"schema"`
	// ID names the run directory: the UTC start time and the short commit,
	// "20261205T174702Z-e394d3a".
	ID   string  `json:"id"`
	Kind RunKind `json:"kind"`
	Repo Repo    `json:"repo"`

	// Version is the release as readers write it, "26.12.2.9": the tag
	// without its "v" prefix and "-stable" or "-lts" suffix. Empty unless
	// Kind is release.
	Version string `json:"version,omitempty"`
	Tag     string `json:"tag,omitempty"`
	Commit  string `json:"commit"` // full hash
	Branch  string `json:"branch,omitempty"`
	// CommitDate is the committer date of Commit. ReleaseDate is the date
	// of the tag, set for releases.
	CommitDate  time.Time  `json:"commitDate"`
	ReleaseDate *time.Time `json:"releaseDate,omitempty"`

	// Parent is the newest release tag that is an ancestor of Commit and
	// is not Commit itself. Commits lists Parent..Commit, newest first.
	// With no earlier release Parent is nil and Commits is empty.
	Parent  *ReleaseRef `json:"parent,omitempty"`
	Commits []Commit    `json:"commits,omitempty"`

	Trigger     string `json:"trigger,omitempty"`     // "tag push", "schedule", "manual"
	TriggeredBy string `json:"triggeredBy,omitempty"` // "release-please", a workflow name

	Runner  Runner  `json:"runner"`
	Machine Machine `json:"machine"`
	// Environment is where the run ran, as suite results record it. Runs
	// written before it existed have none; Env derives it for them.
	Environment *Environment `json:"environment,omitempty"`
	Go          GoEnv        `json:"go"`
	GOMAXPROCS  int          `json:"gomaxprocs"`
	Flags       Flags        `json:"flags"`

	Status  RunStatus `json:"status"`
	Failure string    `json:"failure,omitempty"` // one line, shown next to a failed run

	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt,omitzero"`

	// BenchmarksExpected is the number of benchmarks the runner found.
	// A partial run finished fewer.
	BenchmarksExpected int `json:"benchmarksExpected"`
}

type Repo struct {
	Module string `json:"module"` // Go module path, "github.com/lynxbase/lynxdb"
	GitHub string `json:"github"` // "lynxbase/lynxdb"
	// Origin is where the runner cloned from: the origin remote of a local
	// checkout that has one, else the path or URL it was given, without
	// credentials. "git@github.com:lynxbase/lynxdb.git", "/src/lynxdb".
	Origin string `json:"origin,omitempty"`
}

type ReleaseRef struct {
	Tag     string `json:"tag"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

// Commit is one commit of the range a run adds to its parent release.
type Commit struct {
	SHA     string    `json:"sha"`
	Subject string    `json:"subject"`
	Date    time.Time `json:"date"`
	// Files are the paths the commit changed, relative to the repo root,
	// at most 200. They let a step in a benchmark's history name the
	// commits that touched the code it runs.
	Files []string `json:"files,omitempty"`
}

type Runner struct {
	Name string `json:"name"`           // "bench-01"
	Note string `json:"note,omitempty"` // "dedicated, turbo off"
}

type Machine struct {
	Type        string `json:"type,omitempty"` // "c7a.4xlarge"
	CPU         string `json:"cpu"`            // "AMD EPYC 9R14"
	Cores       int    `json:"cores"`
	MemoryBytes int64  `json:"memoryBytes,omitempty"`
}

type GoEnv struct {
	Version string `json:"version"` // "go1.27.0"
	GOOS    string `json:"goos"`
	GOARCH  string `json:"goarch"`
}

type Flags struct {
	Benchtime string   `json:"benchtime"` // "1s"
	Count     int      `json:"count"`
	Benchmem  bool     `json:"benchmem"`
	Packages  []string `json:"packages"` // patterns given to the runner, "./pkg/..."
}

// Manifest is benchmarks.json: one entry per go test call of the runner.
type Manifest struct {
	Schema     int             `json:"schema"`
	Benchmarks []ManifestEntry `json:"benchmarks"`
}

type EntryStatus string

const (
	EntryOK     EntryStatus = "ok"
	EntryFailed EntryStatus = "failed"
)

type ManifestEntry struct {
	// Package is the import path below the module root,
	// "pkg/colstore/tokenfilter".
	Package string `json:"package"`
	// Name is the benchmark as go test prints it, without the -procs
	// suffix: "BenchmarkPhrase/phrase".
	Name string `json:"name"`
	// Output and the values of Profiles are paths in the run directory.
	// Profiles is keyed by the go test flag that wrote the file: "cpu",
	// "mem", "mutex".
	Output      string            `json:"output"`
	Profiles    map[string]string `json:"profiles,omitempty"`
	Status      EntryStatus       `json:"status"`
	Error       string            `json:"error,omitempty"`
	DurationSec float64           `json:"durationSec"`
}

// Results is results.json: the rows the importer parsed from raw output.
type Results struct {
	Schema     int         `json:"schema"`
	Benchmarks []Benchmark `json:"benchmarks"`
}

type Benchmark struct {
	Package string `json:"package"`
	Name    string `json:"name"`  // without the -procs suffix
	Procs   int    `json:"procs"` // GOMAXPROCS from the suffix; 1 when absent
	// Iterations holds b.N of each sample. Every Metric has one value per
	// sample in the same order.
	Iterations []int64  `json:"iterations"`
	Metrics    []Metric `json:"metrics"`
	// Test is where the Benchmark function is declared.
	Test     *Location         `json:"test,omitempty"`
	Output   string            `json:"output"`
	Profiles map[string]string `json:"profiles,omitempty"`
}

// Metric holds the samples of one unit. Units and values are tidied the way
// benchstat does: ns/op becomes sec/op, MB/s becomes B/s, and values are in
// the base unit.
type Metric struct {
	Unit   string    `json:"unit"`
	Values []float64 `json:"values"`
}

// Location is a line range of a source file. File is a source path as
// defined for Sources.
type Location struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	EndLine int    `json:"endLine,omitempty"`
}

// Sources is sources.json. It maps each source file captured with the run to
// the SHA-256 of its content under blobs/.
//
// Paths are the file names a binary built with -trimpath records:
//
//	github.com/lynxbase/lynxdb/pkg/vec/hash.go        the benchmarked module
//	github.com/klauspost/compress@v1.20.5/zstd/enc.go a dependency
//	runtime/proc.go                                   the Go standard library
type Sources struct {
	Schema int               `json:"schema"`
	Files  map[string]string `json:"files"`
}

// FunctionIndex is functions.json: every function seen in a profile of the
// run or declared in a captured file of the benchmarked module.
type FunctionIndex struct {
	Schema    int             `json:"schema"`
	Functions []FunctionEntry `json:"functions"`
	// Measures holds, for each entry of Results.Benchmarks, the functions
	// under test as indexes into Functions, outermost first: the call
	// chain below the timed loop of the Benchmark function in the CPU
	// profile (below the function itself when the loop is not found),
	// followed through the heaviest callee while it stays in the
	// benchmarked module. Empty for a benchmark without a CPU profile.
	Measures [][]int `json:"measures"`
}

type FunctionEntry struct {
	// Name is the full symbol,
	// "github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter.(*phrase).span".
	Name string `json:"name"`
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	// Uses lists the benchmarks whose CPU profile holds the function.
	// Empty for a function with no samples.
	Uses []FunctionUse `json:"uses,omitempty"`
}

type FunctionUse struct {
	// Benchmark indexes Results.Benchmarks.
	Benchmark int     `json:"benchmark"`
	FlatPct   float64 `json:"flatPct"`
	CumPct    float64 `json:"cumPct"`
}
