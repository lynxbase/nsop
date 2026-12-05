// Types of the systems benchmarks: suites, systems, machines, scales, the
// runs of a system on a suite and what they measured. Values are in base
// units, as in the API types: seconds, bytes, counts.

import type { FlameNode, ProfileFunction } from '#lib/api/types.ts';

export type SuiteKey = 'jsonbench' | 'clickbench' | 'logbench' | 'searchbench';

export interface Suite {
	key: SuiteKey;
	label: string;
	/** What the rows of the dataset are, after their count: "Bluesky events as JSON". */
	dataset: string | null;
	/** Where the suite and its rules are described. */
	methodology: string | null;
	queries: QueryDef[];
}

export interface QueryDef {
	/** "q2", the URL segment. */
	key: string;
	/** "Q2" */
	label: string;
	/** "Events and distinct users by collection, creates only" */
	title: string;
	/** What kind of work the query does: "aggregation query". */
	kind: string;
	/** The query in each system's language, by system key; null where the system cannot express it. */
	texts: Record<string, string | null>;
}

export type SystemKind = 'column-oriented' | 'search' | 'time-series' | 'embedded';
export type SystemLanguage = 'Go' | 'C++' | 'Rust' | 'Java';

export interface System {
	key: string;
	name: string;
	kinds: SystemKind[];
	language: SystemLanguage;
	/** The language its queries are written in: "PPL", "SQL", "LogsQL". */
	queryLanguage: string;
	/** Where its query texts live; null when they are not published, and for LynxDB, whose texts are at the release shown. */
	querySource: string | null;
}

export interface Machine {
	key: string;
	/** "32 vCPU, 128 GiB, gp3 1.5 TB" */
	spec: string;
	vcpus: number;
}

export interface Scale {
	key: string;
	rows: number;
	/** "1 billion" */
	label: string;
}

export type SystemRunStatus = 'ok' | 'queued' | 'failed';

/** One system, at one version, on one suite, scale and machine. */
export interface SystemRun {
	suite: SuiteKey;
	scale: string;
	machine: string;
	system: string;
	/** The system's version; null while queued. */
	version: string | null;
	/** "as in JSONBench", or what differs from the suite's defaults. */
	settings: string;
	/** Day of the run, "2026-12-05"; null while queued. */
	date: string | null;
	/** The install, load and query scripts. */
	scripts: string;
	/** The results.json file; null without results or while it is not published. */
	results: string | null;
	/** The runner log; null before the run started or while it is not published. */
	log: string | null;
	status: SystemRunStatus;
	/** Why the run is queued or failed, in one line. */
	reason: string | null;
	/** own: run by the systems runner; imported: published results for the same suite, scale and machine. */
	source: { kind: 'own' } | { kind: 'imported'; from: string };
	/** Set when status is ok. */
	measurements: Measurements | null;
}

export interface Measurements {
	loadSec: number;
	storageBytes: number;
	/** Rows the system holds after the load, for data quality. */
	rows: number;
	/** By query key. */
	queries: Record<string, QueryRun>;
}

export interface QueryRun {
	/** The first run after dropping the page cache, in seconds. */
	cold: number;
	/** The three runs after it. */
	hot: [number, number, number];
	/** The answer compared with the reference result. */
	answer: { match: boolean; rows: number };
	/** Peak memory of the query; only LynxDB reports it. */
	memoryBytes?: number;
}

/** A share of LynxDB's time on a query, from explain analyze. */
export interface Stage {
	label: string;
	/** Percent of the query time. */
	pct: number;
}

/** What LynxDB wrote for one query of one release: explain analyze and the CPU profile. */
export interface QueryInsight {
	suite: SuiteKey;
	query: string;
	version: string;
	stages: Stage[];
	explain: string;
	profile: QueryProfile;
}

export interface QueryProfile {
	/** Wall time of the profiled run in seconds. */
	wallSec: number;
	/** Sum of all samples: CPU time in nanoseconds. */
	total: number;
	functions: ProfileFunction[];
	root: FlameNode;
	/** File name for go tool pprof: "q2.cpu.pprof". */
	file: string;
}

/**
 * A suite result of a LynxDB release that the fixture holds only as its
 * score, without the matrix behind it.
 */
export type SuiteSummary = { suite: SuiteKey; version: string } & (
	{ state: 'ok'; score: number; place: number; of: number } | { state: 'queued' }
);
