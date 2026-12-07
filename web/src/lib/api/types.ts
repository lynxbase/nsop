// The JSON the Go server returns under /api/v1. internal/api holds the Go
// side of every type here; change both together.
//
// Conventions:
// - Values are in base units (seconds, bytes, counts), never scaled.
// - Percentages are numbers where 1 means 1%.
// - Dates are RFC 3339 strings.
// - A missing value is null, never 0 or an empty string.

export type RunKind = 'release' | 'nightly' | 'commit';
export type RunStatus = 'queued' | 'running' | 'ok' | 'partial' | 'failed';

/** Identity of a run, enough to label and link it. */
export interface RunRef {
	/** Store id, "20261205T174702Z-e394d3a". */
	id: string;
	/**
	 * The version for a release ("26.12.2.9"), the short commit for anything
	 * else ("3e1d0a2"), or the id when that names another run. The server
	 * also accepts the tag, a full hash and "latest", each optionally with
	 * "@" and an environment ID.
	 */
	ref: string;
	kind: RunKind;
	/** "26.12.2.9" for a release, otherwise null. */
	version: string | null;
	/** "26.12.2.9", "main @ 3e1d0a2". */
	label: string;
	commit: string;
	shortCommit: string;
	branch: string | null;
	/** Release date for a release, start of the run otherwise. */
	date: string;
	status: RunStatus;
	/** Slug of the run's repository: "lynxbase/lynxdb". */
	repo: string;
	/** ID of the environment the run measured in. Runs compare only with runs of their environment. */
	environmentId: string;
	/** What URLs carry to name the run: "26.12.2.9@dc4942fac865", or the id. */
	address: string;
}

/**
 * A change of head against base. pct is (head / base - 1) * 100; it is null
 * when the base median is zero and the head median is not (benchstat prints
 * "?"). significant is false when the Mann-Whitney U test gives p >= alpha;
 * the UI then shows "~".
 */
export interface Delta {
	pct: number | null;
	significant: boolean;
}

export interface RepoInfo {
	module: string;
	/** "lynxbase/lynxdb"; null when the runs name no GitHub repository. */
	github: string | null;
	/** "https://github.com/lynxbase/lynxdb"; null when github is. */
	url: string | null;
}

/** A repository with runs in the store. */
export interface Repository extends RepoInfo {
	/** What the site shows and the repo parameter carries: "lynxbase/lynxdb". */
	slug: string;
	/** Runs in the store. */
	runs: number;
	/** Start of its newest run. */
	lastRunAt: string;
	/** The environments its runs measured in, in the order they first appeared. */
	environments: RepoEnvironment[];
}

/** An environment runs of a repository measured in. */
export interface RepoEnvironment {
	id: string;
	/** Runs of the repository in the environment. */
	runs: number;
	/** The environment of its newest run. */
	environment: EnvironmentInfo;
}

/** A place in a source file at the run's commit. */
export interface SourceLink {
	/** Source path as stored: "github.com/lynxbase/lynxdb/pkg/vec/hash.go", "runtime/proc.go". */
	path: string;
	/** Short form for display: "hash.go". */
	file: string;
	line: number;
	endLine: number | null;
	/** GitHub (or go.dev for the standard library) at the exact commit and line; null when unknown. */
	url: string | null;
}

// GET /api/v1/runs

export interface RunsResponse {
	/** Every repository with runs, most recently active first. */
	repositories: Repository[];
	/** Slugs of the repositories whose runs follow: those of the repo parameter, else the 20 most recently active. */
	shown: string[];
	/** Newest first. */
	runs: RunSummary[];
	/** One column per suite of the repositories shown; absent when none has suite results. */
	suites?: SuiteColumn[];
}

export interface SuiteColumn {
	repo: string;
	suite: string;
	title: string;
	/** The default scale: "1000m". */
	scale: string;
}

export interface RunSummary extends RunRef {
	/** Benchmarks with results. */
	benchmarks: number;
	/** Benchmarks the runner found; larger than benchmarks for a partial run. */
	benchmarksExpected: number;
	/**
	 * The run the summary compares with: the release before a release, the
	 * night before a nightly, and for a commit run the newest release at an
	 * earlier commit, never a release of its own commit.
	 */
	previous: RunRef | null;
	/** Geomean sec/op change against previous, in percent; null when there is nothing to compare. */
	geomeanPct: number | null;
	faster: number | null;
	slower: number | null;
	/** One line for a failed or partial run. */
	failure: string | null;
	hasLog: boolean;
	/** One per column of the run's repository, in order; absent for a repository without suite results. */
	suites?: SuiteFigure[];
}

export interface SuiteFigure {
	suite: string;
	/** The suite's title: "JSONBench". */
	title: string;
	scale: string;
	state: 'ok' | 'partial' | 'failed' | 'other-environment' | 'not-run';
	/** The score that places results: hot under searchbench scoring, which has no combined score. */
	metric: 'combined' | 'hot';
	/** That score, place and results compared of an ok or partial result; null otherwise, and the score where the rules give none. */
	score: number | null;
	place: number | null;
	of: number | null;
	/** The result shown and its machine; null for not-run. */
	result: string | null;
	machine: MachineInfo | null;
	failure: string | null;
}

// GET /api/v1/runs/{ref}

export interface RunDetail {
	repo: Repository;
	run: RunMeta;
	previous: RunRef | null;
	/** Against previous; null when there is none. */
	summary: RunComparison | null;
	packages: PackageGroup[];
	/** Units of custom metrics in the run, e.g. ["values"]. */
	customUnits: string[];
	/** Refs of the releases the history columns cover, oldest first, ending at this run. */
	historyRuns: RunRef[];
	log: LogEntry[];
	/** Every suite and scale with results of the run's revision, matched or not; absent without any. */
	suites?: SuiteFigure[];
}

/** Where a run or a suite result ran (docs/suites.md, "Environment"). */
export interface EnvironmentInfo {
	/** 12 hex digits; equal IDs mean the same environment. */
	id: string;
	/** What systems are compared on: the machine type, else the name, else the ID. */
	machine: string;
	name: string | null;
	machineType: string | null;
	cpu: string | null;
	cores: number | null;
	memoryBytes: number | null;
	os: string | null;
	arch: string | null;
	nodes: number;
	osVersion: string | null;
	kernel: string | null;
	disk: string | null;
	note: string | null;
}

export interface RunMeta extends RunRef {
	tag: string | null;
	/** null without a GitHub name, as every GitHub link. */
	commitUrl: string | null;
	trigger: string | null;
	triggeredBy: string | null;
	runner: { name: string; note: string | null };
	machine: { type: string | null; cpu: string; cores: number; memoryBytes: number | null };
	/** Recorded by the run, or derived from machine and go for runs that predate it. */
	environment: EnvironmentInfo;
	go: { version: string; goos: string; goarch: string };
	gomaxprocs: number;
	/** "-benchtime 1s -count 10 -benchmem" */
	flags: string;
	count: number;
	/** go test command of the whole run, for the title row. */
	command: string;
	startedAt: string;
	finishedAt: string | null;
	durationSec: number | null;
	packages: number;
	benchmarks: number;
	benchmarksExpected: number;
	failure: string | null;
}

export interface RunComparison {
	base: RunRef;
	alpha: number;
	/** Geomean change in percent per metric; null when the metric is absent. */
	geomean: { secPerOp: number | null; bytesPerOp: number | null; allocsPerOp: number | null };
	faster: number;
	slower: number;
	unchanged: number;
}

export interface PackageGroup {
	/** Import path below the module root: "pkg/colstore/tokenfilter". */
	pkg: string;
	/** Test files that declare its benchmarks: ["phrase_test.go"]. */
	files: string[];
	/** Geomean sec/op change against previous in percent. */
	geomeanPct: number | null;
	faster: number;
	slower: number;
	benchmarks: BenchmarkRow[];
}

export interface BenchmarkRow {
	/** "BenchmarkPhrase/phrase", no -procs suffix. */
	name: string;
	procs: number;
	/** Median b.N. */
	n: number;
	/** Samples of the benchmark in this run (go test -count). */
	samples: number;
	/** Median seconds per op. */
	secPerOp: number;
	/** Half-width of the 95% confidence interval in percent of the median; null with too few samples. */
	ciPct: number | null;
	bytesPerSec: number | null;
	bytesPerOp: number | null;
	allocsPerOp: number | null;
	custom: { unit: string; value: number }[];
	/**
	 * sec/op against previous, the only metric the run compares (/compare with
	 * metric gives the others); null when the benchmark is new.
	 */
	delta: Delta | null;
	/** Median sec/op in each of RunDetail.historyRuns; null where the benchmark did not exist. */
	history: (number | null)[];
	/** The function under test: the first of BenchmarkDetail.measures. */
	src: SourceLink | null;
	/** The Benchmark function. */
	test: SourceLink | null;
	profiles: ProfileType[];
}

export interface LogEntry {
	time: string;
	/** runner, git, build or a package path; null for text before the first event. */
	source: string | null;
	message: string;
}

// GET /api/v1/runs/{ref}/benchmark?pkg=&name=

export interface BenchmarkDetail {
	repo: Repository;
	run: RunRef;
	previous: RunRef | null;
	pkg: string;
	name: string;
	procs: number;
	/** Top-level function, "BenchmarkPhrase". */
	parent: string;
	/** Sub-benchmark path after the parent, "phrase"; null for a benchmark without sub-benchmarks. */
	sub: string | null;
	test: SourceLink | null;
	/** Functions under test, outermost first: the call chain below the benchmark's timed loop in the CPU profile. */
	measures: FunctionLink[];
	/** The line of the test table that declares this sub-benchmark, when one is found. */
	caseLine: { text: string; link: SourceLink } | null;
	/** How the loop is written: ["for b.Loop()", "b.SetBytes", "b.ReportMetric(values)"]. */
	loop: string[];
	/** Bytes per op, from b.SetBytes; null without it. */
	inputBytes: number | null;
	/** Command that reproduces this benchmark with a CPU profile. */
	command: string;
	/** One entry per unit, sec/op first. */
	stats: MetricStat[];
	samples: number;
	vsPrevious: { run: RunRef; delta: Delta; p: number; n: number } | null;
	/** Against the oldest release in history that has this benchmark. */
	vsOldest: { run: RunRef; delta: Delta } | null;
	/** Sub-benchmarks of the same parent, this one included. Empty without sub-benchmarks. */
	siblings: SiblingRow[];
	/** Refs for SiblingRow.history, oldest first. */
	historyRuns: RunRef[];
	/** Releases oldest first, ending at this run. */
	history: HistoryPoint[];
	steps: HistoryStep[];
	/** Samples of the run and of previous, per unit. */
	distributions: { unit: string; base: number[] | null; head: number[] }[];
	/** go test output of the call that produced this benchmark. */
	output: string;
	/** Code of the Benchmark function. */
	source: SourceSnippet | null;
	profiles: ProfileType[];
	githubSearchUrl: string | null;
}

export interface FunctionLink {
	/** Full symbol. */
	name: string;
	/** "tokenfilter.Pattern.AppendMatches", "tokenfilter.(*phrase).appendMatches". */
	short: string;
	link: SourceLink | null;
}

export interface MetricStat {
	/** "sec/op", "B/s", "B/op", "allocs/op" or a custom unit. */
	unit: string;
	median: number;
	lo: number;
	hi: number;
	ciPct: number | null;
}

export interface SiblingRow {
	name: string;
	sub: string;
	n: number;
	secPerOp: number;
	ciPct: number | null;
	bytesPerSec: number | null;
	bytesPerOp: number | null;
	allocsPerOp: number | null;
	custom: { unit: string; value: number }[];
	delta: Delta | null;
	p: number | null;
	history: (number | null)[];
}

export interface HistoryPoint {
	run: RunRef;
	/** Per unit; a unit is absent where the run does not have it. */
	metrics: Record<string, { median: number; lo: number; hi: number }>;
}

/** A significant change of sec/op between two neighbouring points of history. */
export interface HistoryStep {
	/** Ref of the run where the new level starts. */
	ref: string;
	pct: number;
	/** Commits of the range that touched files in the benchmark's CPU profile; all commits of the range when none did. */
	commits: CommitInfo[];
	/** Commits in the range in total. */
	rangeSize: number;
}

export interface SourceSnippet {
	link: SourceLink;
	startLine: number;
	lines: string[];
}

// GET /api/v1/runs/{ref}/source?path=&start=&end=

export interface SourceResponse {
	link: SourceLink;
	startLine: number;
	lines: string[];
	/** Lines in the whole file. */
	totalLines: number;
}

// GET /api/v1/runs/{ref}/profile?pkg=&name=&type=[&base=ref]

export type ProfileType = 'cpu' | 'alloc_space' | 'alloc_objects' | 'inuse_space' | 'mutex';

export interface ProfileResponse {
	run: RunRef;
	/** Set when the request named a base; every base* field below is then filled. */
	base: RunRef | null;
	pkg: string;
	name: string;
	type: ProfileType;
	/** "nanoseconds", "bytes" or "count". */
	unit: string;
	/** Sum of all samples. */
	total: number;
	baseTotal: number | null;
	/**
	 * Iterations the profiles of a diff cover: the sum of b.N over the benchmark's samples in head
	 * and in base; 0 when the run's results do not say. Null without a base.
	 */
	iterations: number | null;
	baseIterations: number | null;
	/**
	 * Factor every base value (baseTotal, baseFlat, baseCum, bv, bs) was multiplied by so that both
	 * sides stand for the same number of iterations: iterations / baseIterations. 1 when either
	 * count is 0 and for inuse_space. Null without a base.
	 */
	baseScale: number | null;
	/** Wall time the profile covers, in nanoseconds; null when the file does not say. */
	durationNs: number | null;
	/** Sampling rate in Hz for cpu; null otherwise. */
	sampleHz: number | null;
	/** go test -count of the run. */
	runs: number;
	/** File name to offer for download, "cpu.pprof". */
	file: string;
	downloadUrl: string;
	functions: ProfileFunction[];
	/**
	 * Call tree from the root, callers above callees. Children are sorted by the
	 * larger of v and bv, largest first, so that a diff keeps a callee the head
	 * lost; ties by f.
	 */
	root: FlameNode;
}

export interface ProfileFunction {
	/** Full symbol: "github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter.(*phrase).span". */
	name: string;
	/** Package qualified by its last path element: "tokenfilter.(*phrase).span". */
	short: string;
	/** Package for colour and legend: "tokenfilter", "internal/bytealg", "runtime". */
	pkg: string;
	/** Where the function starts; null when the profile has no file for it. */
	link: SourceLink | null;
	/** "repo" for the benchmarked module, "std" for the standard library, "dep" for a dependency. */
	origin: 'repo' | 'std' | 'dep';
	flat: number;
	cum: number;
	baseFlat: number | null;
	baseCum: number | null;
}

export interface FlameNode {
	/** Index into ProfileResponse.functions; -1 for the root. */
	f: number;
	/** Value of the node with its children. */
	v: number;
	/** Value of the node alone. */
	s: number;
	/** The same two values in the base profile, when comparing. */
	bv?: number;
	bs?: number;
	c?: FlameNode[];
}

// GET /api/v1/runs/{ref}/profile/source?pkg=&name=&type=&func=

export interface ProfileSourceResponse {
	function: ProfileFunction;
	link: SourceLink;
	lines: { n: number; flat: number; cum: number; text: string }[];
}

// GET /api/v1/compare?base=&head=&metric=

export interface CompareResponse {
	repo: Repository;
	base: RunRef;
	head: RunRef;
	/** Unit shown: "sec/op", "B/op", "allocs/op", "B/s" or a custom unit. */
	metric: string;
	/** Units either run has, in tab order. */
	metrics: string[];
	/** True for B/s: a larger value is the better one. */
	higherIsBetter: boolean;
	alpha: number;
	summary: {
		benchmarks: number;
		geomeanPct: number | null;
		faster: number;
		slower: number;
		unchanged: number;
	};
	packages: ComparePackage[];
	/** Geomean of base and of head over the benchmarks both have. */
	geomean: { base: number; head: number; pct: number } | null;
	/** Benchmarks only one side has, as "pkg name". */
	onlyBase: string[];
	onlyHead: string[];
	/** "8f35eee..f1c9b0c" */
	range: string;
	rangeUrl: string | null;
	/** Commits in base..head, newest first; null when head does not descend from base in the stored history. */
	commits: CommitInfo[] | null;
}

export interface ComparePackage {
	pkg: string;
	geomeanPct: number | null;
	/** faster + slower. */
	changed: number;
	/** Rows significantly better in the metric, and worse. */
	faster: number;
	slower: number;
	unchanged: number;
	rows: CompareRow[];
}

export interface CompareRow {
	name: string;
	procs: number;
	base: SampleStat;
	head: SampleStat;
	delta: Delta;
	p: number;
	test: SourceLink | null;
	profiles: ProfileType[];
}

export interface SampleStat {
	median: number;
	ciPct: number | null;
	values: number[];
}

export type CommitType = 'breaking' | 'feat' | 'perf' | 'fix' | 'other';

export interface CommitInfo {
	sha: string;
	short: string;
	/** Subject as in the changelog: prefix dropped, first letter upper case. */
	subject: string;
	type: CommitType;
	/** "Backward incompatible", "New feature", "Performance", "Bug fix"; null for other. */
	label: string | null;
	date: string;
	/** The commit on GitHub; null without a GitHub name. */
	url: string | null;
}

// GET /api/v1/search?q=&in=&repo=&scope=&limit=

/** Scopes of the Search screen; systems returns only suite queries. */
export type SearchScope = 'all' | 'benchmarks' | 'functions' | 'commits' | 'systems';

/** A matched part of a name as [start, end) in UTF-16 units. */
export type MatchRange = [number, number];

export interface SearchResponse {
	query: string;
	/** The query split into words and filters. */
	parsed: {
		terms: string[];
		/** suite keeps the queries of one suite and leaves out benchmarks, functions and commits. */
		filters: { key: 'repo' | 'pkg' | 'func' | 'is' | 'in' | 'suite' | 're'; value: string }[];
		error: string | null;
	};
	/** Slugs of the repositories in scope. */
	repositories: string[];
	/** The runs that were searched for benchmarks and functions, one per repository in scope. */
	runs: RunRef[];
	/** queries is absent when no repository in scope has suite results. */
	counts: { benchmarks: number; functions: number; commits: number; queries?: number };
	benchmarks: BenchmarkHit[];
	functions: FunctionHit[];
	commits: CommitHit[];
	/** Suite queries at their suite's default scale and machine; absent like counts.queries. */
	queries?: QueryHit[];
}

export interface BenchmarkHit {
	pkg: string;
	name: string;
	secPerOp: number;
	delta: Delta | null;
	matches: MatchRange[];
	/** The run the hit is in. */
	run: RunRef;
}

export interface FunctionHit {
	name: string;
	short: string;
	link: SourceLink | null;
	/** Benchmark profiles that hold the function; 0 for a function with no samples. */
	benchmarks: number;
	maxCumPct: number | null;
	/** The benchmark where it weighs most. */
	top: { pkg: string; name: string } | null;
	matches: MatchRange[];
	/** The run the hit is in. */
	run: RunRef;
}

export interface CommitHit {
	commit: CommitInfo;
	/** The release the commit first shipped in; null when it is in no release yet. */
	release: RunRef | null;
	/** The release before it, for the Compare link. */
	before: RunRef | null;
	matches: MatchRange[];
	/** Slug of the commit's repository. */
	repo: string;
}

// GET /api/v1/suites[?repo=<slug>,<slug>]

export interface SuitesResponse {
	/** Repositories with suite results, most recently measured first; empty when the store holds none. */
	repositories: SuiteRepository[];
}

export interface SuiteRepository {
	repo: string;
	/** The own system; null when the store holds only other systems' results of the repository. */
	system: SystemInfo | null;
	/** By key. */
	suites: SuiteInfo[];
}

export interface SuiteInfo {
	key: string;
	title: string;
	dataset: string | null;
	methodology: string | null;
	/** The declared default scale when it has results, else the scale of the newest result. */
	defaultScale: string;
	/** The rules the suite is scored by; nsop when the suite.json declares none. */
	scoring: 'nsop' | 'clickbench' | 'jsonbench' | 'searchbench';
	/** Scales and machines with at least one result, scales in declared order, machines by key. */
	scales: ScaleInfo[];
	machines: MachineInfo[];
	queries: QueryInfo[];
}

export interface ScaleInfo {
	key: string;
	rows: number;
}

export interface MachineInfo {
	/** "m6i.8xlarge"; what the machine parameter carries. */
	key: string;
	/** What to show: the key, or for a machine without a type or name, whose key is an ID, "Apple M4 Pro, 12 cores, 24 GiB". */
	label: string;
	/** "32 cores, 125 GiB, gp3 1.5 TB"; null when no result records more than the type. */
	spec: string | null;
}

export interface QueryInfo {
	key: string;
	/** "Q2" */
	label: string;
	title: string | null;
	kind: string | null;
}

export interface SystemInfo {
	key: string;
	name: string;
	tags: string[];
	/** The language of its query texts: "PPL", "SQL"; null when the suite keeps no texts of it. */
	language: string | null;
	own: boolean;
}

/** The revision of an own result. */
export interface RevisionRef {
	commit: string | null;
	shortCommit: string | null;
	tag: string | null;
	version: string | null;
	/** What the version and second parameters carry: the version, else the short commit, else the tag. */
	ref: string;
	/** The newest run of the repository at this revision in the result's environment, else in any environment. */
	run: RunRef | null;
	/** Whether that run is in the result's environment, so the figure is shown next to it. */
	matched: boolean;
}

export type SuiteStatus = 'ok' | 'partial' | 'failed';

export interface SuiteResult {
	/** "20261205-jsonbench-lynxdb-1000m-fc37cc5e" */
	id: string;
	system: string;
	/** The version measured; for another system's result that records none, its date. */
	version: string;
	revision: RevisionRef | null;
	environment: EnvironmentInfo;
	date: string;
	status: SuiteStatus;
	failure: string | null;
	settings: string | null;
	source: {
		kind: 'run' | 'import';
		format: 'nsop' | 'clickbench' | 'jsonbench';
		url: string | null;
		/** The recorded source.scripts, else for a result nsop ran the suite's directory at its commit on GitHub. */
		scripts: string | null;
		license: string | null;
	};
	/** Paths of the result's files, starting with /api/v1. */
	files: { result: string; original: string | null; log: string | null };
}

/** A value and its ratio to the best value of its row. */
export interface Cell {
	value: number;
	/** Null for a value clickbench or jsonbench scoring does not rank. */
	ratio: number | null;
	best: boolean;
	/** The value is the penalty of a missing time. */
	penalty: boolean;
	/** clickbench, jsonbench: the hot time is missing because one hot attempt failed while another succeeded. */
	attemptFailed: boolean;
}

// GET /api/v1/suites/{suite}?repo=&scale=&machine=&systems=&types=&version=&second=
// scale and machine default to the suite's default scale and the machine of the newest own result there;
// systems and types are comma-separated keys and tags (empty: all); version and second are revision refs.

export interface SuiteView {
	repo: string;
	suite: SuiteInfo;
	scale: ScaleInfo;
	machine: MachineInfo;
	/** Every system with a result at the scale and machine, before the filters, own system first, then by name. */
	systems: SystemInfo[];
	/** Revisions of the own system with a result at the scale and machine, newest first. */
	versions: RevisionRef[];
	/** The ref of the own row; null without an own result here. */
	version: string | null;
	second: string | null;
	/** ok and partial results after the filters, in the order of place. */
	ranked: RankedResult[];
	/** failed results after the filters. */
	failed: SuiteResult[];
}

export interface RankedResult {
	result: SuiteResult;
	/** The own row picked with second. */
	second: boolean;
	load: Cell | null;
	storage: Cell | null;
	/** load.rows against scale.rows; null without load.rows. */
	quality: { rows: number; pct: number } | null;
	/** By query key; null for a missing time that is no term of the score (searchbench, clickbench, jsonbench). */
	cold: Record<string, Cell | null>;
	hot: Record<string, Cell | null>;
	/** Queries with a time of each kind, of the suite's queries. */
	completed: { cold: number; hot: number; of: number };
	/** Null where the suite's rules give none; combined always under searchbench. */
	scores: {
		combined: number | null;
		cold: number | null;
		hot: number | null;
		load: number | null;
		storage: number | null;
	};
	/** By the combined score; under searchbench by the hot score after the completed hot queries. 0 for the second row. */
	place: number;
}

// GET /api/v1/suites/{suite}/queries/{query}?repo=&scale=&machine=&version=

export interface QueryView {
	repo: string;
	suite: SuiteInfo;
	query: QueryInfo;
	scale: ScaleInfo;
	machine: MachineInfo;
	/** The systems the other fields name by key: those of SuiteView.systems, then those with results elsewhere that only a text names. */
	systems: SystemInfo[];
	/** From the suite.json of the own result shown, own system first. */
	texts: QueryText[];
	/** ok and partial results with the query, fastest best hot attempt first. */
	rows: QueryRow[];
	/** Own results at the scale and machine, one per revision, oldest first. */
	history: SuiteHistoryPoint[];
	/** Measures of scope query that the history can show, such as peak memory. */
	measures: { key: string; title: string; unit: string; better: 'lower' | 'higher' }[];
	fastestHot: { system: string; value: number } | null;
	fastestCold: { system: string; value: number } | null;
	insight: QueryInsight | null;
}

export interface QueryText {
	system: string;
	language: string | null;
	text: string;
	/** The own text's file on GitHub where the suite's files are, as the scripts link says, or the system's declared source; null when neither is known. */
	source: string | null;
}

export interface QueryRow {
	result: SuiteResult;
	cold: (number | null)[];
	hot: (number | null)[];
	/** Best hot attempt; null when none succeeded. */
	best: number | null;
	/** best against the fastest result's. */
	ratio: number | null;
	error: string | null;
	answer: { rows: number | null; check: 'match' | 'mismatch' | null };
}

export interface SuiteHistoryPoint {
	revision: RevisionRef;
	hot: number | null;
	cold: number | null;
	values: Record<string, number>;
}

export interface QueryInsight {
	result: string;
	stages: { label: string; seconds: number }[];
	/** Path of the explain text, starting with /api/v1; null without one. */
	explain: string | null;
	/** Path of the profile view of the query, starting with /api/v1; null without a profile. */
	profile: string | null;
	/** The sample types of the pprof file, the type values of profile; cpu, the default, first when there. Empty without a profile. */
	profileTypes: ProfileType[];
	/** Path of the pprof file, starting with /api/v1; null without one. */
	pprof: string | null;
}

// GET /api/v1/suites/{suite}/results/{id}/queries/{query}/profile?type=
// The view QueryInsight.profile names, as GET /api/v1/runs/{ref}/profile gives it for a benchmark.

export interface QueryProfile {
	result: string;
	suite: string;
	query: string;
	type: ProfileType;
	/** "nanoseconds", "bytes" or "count". */
	unit: string;
	total: number;
	durationNs: number | null;
	sampleHz: number | null;
	/** The profile's path in the result directory. */
	file: string;
	/** Path of the pprof file, starting with /api/v1. */
	downloadUrl: string;
	functions: ProfileFunction[];
	root: FlameNode;
}

// GET /api/v1/suites/{suite}/results/{id}/{path}: a file of a result directory, such as result.json,
// original.json, log.txt or files/q2.explain.txt.
// POST /api/v1/suites/results: imports a gzip tar of a result directory, as POST /api/v1/runs does a bundle.

export interface QueryHit {
	repo: string;
	suite: string;
	query: string;
	/** "JSONBench Q2" */
	title: string;
	/** The own system's text on one line, shortened. */
	text: string;
	/** "aggregation query · 1000m · m6i.8xlarge" */
	detail: string;
	/** The own system's best hot attempt against the fastest system's; null without an own result. */
	ratio: number | null;
	/** Ranges in title. */
	matches: MatchRange[];
}

export interface ApiError {
	error: string;
}
