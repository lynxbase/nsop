// The systems benchmark results the Systems and Query screens show until the
// systems runner exists: JSONBench at 1000m rows on m6i.8xlarge, every
// system of the suite and four LynxDB releases. The other suites, scales and
// machines have no runs yet.

import { jsonbenchQueries } from './queries.ts';
import type { Machine, QueryRun, Scale, Suite, SuiteSummary, System, SystemRun } from './types.ts';

export const suites: Suite[] = [
	{
		key: 'jsonbench',
		label: 'JSONBench',
		dataset: 'Bluesky events as JSON',
		methodology: 'https://github.com/ClickHouse/JSONBench',
		queries: jsonbenchQueries
	},
	{
		key: 'clickbench',
		label: 'ClickBench',
		dataset: 'rows of web analytics',
		methodology: 'https://github.com/ClickHouse/ClickBench',
		queries: []
	},
	{ key: 'logbench', label: 'LogBench', dataset: null, methodology: null, queries: [] },
	{ key: 'searchbench', label: 'SearchBench', dataset: null, methodology: null, queries: [] }
];

export const scales: Scale[] = [
	{ key: '1m', rows: 1e6, label: '1 million' },
	{ key: '10m', rows: 1e7, label: '10 million' },
	{ key: '100m', rows: 1e8, label: '100 million' },
	{ key: '1000m', rows: 1e9, label: '1 billion' }
];

export const machines: Machine[] = [
	{ key: 'm6i.8xlarge', spec: '32 vCPU, 128 GiB, gp3 1.5 TB', vcpus: 32 },
	{ key: 'c7a.4xlarge', spec: '16 vCPU, 32 GiB, gp3 1.5 TB', vcpus: 16 },
	{ key: 'c6a.metal', spec: '192 vCPU, 384 GiB, gp3 1.5 TB', vcpus: 192 }
];

/** Slug of the repository whose releases the suites measure. */
export const repo = 'lynxbase/lynxdb';

/** The scale and machine every suite opens at. */
export const defaultScale = '1000m';
export const defaultMachine = 'm6i.8xlarge';

const jsonbench = 'https://github.com/ClickHouse/JSONBench';
const fork = 'https://github.com/lynxbase/ClickBench/tree/main/json';

/** A file of LynxDB's source at the release tag of version: v26.12.2.9-stable, v0.2.5. */
export function lynxdbSourceUrl(version: string, path: string): string {
	const tag = version.split('.').length === 4 ? `v${version}-stable` : `v${version}`;
	return `https://github.com/lynxbase/lynxdb/blob/${tag}/${path}`;
}

/** Where LynxDB's JSONBench queries are written, at the release shown. */
export function lynxdbQuerySource(version: string): string {
	return lynxdbSourceUrl(version, 'pkg/colstore/exec/jsonbench_test.go');
}

/** In the order of the System toggles. */
export const systems: System[] = [
	{
		key: 'lynxdb',
		name: 'LynxDB',
		kinds: ['column-oriented', 'search'],
		language: 'Go',
		queryLanguage: 'PPL',
		// Depends on the release shown: lynxdbQuerySource.
		querySource: null
	},
	{
		key: 'clickhouse',
		name: 'ClickHouse',
		kinds: ['column-oriented'],
		language: 'C++',
		queryLanguage: 'SQL',
		querySource: `${jsonbench}/tree/main/clickhouse`
	},
	{
		key: 'victorialogs',
		name: 'VictoriaLogs',
		kinds: ['time-series', 'search'],
		language: 'Go',
		queryLanguage: 'LogsQL',
		querySource: `${jsonbench}/tree/main/victorialogs`
	},
	{
		key: 'greptimedb',
		name: 'GreptimeDB',
		kinds: ['time-series'],
		language: 'Rust',
		queryLanguage: 'SQL',
		querySource: `${jsonbench}/tree/main/greptimedb`
	},
	{
		key: 'starrocks',
		name: 'StarRocks',
		kinds: ['column-oriented'],
		language: 'C++',
		queryLanguage: 'SQL',
		querySource: `${jsonbench}/tree/main/starrocks`
	},
	{
		key: 'doris',
		name: 'Apache Doris',
		kinds: ['column-oriented'],
		language: 'C++',
		queryLanguage: 'SQL',
		querySource: `${jsonbench}/tree/main/doris`
	},
	{
		key: 'elasticsearch',
		name: 'Elasticsearch',
		kinds: ['search'],
		language: 'Java',
		queryLanguage: 'ES|QL',
		querySource: `${jsonbench}/tree/main/elasticsearch`
	},
	{
		key: 'opensearch',
		name: 'OpenSearch',
		kinds: ['search'],
		language: 'Java',
		queryLanguage: 'DSL',
		querySource: `${fork}/opensearch`
	},
	{
		key: 'duckdb',
		name: 'DuckDB',
		kinds: ['embedded'],
		language: 'C++',
		queryLanguage: 'SQL',
		querySource: `${jsonbench}/tree/main/duckdb`
	},
	{
		key: 'serenedb',
		name: 'SereneDB',
		kinds: ['column-oriented', 'search'],
		language: 'C++',
		queryLanguage: 'SQL',
		querySource: null
	},
	{
		key: 'quickwit',
		name: 'Quickwit',
		kinds: ['search'],
		language: 'Rust',
		queryLanguage: 'DSL',
		querySource: `${fork}/quickwit`
	}
];

/** The order of the query-language toggles of the Query screen; the first five show before "more". */
export const languageOrder = [
	'lynxdb',
	'clickhouse',
	'victorialogs',
	'elasticsearch',
	'duckdb',
	'greptimedb',
	'starrocks',
	'doris',
	'opensearch',
	'serenedb',
	'quickwit'
];

const GiB = 2 ** 30;

/** Answer sizes of the JSONBench queries. */
const answerRows: Record<string, number> = { q1: 333, q2: 129, q3: 72, q4: 3, q5: 3 };

type Timing = Pick<QueryRun, 'cold' | 'hot' | 'memoryBytes'>;

function q(cold: number, hot: [number, number, number], memoryGiB?: number): Timing {
	return { cold, hot, memoryBytes: memoryGiB === undefined ? undefined : memoryGiB * GiB };
}

/** Measurements of a run whose answers all matched the reference result. */
function measured(
	loadSec: number,
	storageGiB: number,
	rows: number,
	timings: Record<string, Timing>
): SystemRun['measurements'] {
	const queries: Record<string, QueryRun> = {};
	for (const [key, t] of Object.entries(timings)) {
		queries[key] = { ...t, answer: { match: true, rows: answerRows[key] } };
	}
	return { loadSec, storageBytes: storageGiB * GiB, rows, queries };
}

interface RunInput {
	system: string;
	version: string | null;
	date: string | null;
	status?: SystemRun['status'];
	reason?: string;
	settings?: string;
	/** The fork has the run's results.json. */
	published?: boolean;
	measurements: SystemRun['measurements'];
}

/** A JSONBench run at 1000m on m6i.8xlarge. The fork publishes no runner log yet. */
function jsonbenchRun(r: RunInput): SystemRun {
	const status = r.status ?? 'ok';
	const results =
		r.published && status === 'ok' && r.date
			? `${fork.replace('/tree/', '/blob/')}/${r.system}/results/${r.date.replaceAll('-', '')}/m6i.8xlarge_bluesky_1000m.json`
			: null;
	return {
		suite: 'jsonbench',
		scale: '1000m',
		machine: 'm6i.8xlarge',
		system: r.system,
		version: r.version,
		settings: r.settings ?? 'as in JSONBench',
		date: r.date,
		scripts: r.system === 'lynxdb' ? `${fork}/lynxdb` : jsonbench,
		results,
		log: null,
		status,
		reason: r.reason ?? null,
		source: { kind: 'own' },
		measurements: r.measurements
	};
}

const lynxdbSettings = 'default; PPL over HTTP; parts sorted by kind, commit.collection, did';

export const runs: SystemRun[] = [
	jsonbenchRun({
		system: 'clickhouse',
		version: '25.11',
		date: '2026-11-30',
		measurements: measured(5868, 182.34, 999999258, {
			q1: q(0.436, [0.132, 0.134, 0.128]),
			q2: q(5.318, [1.833, 1.769, 1.846]),
			q3: q(4.542, [1.327, 1.343, 1.376]),
			q4: q(1.56, [0.581, 0.579, 0.549]),
			q5: q(1.836, [0.603, 0.567, 0.593])
		})
	}),
	jsonbenchRun({
		system: 'lynxdb',
		version: '26.12.2.9',
		date: '2026-12-05',
		settings: lynxdbSettings,
		measurements: measured(3920, 131.6, 999999258, {
			q1: q(1.134, [0.316, 0.312, 0.315], 1.4),
			q2: q(9.237, [3.002, 2.904, 3.061], 6.1),
			q3: q(4.247, [1.479, 1.437, 1.402], 2.2),
			q4: q(2.251, [0.745, 0.711, 0.73], 3.6),
			q5: q(2.14, [0.702, 0.682, 0.664], 3.9)
		})
	}),
	jsonbenchRun({
		system: 'lynxdb',
		version: '26.12.1.106',
		date: '2026-12-04',
		settings: lynxdbSettings,
		measurements: measured(4012, 131.94, 999999258, {
			q1: q(1.297, [0.391, 0.382, 0.388], 1.4),
			q2: q(9.611, [3.088, 3.02, 3.115], 6.3),
			q3: q(4.512, [1.5, 1.531, 1.522], 2.3),
			q4: q(2.468, [0.811, 0.796, 0.82], 3.8),
			q5: q(2.302, [0.745, 0.752, 0.73], 4.1)
		})
	}),
	jsonbenchRun({
		system: 'lynxdb',
		version: '26.11.1.896',
		date: '2026-11-23',
		settings: lynxdbSettings,
		measurements: measured(4296, 138.21, 999999258, {
			q1: q(1.583, [0.478, 0.49, 0.486], 1.7),
			q2: q(12.84, [4.402, 4.31, 4.377], 7.4),
			q3: q(5.506, [1.871, 1.837, 1.86], 2.9),
			q4: q(3.129, [1.01, 1.044, 1.032], 4.6),
			q5: q(3.041, [0.991, 0.976, 1.003], 4.9)
		})
	}),
	jsonbenchRun({
		system: 'lynxdb',
		version: '0.2.5',
		date: '2026-11-02',
		settings: lynxdbSettings,
		measurements: measured(5104, 157.86, 999999258, {
			q1: q(2.968, [0.951, 0.925, 0.94], 2.6),
			q2: q(19.87, [7.12, 7.284, 7.233], 11.2),
			q3: q(8.106, [2.874, 2.832, 2.869], 4.1),
			q4: q(4.937, [1.677, 1.66, 1.642], 6.8),
			q5: q(4.811, [1.58, 1.613, 1.602], 7.2)
		})
	}),
	jsonbenchRun({
		system: 'victorialogs',
		published: true,
		version: '1.38',
		date: '2026-11-02',
		measurements: measured(1078, 113.02, 999999241, {
			q1: q(0.083, [0.049, 0.051, 0.052]),
			q2: q(39.09, [20.6, 19.694, 20.92]),
			q3: q(2.926, [1.653, 1.643, 1.559]),
			q4: q(12.49, [6.415, 6.49, 6.208]),
			q5: q(17.67, [8.883, 8.846, 8.551])
		})
	}),
	jsonbenchRun({
		system: 'greptimedb',
		published: true,
		version: '0.17',
		date: '2026-11-02',
		measurements: measured(12012, 100.88, 999999245, {
			q1: q(2.234, [1.199, 1.193, 1.2]),
			q2: q(40.84, [20.39, 19.95, 21.2]),
			q3: q(3.704, [1.739, 1.709, 1.752]),
			q4: q(1.386, [0.592, 0.6, 0.629]),
			q5: q(2.962, [1.478, 1.557, 1.541])
		})
	}),
	jsonbenchRun({
		system: 'starrocks',
		published: true,
		version: '3.5',
		date: '2026-11-02',
		measurements: measured(10822, 285.7, 997999662, {
			q1: q(1.264, [0.807, 0.776, 0.771]),
			q2: q(18.74, [11.84, 11.46, 11.93]),
			q3: q(3.418, [2.44, 2.465, 2.514]),
			q4: q(1.941, [1.149, 1.094, 1.113]),
			q5: q(1.839, [1.183, 1.189, 1.195])
		})
	}),
	jsonbenchRun({
		system: 'doris',
		published: true,
		version: '3.1',
		date: '2026-11-02',
		measurements: measured(10631, 162.97, 999999220, {
			q1: q(23.58, [16.1418, 16.83, 16.5]),
			q2: q(24.39, [14.96, 14.63, 15.43]),
			q3: q(6.245, [4.348, 4.135, 4.098]),
			q4: q(2.025, [1.313, 1.293, 1.242]),
			q5: q(2.364, [1.323, 1.37, 1.365])
		})
	}),
	jsonbenchRun({
		system: 'elasticsearch',
		published: true,
		version: '9.2',
		date: '2026-11-02',
		measurements: measured(22255, 358.32, 999999034, {
			q1: q(1.362, [1.041, 1.002, 1.04]),
			q2: q(8.004, [5.641, 5.568, 6.013]),
			q3: q(17.62, [12.13, 12.88, 12.42]),
			q4: q(5.016, [3.974, 4.013, 4.149]),
			q5: q(6.068, [4.537, 4.746, 4.482])
		})
	}),
	jsonbenchRun({
		system: 'opensearch',
		published: true,
		version: '3.3',
		date: '2026-11-04',
		measurements: measured(64360, 265.51, 999999241, {
			q1: q(46.42, [19.7538, 20.09, 20.24]),
			q2: q(163.7, [61.01, 60.08, 64.36]),
			q3: q(908.1, [331.834, 339.7, 338.3]),
			q4: q(21.87, [7.504, 7.378, 7.658]),
			q5: q(56.78, [19.22, 20.13, 19.66])
		})
	}),
	jsonbenchRun({
		system: 'duckdb',
		published: true,
		version: '1.4',
		date: '2026-11-02',
		measurements: measured(5131, 279.02, 999999245, {
			q1: q(677.3, [284.7, 281.6218, 285.1]),
			q2: q(724.1, [290.9, 286.348, 308.9]),
			q3: q(812.1, [286.5, 281.8, 284.0]),
			q4: q(615.0, [294.0, 282.592, 284.8]),
			q5: q(643.4, [290.2, 282.876, 288.3])
		})
	}),
	jsonbenchRun({
		system: 'serenedb',
		version: null,
		date: null,
		status: 'queued',
		reason: 'Queued for the next run on m6i.8xlarge',
		measurements: null
	}),
	jsonbenchRun({
		system: 'quickwit',
		version: '0.9',
		date: '2026-11-02',
		status: 'failed',
		reason: 'Load stopped at 612m rows: out of memory in the indexer',
		measurements: null
	})
];

/**
 * LynxDB's ClickBench results, which the fixture holds only as scores: the
 * ClickBench matrix is not part of it.
 */
export const summaries: SuiteSummary[] = [
	{ suite: 'clickbench', version: '26.12.2.9', state: 'queued' },
	{ suite: 'clickbench', version: '26.12.1.106', state: 'ok', score: 2.12, place: 2, of: 9 },
	{ suite: 'clickbench', version: '26.11.1.896', state: 'ok', score: 2.3, place: 2, of: 9 }
];
