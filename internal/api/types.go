package api

import (
	"time"

	"github.com/lynxbase/nsop/internal/profile"
	"github.com/lynxbase/nsop/internal/search"
)

// The types below mirror web/src/lib/api/types.ts one to one, in the same
// order; the comments there apply. A TypeScript "T | null" is a pointer or a
// slice that may be nil; a TypeScript array is a slice that is never nil.
// Values are in base units and percentages are numbers where 1 means 1%.

type RunRef struct {
	ID          string    `json:"id"`
	Ref         string    `json:"ref"`
	Kind        string    `json:"kind"`
	Version     *string   `json:"version"`
	Label       string    `json:"label"`
	Commit      string    `json:"commit"`
	ShortCommit string    `json:"shortCommit"`
	Branch      *string   `json:"branch"`
	Date        time.Time `json:"date"`
	Status      string    `json:"status"`
	Repo        string    `json:"repo"`
	// EnvironmentID is the ID of the environment the run measured in. Runs
	// compare only with runs of their environment.
	EnvironmentID string `json:"environmentId"`
	// Address names the run in URLs: "26.12.2.9@dc4942fac865".
	Address string `json:"address"`
}

type Delta struct {
	Pct         *float64 `json:"pct"`
	Significant bool     `json:"significant"`
}

type RepoInfo struct {
	Module string  `json:"module"`
	GitHub *string `json:"github"`
	URL    *string `json:"url"`
}

type Repository struct {
	RepoInfo
	Slug      string    `json:"slug"`
	Runs      int       `json:"runs"`
	LastRunAt time.Time `json:"lastRunAt"`
	// Environments are those the runs measured in, in the order they
	// first appeared.
	Environments []RepoEnvironment `json:"environments"`
}

// RepoEnvironment is an environment runs of a repository measured in.
type RepoEnvironment struct {
	ID   string `json:"id"`
	Runs int    `json:"runs"`
	// Environment is that of its newest run, whose runner note, disk and
	// kernel may differ from older runs'.
	Environment Environment `json:"environment"`
}

type SourceLink struct {
	Path    string  `json:"path"`
	File    string  `json:"file"`
	Line    int     `json:"line"`
	EndLine *int    `json:"endLine"`
	URL     *string `json:"url"`
}

// GET /api/v1/runs

type RunsResponse struct {
	Repositories []Repository `json:"repositories"`
	Shown        []string     `json:"shown"`
	Runs         []RunSummary `json:"runs"`
	// Suites is absent when no repository shown has suite results, so
	// that a store without them answers as before.
	Suites []SuiteColumn `json:"suites,omitempty"`
}

// SuiteColumn is a suite column of the Releases page: a suite of a
// repository shown, at its default scale.
type SuiteColumn struct {
	Repo  string `json:"repo"`
	Suite string `json:"suite"`
	Title string `json:"title"`
	Scale string `json:"scale"`
}

// SuiteFigure is what a run shows of a suite at one scale
// (docs/suites.md, "Releases").
type SuiteFigure struct {
	Suite string `json:"suite"`
	Title string `json:"title"`
	Scale string `json:"scale"`
	// State is ok, partial or failed for a result that matches the run,
	// other-environment when only results of the run's revision in other
	// environments exist, not-run when none does.
	State string `json:"state"`
	// Score, Place and Of are the score that places an ok or partial
	// matching result against the other systems, its place as the Systems
	// screen ranks it and the number of results compared. Score is nil
	// where the suite's rules give none. Metric names the score: combined,
	// or hot under searchbench scoring.
	Metric  string        `json:"metric"`
	Score   *float64      `json:"score"`
	Place   *int          `json:"place"`
	Of      *int          `json:"of"`
	Result  *string       `json:"result"`
	Machine *SuiteMachine `json:"machine"`
	Failure *string       `json:"failure"`
}

type RunSummary struct {
	RunRef
	Benchmarks         int      `json:"benchmarks"`
	BenchmarksExpected int      `json:"benchmarksExpected"`
	Previous           *RunRef  `json:"previous"`
	GeomeanPct         *float64 `json:"geomeanPct"`
	Faster             *int     `json:"faster"`
	Slower             *int     `json:"slower"`
	Failure            *string  `json:"failure"`
	HasLog             bool     `json:"hasLog"`
	// Suites has one figure per column of the run's repository; absent
	// for a repository without suite results.
	Suites []SuiteFigure `json:"suites,omitempty"`
}

// GET /api/v1/runs/{ref}

type RunDetail struct {
	Repo        Repository     `json:"repo"`
	Run         RunMeta        `json:"run"`
	Previous    *RunRef        `json:"previous"`
	Summary     *RunComparison `json:"summary"`
	Packages    []PackageGroup `json:"packages"`
	CustomUnits []string       `json:"customUnits"`
	HistoryRuns []RunRef       `json:"historyRuns"`
	Log         []LogEntry     `json:"log"`
	// Suites has a figure for every suite and scale with results of the
	// run's revision, matched or not; absent without any.
	Suites []SuiteFigure `json:"suites,omitempty"`
}

type RunMeta struct {
	RunRef
	Tag                *string     `json:"tag"`
	CommitURL          *string     `json:"commitUrl"`
	Trigger            *string     `json:"trigger"`
	TriggeredBy        *string     `json:"triggeredBy"`
	Runner             RunnerInfo  `json:"runner"`
	Machine            MachineInfo `json:"machine"`
	Environment        Environment `json:"environment"`
	Go                 GoInfo      `json:"go"`
	GOMAXPROCS         int         `json:"gomaxprocs"`
	Flags              string      `json:"flags"`
	Count              int         `json:"count"`
	Command            string      `json:"command"`
	StartedAt          time.Time   `json:"startedAt"`
	FinishedAt         *time.Time  `json:"finishedAt"`
	DurationSec        *float64    `json:"durationSec"`
	Packages           int         `json:"packages"`
	Benchmarks         int         `json:"benchmarks"`
	BenchmarksExpected int         `json:"benchmarksExpected"`
	Failure            *string     `json:"failure"`
}

type RunnerInfo struct {
	Name string  `json:"name"`
	Note *string `json:"note"`
}

type MachineInfo struct {
	Type        *string `json:"type"`
	CPU         string  `json:"cpu"`
	Cores       int     `json:"cores"`
	MemoryBytes *int64  `json:"memoryBytes"`
}

// Environment is where a run or a suite result ran, and its identity
// (docs/suites.md, "Environment").
type Environment struct {
	ID          string  `json:"id"`
	Machine     string  `json:"machine"`
	Name        *string `json:"name"`
	MachineType *string `json:"machineType"`
	CPU         *string `json:"cpu"`
	Cores       *int    `json:"cores"`
	MemoryBytes *int64  `json:"memoryBytes"`
	OS          *string `json:"os"`
	Arch        *string `json:"arch"`
	Nodes       int     `json:"nodes"`
	OSVersion   *string `json:"osVersion"`
	Kernel      *string `json:"kernel"`
	Disk        *string `json:"disk"`
	Note        *string `json:"note"`
}

type GoInfo struct {
	Version string `json:"version"`
	GOOS    string `json:"goos"`
	GOARCH  string `json:"goarch"`
}

type RunComparison struct {
	Base      RunRef         `json:"base"`
	Alpha     float64        `json:"alpha"`
	Geomean   GeomeanChanges `json:"geomean"`
	Faster    int            `json:"faster"`
	Slower    int            `json:"slower"`
	Unchanged int            `json:"unchanged"`
}

type GeomeanChanges struct {
	SecPerOp    *float64 `json:"secPerOp"`
	BytesPerOp  *float64 `json:"bytesPerOp"`
	AllocsPerOp *float64 `json:"allocsPerOp"`
}

type PackageGroup struct {
	Pkg        string         `json:"pkg"`
	Files      []string       `json:"files"`
	GeomeanPct *float64       `json:"geomeanPct"`
	Faster     int            `json:"faster"`
	Slower     int            `json:"slower"`
	Benchmarks []BenchmarkRow `json:"benchmarks"`
}

type BenchmarkRow struct {
	Name        string        `json:"name"`
	Procs       int           `json:"procs"`
	N           int64         `json:"n"`
	Samples     int           `json:"samples"`
	SecPerOp    float64       `json:"secPerOp"`
	CIPct       *float64      `json:"ciPct"`
	BytesPerSec *float64      `json:"bytesPerSec"`
	BytesPerOp  *float64      `json:"bytesPerOp"`
	AllocsPerOp *float64      `json:"allocsPerOp"`
	Custom      []CustomValue `json:"custom"`
	Delta       *Delta        `json:"delta"`
	History     []*float64    `json:"history"`
	Src         *SourceLink   `json:"src"`
	Test        *SourceLink   `json:"test"`
	Profiles    []string      `json:"profiles"`
}

type CustomValue struct {
	Unit  string  `json:"unit"`
	Value float64 `json:"value"`
}

type LogEntry struct {
	Time    time.Time `json:"time"`
	Source  *string   `json:"source"`
	Message string    `json:"message"`
}

// GET /api/v1/runs/{ref}/benchmark?pkg=&name=

type BenchmarkDetail struct {
	Repo            Repository     `json:"repo"`
	Run             RunRef         `json:"run"`
	Previous        *RunRef        `json:"previous"`
	Pkg             string         `json:"pkg"`
	Name            string         `json:"name"`
	Procs           int            `json:"procs"`
	Parent          string         `json:"parent"`
	Sub             *string        `json:"sub"`
	Test            *SourceLink    `json:"test"`
	Measures        []FunctionLink `json:"measures"`
	CaseLine        *CaseLine      `json:"caseLine"`
	Loop            []string       `json:"loop"`
	InputBytes      *float64       `json:"inputBytes"`
	Command         string         `json:"command"`
	Stats           []MetricStat   `json:"stats"`
	Samples         int            `json:"samples"`
	VsPrevious      *VsPrevious    `json:"vsPrevious"`
	VsOldest        *VsOldest      `json:"vsOldest"`
	Siblings        []SiblingRow   `json:"siblings"`
	HistoryRuns     []RunRef       `json:"historyRuns"`
	History         []HistoryPoint `json:"history"`
	Steps           []HistoryStep  `json:"steps"`
	Distributions   []Distribution `json:"distributions"`
	Output          string         `json:"output"`
	Source          *SourceSnippet `json:"source"`
	Profiles        []string       `json:"profiles"`
	GitHubSearchURL *string        `json:"githubSearchUrl"`
}

type CaseLine struct {
	Text string     `json:"text"`
	Link SourceLink `json:"link"`
}

type VsPrevious struct {
	Run   RunRef  `json:"run"`
	Delta Delta   `json:"delta"`
	P     float64 `json:"p"`
	N     int     `json:"n"`
}

type VsOldest struct {
	Run   RunRef `json:"run"`
	Delta Delta  `json:"delta"`
}

type Distribution struct {
	Unit string    `json:"unit"`
	Base []float64 `json:"base"`
	Head []float64 `json:"head"`
}

type FunctionLink struct {
	Name  string      `json:"name"`
	Short string      `json:"short"`
	Link  *SourceLink `json:"link"`
}

type MetricStat struct {
	Unit   string   `json:"unit"`
	Median float64  `json:"median"`
	Lo     float64  `json:"lo"`
	Hi     float64  `json:"hi"`
	CIPct  *float64 `json:"ciPct"`
}

type SiblingRow struct {
	Name        string        `json:"name"`
	Sub         string        `json:"sub"`
	N           int64         `json:"n"`
	SecPerOp    float64       `json:"secPerOp"`
	CIPct       *float64      `json:"ciPct"`
	BytesPerSec *float64      `json:"bytesPerSec"`
	BytesPerOp  *float64      `json:"bytesPerOp"`
	AllocsPerOp *float64      `json:"allocsPerOp"`
	Custom      []CustomValue `json:"custom"`
	Delta       *Delta        `json:"delta"`
	P           *float64      `json:"p"`
	History     []*float64    `json:"history"`
}

type HistoryPoint struct {
	Run     RunRef              `json:"run"`
	Metrics map[string]Interval `json:"metrics"`
}

type Interval struct {
	Median float64 `json:"median"`
	Lo     float64 `json:"lo"`
	Hi     float64 `json:"hi"`
}

type HistoryStep struct {
	Ref       string       `json:"ref"`
	Pct       float64      `json:"pct"`
	Commits   []CommitInfo `json:"commits"`
	RangeSize int          `json:"rangeSize"`
}

type SourceSnippet struct {
	Link      SourceLink `json:"link"`
	StartLine int        `json:"startLine"`
	Lines     []string   `json:"lines"`
}

// GET /api/v1/runs/{ref}/source?path=&start=&end=

type SourceResponse struct {
	Link       SourceLink `json:"link"`
	StartLine  int        `json:"startLine"`
	Lines      []string   `json:"lines"`
	TotalLines int        `json:"totalLines"`
}

// GET /api/v1/runs/{ref}/profile?pkg=&name=&type=[&base=ref]

type ProfileResponse struct {
	Run       RunRef  `json:"run"`
	Base      *RunRef `json:"base"`
	Pkg       string  `json:"pkg"`
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	Unit      string  `json:"unit"`
	Total     int64   `json:"total"`
	BaseTotal *int64  `json:"baseTotal"`
	// Iterations and BaseIterations are the sums of b.N the two profiles
	// of a diff cover, 0 when unknown; base values are multiplied by
	// BaseScale (profile.BaseScale).
	Iterations     *int64            `json:"iterations"`
	BaseIterations *int64            `json:"baseIterations"`
	BaseScale      *float64          `json:"baseScale"`
	DurationNs     *int64            `json:"durationNs"`
	SampleHz       *int              `json:"sampleHz"`
	Runs           int               `json:"runs"`
	File           string            `json:"file"`
	DownloadURL    string            `json:"downloadUrl"`
	Functions      []ProfileFunction `json:"functions"`
	// Root is the FlameNode tree; profile.Node carries its JSON names.
	Root *profile.Node `json:"root"`
}

// GET /api/v1/suites/{suite}/results/{id}/queries/{query}/profile

type QueryProfile struct {
	Result      string            `json:"result"`
	Suite       string            `json:"suite"`
	Query       string            `json:"query"`
	Type        string            `json:"type"`
	Unit        string            `json:"unit"`
	Total       int64             `json:"total"`
	DurationNs  *int64            `json:"durationNs"`
	SampleHz    *int              `json:"sampleHz"`
	File        string            `json:"file"`
	DownloadURL string            `json:"downloadUrl"`
	Functions   []ProfileFunction `json:"functions"`
	Root        *profile.Node     `json:"root"`
}

type ProfileFunction struct {
	Name     string      `json:"name"`
	Short    string      `json:"short"`
	Pkg      string      `json:"pkg"`
	Link     *SourceLink `json:"link"`
	Origin   string      `json:"origin"`
	Flat     int64       `json:"flat"`
	Cum      int64       `json:"cum"`
	BaseFlat *int64      `json:"baseFlat"`
	BaseCum  *int64      `json:"baseCum"`
}

// GET /api/v1/runs/{ref}/profile/source?pkg=&name=&type=&func=

type ProfileSourceResponse struct {
	Function ProfileFunction `json:"function"`
	Link     SourceLink      `json:"link"`
	// Lines are the ProfileSourceResponse lines; profile.Line carries
	// their JSON names.
	Lines []profile.Line `json:"lines"`
}

// GET /api/v1/compare?base=&head=&metric=

type CompareResponse struct {
	Repo           Repository       `json:"repo"`
	Base           RunRef           `json:"base"`
	Head           RunRef           `json:"head"`
	Metric         string           `json:"metric"`
	Metrics        []string         `json:"metrics"`
	HigherIsBetter bool             `json:"higherIsBetter"`
	Alpha          float64          `json:"alpha"`
	Summary        CompareSummary   `json:"summary"`
	Packages       []ComparePackage `json:"packages"`
	Geomean        *CompareGeomean  `json:"geomean"`
	OnlyBase       []string         `json:"onlyBase"`
	OnlyHead       []string         `json:"onlyHead"`
	Range          string           `json:"range"`
	RangeURL       *string          `json:"rangeUrl"`
	Commits        []CommitInfo     `json:"commits"`
}

type CompareSummary struct {
	Benchmarks int      `json:"benchmarks"`
	GeomeanPct *float64 `json:"geomeanPct"`
	Faster     int      `json:"faster"`
	Slower     int      `json:"slower"`
	Unchanged  int      `json:"unchanged"`
}

type CompareGeomean struct {
	Base float64 `json:"base"`
	Head float64 `json:"head"`
	Pct  float64 `json:"pct"`
}

type ComparePackage struct {
	Pkg        string       `json:"pkg"`
	GeomeanPct *float64     `json:"geomeanPct"`
	Changed    int          `json:"changed"`
	Faster     int          `json:"faster"`
	Slower     int          `json:"slower"`
	Unchanged  int          `json:"unchanged"`
	Rows       []CompareRow `json:"rows"`
}

type CompareRow struct {
	Name     string      `json:"name"`
	Procs    int         `json:"procs"`
	Base     SampleStat  `json:"base"`
	Head     SampleStat  `json:"head"`
	Delta    Delta       `json:"delta"`
	P        float64     `json:"p"`
	Test     *SourceLink `json:"test"`
	Profiles []string    `json:"profiles"`
}

type SampleStat struct {
	Median float64   `json:"median"`
	CIPct  *float64  `json:"ciPct"`
	Values []float64 `json:"values"`
}

type CommitInfo struct {
	SHA     string    `json:"sha"`
	Short   string    `json:"short"`
	Subject string    `json:"subject"`
	Type    string    `json:"type"`
	Label   *string   `json:"label"`
	Date    time.Time `json:"date"`
	URL     *string   `json:"url"`
}

// GET /api/v1/search?q=&in=&repo=&scope=&limit=

type SearchResponse struct {
	Query        string         `json:"query"`
	Parsed       ParsedQuery    `json:"parsed"`
	Repositories []string       `json:"repositories"`
	Runs         []RunRef       `json:"runs"`
	Counts       SearchCounts   `json:"counts"`
	Benchmarks   []BenchmarkHit `json:"benchmarks"`
	Functions    []FunctionHit  `json:"functions"`
	Commits      []CommitHit    `json:"commits"`
	// Queries is absent, like Counts.Queries, when no repository in scope
	// has suite results; a pointer, so that no hits is an empty list.
	Queries *[]QueryHit `json:"queries,omitempty"`
}

// QueryHit is a suite query that matches, at the suite's default scale and
// machine.
type QueryHit struct {
	Repo    string       `json:"repo"`
	Suite   string       `json:"suite"`
	Query   string       `json:"query"`
	Title   string       `json:"title"`
	Text    string       `json:"text"`
	Detail  string       `json:"detail"`
	Ratio   *float64     `json:"ratio"`
	Matches []MatchRange `json:"matches"`
}

type ParsedQuery struct {
	Terms   []string      `json:"terms"`
	Filters []QueryFilter `json:"filters"`
	Error   *string       `json:"error"`
}

type QueryFilter struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type SearchCounts struct {
	Benchmarks int  `json:"benchmarks"`
	Functions  int  `json:"functions"`
	Commits    int  `json:"commits"`
	Queries    *int `json:"queries,omitempty"`
}

// MatchRange is [start, end) in UTF-16 units; search.Range encodes as a
// two-element array.
type MatchRange = search.Range

type BenchmarkHit struct {
	Pkg      string       `json:"pkg"`
	Name     string       `json:"name"`
	SecPerOp float64      `json:"secPerOp"`
	Delta    *Delta       `json:"delta"`
	Matches  []MatchRange `json:"matches"`
	Run      RunRef       `json:"run"`
}

type FunctionHit struct {
	Name       string         `json:"name"`
	Short      string         `json:"short"`
	Link       *SourceLink    `json:"link"`
	Benchmarks int            `json:"benchmarks"`
	MaxCumPct  *float64       `json:"maxCumPct"`
	Top        *BenchmarkName `json:"top"`
	Matches    []MatchRange   `json:"matches"`
	Run        RunRef         `json:"run"`
}

type BenchmarkName struct {
	Pkg  string `json:"pkg"`
	Name string `json:"name"`
}

type CommitHit struct {
	Commit  CommitInfo   `json:"commit"`
	Release *RunRef      `json:"release"`
	Before  *RunRef      `json:"before"`
	Matches []MatchRange `json:"matches"`
	Repo    string       `json:"repo"`
}

type APIError struct {
	Error string `json:"error"`
}

// GET /api/v1/suites[?repo=]

type SuitesResponse struct {
	Repositories []SuiteRepository `json:"repositories"`
}

type SuiteRepository struct {
	Repo   string       `json:"repo"`
	System *SuiteSystem `json:"system"`
	Suites []SuiteInfo  `json:"suites"`
}

type SuiteInfo struct {
	Key          string  `json:"key"`
	Title        string  `json:"title"`
	Dataset      *string `json:"dataset"`
	Methodology  *string `json:"methodology"`
	DefaultScale string  `json:"defaultScale"`
	// Scoring names the rules the suite is scored by: nsop, clickbench,
	// jsonbench or searchbench.
	Scoring  string         `json:"scoring"`
	Scales   []ScaleInfo    `json:"scales"`
	Machines []SuiteMachine `json:"machines"`
	Queries  []QueryInfo    `json:"queries"`
}

type ScaleInfo struct {
	Key  string `json:"key"`
	Rows int64  `json:"rows"`
}

type SuiteMachine struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Spec  *string `json:"spec"`
}

type QueryInfo struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Title *string `json:"title"`
	Kind  *string `json:"kind"`
}

type SuiteSystem struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Tags     []string `json:"tags"`
	Language *string  `json:"language"`
	Own      bool     `json:"own"`
}

type RevisionRef struct {
	Commit      *string `json:"commit"`
	ShortCommit *string `json:"shortCommit"`
	Tag         *string `json:"tag"`
	Version     *string `json:"version"`
	Ref         string  `json:"ref"`
	Run         *RunRef `json:"run"`
	Matched     bool    `json:"matched"`
}

type SuiteResult struct {
	ID          string       `json:"id"`
	System      string       `json:"system"`
	Version     string       `json:"version"`
	Revision    *RevisionRef `json:"revision"`
	Environment Environment  `json:"environment"`
	Date        string       `json:"date"`
	Status      string       `json:"status"`
	Failure     *string      `json:"failure"`
	Settings    *string      `json:"settings"`
	Source      SuiteSource  `json:"source"`
	Files       SuiteFiles   `json:"files"`
}

type SuiteSource struct {
	Kind    string  `json:"kind"`
	Format  string  `json:"format"`
	URL     *string `json:"url"`
	Scripts *string `json:"scripts"`
	License *string `json:"license"`
}

type SuiteFiles struct {
	Result   string  `json:"result"`
	Original *string `json:"original"`
	Log      *string `json:"log"`
}

type Cell struct {
	Value float64 `json:"value"`
	// Ratio is nil for a value that is not ranked (clickbench and jsonbench scoring).
	Ratio   *float64 `json:"ratio"`
	Best    bool     `json:"best"`
	Penalty bool     `json:"penalty"`
	// AttemptFailed is set on the penalty of a hot time missing because one
	// hot attempt failed while another succeeded (clickbench and jsonbench scoring).
	AttemptFailed bool `json:"attemptFailed"`
}

// GET /api/v1/suites/{suite}?repo=&scale=&machine=&systems=&types=&version=&second=

type SuiteView struct {
	Repo     string         `json:"repo"`
	Suite    SuiteInfo      `json:"suite"`
	Scale    ScaleInfo      `json:"scale"`
	Machine  SuiteMachine   `json:"machine"`
	Systems  []SuiteSystem  `json:"systems"`
	Versions []RevisionRef  `json:"versions"`
	Version  *string        `json:"version"`
	Second   *string        `json:"second"`
	Ranked   []RankedResult `json:"ranked"`
	Failed   []SuiteResult  `json:"failed"`
}

type RankedResult struct {
	Result  SuiteResult `json:"result"`
	Second  bool        `json:"second"`
	Load    *Cell       `json:"load"`
	Storage *Cell       `json:"storage"`
	Quality *Quality    `json:"quality"`
	// Cold and Hot hold a cell per query; null for a missing time that is no
	// term of the score (searchbench, clickbench and jsonbench scoring).
	Cold      map[string]*Cell `json:"cold"`
	Hot       map[string]*Cell `json:"hot"`
	Completed Completed        `json:"completed"`
	Scores    SuiteScores      `json:"scores"`
	Place     int              `json:"place"`
}

// Completed counts the queries with a time of each kind, of the suite's
// queries.
type Completed struct {
	Cold int `json:"cold"`
	Hot  int `json:"hot"`
	Of   int `json:"of"`
}

type Quality struct {
	Rows int64   `json:"rows"`
	Pct  float64 `json:"pct"`
}

// SuiteScores are null where the suite's rules give none (docs/suites.md,
// "Derived figures"); combined always under searchbench scoring.
type SuiteScores struct {
	Combined *float64 `json:"combined"`
	Cold     *float64 `json:"cold"`
	Hot      *float64 `json:"hot"`
	Load     *float64 `json:"load"`
	Storage  *float64 `json:"storage"`
}

// GET /api/v1/suites/{suite}/queries/{query}?repo=&scale=&machine=&version=

type QueryView struct {
	Repo        string              `json:"repo"`
	Suite       SuiteInfo           `json:"suite"`
	Query       QueryInfo           `json:"query"`
	Scale       ScaleInfo           `json:"scale"`
	Machine     SuiteMachine        `json:"machine"`
	Systems     []SuiteSystem       `json:"systems"`
	Texts       []QueryText         `json:"texts"`
	Rows        []QueryRow          `json:"rows"`
	History     []SuiteHistoryPoint `json:"history"`
	Measures    []MeasureInfo       `json:"measures"`
	FastestHot  *SystemValue        `json:"fastestHot"`
	FastestCold *SystemValue        `json:"fastestCold"`
	Insight     *QueryInsight       `json:"insight"`
}

type QueryText struct {
	System   string  `json:"system"`
	Language *string `json:"language"`
	Text     string  `json:"text"`
	Source   *string `json:"source"`
}

type QueryRow struct {
	Result SuiteResult `json:"result"`
	Cold   []*float64  `json:"cold"`
	Hot    []*float64  `json:"hot"`
	Best   *float64    `json:"best"`
	Ratio  *float64    `json:"ratio"`
	Error  *string     `json:"error"`
	Answer Answer      `json:"answer"`
}

type Answer struct {
	Rows  *int64  `json:"rows"`
	Check *string `json:"check"`
}

type SuiteHistoryPoint struct {
	Revision RevisionRef        `json:"revision"`
	Hot      *float64           `json:"hot"`
	Cold     *float64           `json:"cold"`
	Values   map[string]float64 `json:"values"`
}

type MeasureInfo struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Unit   string `json:"unit"`
	Better string `json:"better"`
}

type SystemValue struct {
	System string  `json:"system"`
	Value  float64 `json:"value"`
}

type QueryInsight struct {
	Result  string       `json:"result"`
	Stages  []SuiteStage `json:"stages"`
	Explain *string      `json:"explain"`
	Profile *string      `json:"profile"`
	// ProfileTypes are the sample types of the pprof file, as the type
	// parameter of Profile names them.
	ProfileTypes []string `json:"profileTypes"`
	Pprof        *string  `json:"pprof"`
}

type SuiteStage struct {
	Label   string  `json:"label"`
	Seconds float64 `json:"seconds"`
}
