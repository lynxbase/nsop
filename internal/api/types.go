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
	Benchmarks int `json:"benchmarks"`
	Functions  int `json:"functions"`
	Commits    int `json:"commits"`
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
