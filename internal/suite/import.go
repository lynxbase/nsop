package suite

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// ImportOptions say what a published result file of another benchmark does
// not: which repository and suite it is imported into, and the facts the
// operator adds.
type ImportOptions struct {
	// Repository is the slug of the repository whose suite the result
	// joins. Required.
	Repository string
	// Suite is the suite's key; empty means the format's name,
	// "clickbench" or "jsonbench".
	Suite string
	// System is the system's key; empty means its name in the file,
	// lowercased, with runs of other characters than letters and digits
	// replaced by '-': "Apache Doris" becomes "apache-doris".
	System string
	// SystemName replaces the system's name in the file.
	SystemName string
	// SystemVersion is used when the file names no version.
	SystemVersion string
	// Scale replaces the scale the file implies.
	Scale *Scale
	// QueryKeys name the queries in the order of the file; empty means q1
	// to qN.
	QueryKeys []string
	// URL is where the file was published.
	URL string
	// License is the SPDX identifier of the file's licence; empty means
	// CC-BY-NC-SA-4.0, the licence of ClickBench and JSONBench.
	License string
}

// OriginalFile is the name under which an import keeps the imported file in
// the result directory.
const OriginalFile = "original.json"

// ClickBenchScale is the dataset of ClickBench: the hits table.
var ClickBenchScale = Scale{Key: "100m", Rows: 99_997_497}

// Measures that ClickBench results hold beyond the built-in ones.
var (
	measureConcurrentQPS = Measure{Key: "concurrentQps", Title: "Concurrent queries per second",
		Unit: "per-second", Better: "higher", Scope: "result"}
	measureConcurrentErrors = Measure{Key: "concurrentErrorRatio", Title: "Errors under concurrent load",
		Unit: "ratio", Better: "lower", Scope: "result"}
	measureStartup = Measure{Key: "startupSeconds", Title: "Startup time",
		Unit: "seconds", Better: "lower", Scope: "result"}
)

// clickBenchFile is a result file of github.com/ClickHouse/ClickBench,
// <system>/results/<YYYYMMDD>/<machine>.json.
type clickBenchFile struct {
	System               string       `json:"system"`
	Version              string       `json:"version"`
	Date                 string       `json:"date"`
	Machine              string       `json:"machine"`
	ClusterSize          int          `json:"cluster_size"`
	Proprietary          string       `json:"proprietary"`
	Hardware             string       `json:"hardware"`
	Tuned                string       `json:"tuned"`
	Tags                 []string     `json:"tags"`
	LoadTime             *float64     `json:"load_time"`
	DataSize             *int64       `json:"data_size"`
	ConcurrentQPS        *float64     `json:"concurrent_qps"`
	ConcurrentErrorRatio *float64     `json:"concurrent_error_ratio"`
	StartupTime          *float64     `json:"startup_time"`
	Comment              string       `json:"comment"`
	Result               [][]*float64 `json:"result"`
	Error                string       `json:"error"`
}

// ImportClickBench converts a ClickBench result file. The first time of a
// query is its cold attempt and the others are hot; a null is a failed
// attempt. A file with an error field is a failed result.
func ImportClickBench(data []byte, opt ImportOptions) (*Result, error) {
	var f clickBenchFile
	ignored, err := decodeUpstream(data, &f)
	if err != nil {
		return nil, fmt.Errorf("clickbench: %w", err)
	}
	r, err := newImport("clickbench", opt, f.System, f.Version, f.Date, f.Error, ignored)
	if err != nil {
		return nil, fmt.Errorf("clickbench: %w", err)
	}
	r.Scale = ClickBenchScale
	if opt.Scale != nil {
		r.Scale = *opt.Scale
	}
	r.Environment.MachineType, r.Environment.Disk = splitMachine(f.Machine)
	r.Environment.Nodes = f.ClusterSize
	r.System.Tags = f.Tags
	r.System.Hardware = f.Hardware
	var p problems
	r.System.Proprietary = yesNo(&p, "proprietary", f.Proprietary)
	r.System.Tuned = yesNo(&p, "tuned", f.Tuned)
	r.Notes = f.Comment
	if f.LoadTime != nil {
		r.Load = &Load{Seconds: f.LoadTime}
	}
	if f.DataSize != nil {
		r.Storage = &Storage{Bytes: f.DataSize}
	}
	for _, v := range []struct {
		m Measure
		v *float64
	}{{measureConcurrentQPS, f.ConcurrentQPS}, {measureConcurrentErrors, f.ConcurrentErrorRatio}, {measureStartup, f.StartupTime}} {
		if v.v != nil {
			r.Measures = append(r.Measures, v.m)
			if r.Values == nil {
				r.Values = make(map[string]float64)
			}
			r.Values[v.m.Key] = *v.v
		}
	}
	r.Queries = queriesOf(&p, f.Result, opt.QueryKeys)
	if err := p.err(); err != nil {
		return nil, fmt.Errorf("clickbench: %w", err)
	}
	return r, r.Validate()
}

// jsonBenchFile is a result file of JSONBench: in
// github.com/ClickHouse/ClickBench, json/<system>/results/<YYYYMMDD>/<machine>_bluesky_<N>m.json,
// and in its first repository, github.com/ClickHouse/JSONBench,
// <system>/results/<machine>_bluesky_<N>m.json, which records data_size and
// index_size and no load time.
type jsonBenchFile struct {
	System             string       `json:"system"`
	Version            string       `json:"version"`
	OS                 string       `json:"os"`
	Date               string       `json:"date"`
	Machine            string       `json:"machine"`
	Proprietary        string       `json:"proprietary"`
	RetainsStructure   string       `json:"retains_structure"`
	Tags               []string     `json:"tags"`
	DatasetSize        *int64       `json:"dataset_size"`
	NumLoadedDocuments *int64       `json:"num_loaded_documents"`
	LoadTime           *float64     `json:"load_time"`
	TotalSize          *int64       `json:"total_size"`
	DataSize           *int64       `json:"data_size"`
	IndexSize          *int64       `json:"index_size"`
	Result             [][]*float64 `json:"result"`
	Error              string       `json:"error"`
}

// ImportJSONBench converts a JSONBench result file of either repository.
// The scale is the dataset size: 1000000000 documents is the scale 1000m.
func ImportJSONBench(data []byte, opt ImportOptions) (*Result, error) {
	var f jsonBenchFile
	ignored, err := decodeUpstream(data, &f)
	if err != nil {
		return nil, fmt.Errorf("jsonbench: %w", err)
	}
	r, err := newImport("jsonbench", opt, f.System, f.Version, f.Date, f.Error, ignored)
	if err != nil {
		return nil, fmt.Errorf("jsonbench: %w", err)
	}
	var p problems
	switch {
	case opt.Scale != nil:
		r.Scale = *opt.Scale
	case f.DatasetSize != nil && *f.DatasetSize > 0:
		r.Scale = Scale{Key: scaleKey(*f.DatasetSize), Rows: *f.DatasetSize}
	default:
		p.add("dataset_size", "missing; give the scale")
	}
	r.Environment.MachineType, r.Environment.Disk = splitMachine(f.Machine)
	r.Environment.OSVersion = f.OS
	if isLinux(f.OS) {
		r.Environment.OS = "linux"
	}
	r.System.Tags = f.Tags
	r.System.Proprietary = yesNo(&p, "proprietary", f.Proprietary)
	r.System.RetainsStructure = yesNo(&p, "retains_structure", f.RetainsStructure)
	if f.LoadTime != nil || f.NumLoadedDocuments != nil {
		r.Load = &Load{Seconds: f.LoadTime, Rows: f.NumLoadedDocuments}
	}
	if f.TotalSize != nil || f.DataSize != nil || f.IndexSize != nil {
		r.Storage = &Storage{Bytes: f.TotalSize, DataBytes: f.DataSize, IndexBytes: f.IndexSize}
	}
	r.Queries = queriesOf(&p, f.Result, opt.QueryKeys)
	if err := p.err(); err != nil {
		return nil, fmt.Errorf("jsonbench: %w", err)
	}
	return r, r.Validate()
}

// decodeUpstream decodes a published file into v and returns, sorted, the
// top-level fields v has no place for.
func decodeUpstream(data []byte, v any) ([]string, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return nil, err
	}
	known := jsonFields(reflect.TypeOf(v).Elem())
	var ignored []string
	for k := range top {
		if _, ok := known[k]; !ok {
			ignored = append(ignored, k)
		}
	}
	slices.Sort(ignored)
	return ignored, nil
}

// newImport fills what every import shares: identity, date, status and
// source.
func newImport(format string, opt ImportOptions, name, version, date, failure string, ignored []string) (*Result, error) {
	if opt.Repository == "" {
		return nil, fmt.Errorf("the repository to import into is not given")
	}
	key := opt.System
	if key == "" {
		key = systemKey(name)
	}
	if key == "" {
		return nil, fmt.Errorf("the file names no system; give its key")
	}
	if opt.SystemName != "" {
		name = opt.SystemName
	}
	if name == "" {
		name = key
	}
	if version == "" {
		version = opt.SystemVersion
	}
	suite := opt.Suite
	if suite == "" {
		suite = format
	}
	license := opt.License
	if license == "" {
		license = "CC-BY-NC-SA-4.0"
	}
	r := &Result{
		Schema:     SchemaVersion,
		Repository: opt.Repository,
		Suite:      suite,
		System:     System{Key: key, Name: name, Version: version},
		Date:       date,
		Status:     StatusOK,
		Source: Source{
			Kind:     SourceImport,
			Format:   format,
			URL:      opt.URL,
			Scripts:  scriptsOf(opt.URL),
			License:  license,
			Original: OriginalFile,
			Ignored:  ignored,
		},
		Queries: []QueryResult{},
	}
	if failure != "" {
		r.Status, r.Failure = StatusFailed, failure
	}
	return r, nil
}

// queriesOf converts the result rows of a published file: one row per
// query, the cold time first.
func queriesOf(p *problems, rows [][]*float64, keys []string) []QueryResult {
	if len(keys) > 0 && len(keys) != len(rows) {
		p.add("result", "has %d queries; %d query keys are given", len(rows), len(keys))
		return nil
	}
	qs := make([]QueryResult, 0, len(rows))
	for i, row := range rows {
		key := fmt.Sprintf("q%d", i+1)
		if len(keys) > 0 {
			key = keys[i]
		}
		if len(row) == 0 {
			p.add(index("result", i), "has no time")
			continue
		}
		q := QueryResult{Key: key, Cold: row[:1], Hot: row[1:]}
		if !q.measured() {
			q.Error = "no attempt succeeded in the published result"
		}
		qs = append(qs, q)
	}
	return qs
}

var nonKey = regexp.MustCompile(`[^a-z0-9]+`)

func systemKey(name string) string {
	return strings.Trim(nonKey.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// splitMachine splits "m6i.8xlarge, 10000gib gp3", as early JSONBench
// results write the machine, into the machine type and the disk.
func splitMachine(s string) (machineType, disk string) {
	t, d, _ := strings.Cut(s, ",")
	return strings.TrimSpace(t), strings.TrimSpace(d)
}

// scaleKey names a dataset size as the suites do: 1000000000 is "1000m".
func scaleKey(rows int64) string {
	if rows%1_000_000 == 0 {
		return fmt.Sprintf("%dm", rows/1_000_000)
	}
	return fmt.Sprint(rows)
}

// scriptsOf returns the directory above results/ of a published result
// file's URL, where the system's scripts are. A GitHub file URL becomes the
// URL of the directory: /blob/ is replaced by /tree/.
func scriptsOf(url string) string {
	dir, _, ok := strings.Cut(url, "/results/")
	if !ok {
		return ""
	}
	return strings.Replace(dir, "/blob/", "/tree/", 1)
}

func isLinux(os string) bool {
	os = strings.ToLower(os)
	for _, d := range []string{"linux", "ubuntu", "debian", "centos", "fedora", "red hat", "rhel", "rocky", "alma"} {
		if strings.Contains(os, d) {
			return true
		}
	}
	return false
}

func yesNo(p *problems, field, v string) *bool {
	var b bool
	switch v {
	case "":
		return nil
	case "yes":
		b = true
	case "no":
	default:
		p.add(field, "%q is not yes or no", v)
		return nil
	}
	return &b
}
