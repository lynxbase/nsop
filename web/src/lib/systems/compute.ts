// What the Systems and Query screens show, computed from the fixture:
// ratios to the best system, scores, places, bar widths, colours, order.

import {
	defaultMachine,
	defaultScale,
	machines,
	runs,
	scales,
	suites,
	systems
} from './fixture.ts';
import { insights } from './insights.ts';
import type {
	QueryDef,
	QueryInsight,
	Suite,
	SuiteKey,
	System,
	SystemKind,
	SystemLanguage,
	SystemRun
} from './types.ts';

// --- ratios, scores and colours --------------------------------------------------

/** Added to both times before dividing, so that a few milliseconds do not make a large ratio. */
const timeFloorSec = 0.01;

/** How many times slower a time is than the best one. */
export function timeRatio(sec: number, bestSec: number): number {
	return (sec + timeFloorSec) / (bestSec + timeFloorSec);
}

export function geomean(values: number[]): number {
	return Math.exp(values.reduce((sum, v) => sum + Math.log(v), 0) / values.length);
}

/** Upper bounds of the ratio legend and the colour of each band; the last band is open. */
const ratioBands: { max: number; label: string; color: string }[] = [
	{ max: 1.005, label: '×1', color: '#a8dab5' },
	{ max: 2, label: '≤2', color: '#ceead6' },
	{ max: 4, label: '≤4', color: '#fef0c7' },
	{ max: 10, label: '≤10', color: '#fde293' },
	{ max: 30, label: '≤30', color: '#fad2cf' },
	{ max: 100, label: '≤100', color: '#f6aea9' },
	{ max: Infinity, label: '>100', color: '#ee8d85' }
];

/** The cell colour of a ratio; a ratio that prints as ×1.00 counts as the best. */
export function ratioColor(ratio: number): string {
	return (ratioBands.find((b) => ratio <= b.max) ?? ratioBands[ratioBands.length - 1]).color;
}

export const ratioLegend = ratioBands.map(({ label, color }) => ({ label, color }));

/** Data quality at or above this percent of the dataset's rows is green. */
const goodQualityPct = 99.99;

export function qualityColor(pct: number): string {
	return pct >= goodQualityPct ? '#e6f4ea' : '#fef0c7';
}

// --- formatting ------------------------------------------------------------------

/** Four significant digits, whole seconds from 1000 s: "0.049s", "19.69s", "281.6s", "5868s". */
export function formatTime(sec: number): string {
	if (sec >= 1000) return `${Math.round(sec)}s`;
	const digits = sec >= 100 ? 1 : sec >= 10 ? 2 : 3;
	return `${sec.toFixed(digits)}s`;
}

/** formatTime without trailing zeros, for chart labels: "7.12s", "2.904s". */
export function formatTimeShort(sec: number): string {
	return formatTime(sec).replace(/\.?0+s$/, 's');
}

export function formatRatio(ratio: number): string {
	return `×${ratio.toFixed(2)}`;
}

/** "99.9999%" */
export function formatQuality(pct: number): string {
	return `${pct.toFixed(4)}%`;
}

// --- catalogue --------------------------------------------------------------------

export function findSuite(key: string): Suite | undefined {
	return suites.find((s) => s.key === key);
}

export function findQuery(suite: Suite, key: string): QueryDef | undefined {
	return suite.queries.find((q) => q.key === key);
}

export function systemOf(key: string): System {
	const s = systems.find((s) => s.key === key);
	if (!s) throw new Error(`unknown system ${key}`);
	return s;
}

/** "Go · column-oriented · search" */
export function systemType(s: System): string {
	return [s.language, ...s.kinds].join(' · ');
}

export type TypeKey = SystemKind | 'go' | 'cpp' | 'rust' | 'java';

export const typeFilters: { key: TypeKey; label: string }[] = [
	{ key: 'column-oriented', label: 'column-oriented' },
	{ key: 'search', label: 'search' },
	{ key: 'time-series', label: 'time-series' },
	{ key: 'embedded', label: 'embedded' },
	{ key: 'go', label: 'Go' },
	{ key: 'cpp', label: 'C++' },
	{ key: 'rust', label: 'Rust' },
	{ key: 'java', label: 'Java' }
];

const languageKeys: Record<SystemLanguage, TypeKey> = {
	Go: 'go',
	'C++': 'cpp',
	Rust: 'rust',
	Java: 'java'
};

/**
 * Whether a system passes the Type filter: any selected kind and any selected
 * language, each group ignored when none of it is selected.
 */
export function matchesType(s: System, selected: string[]): boolean {
	const lang = languageKeys[s.language];
	const kinds = selected.filter((k) => !Object.values(languageKeys).includes(k as TypeKey));
	const langs = selected.filter((k) => Object.values(languageKeys).includes(k as TypeKey));
	return (
		(kinds.length === 0 || s.kinds.some((k) => kinds.includes(k))) &&
		(langs.length === 0 || langs.includes(lang))
	);
}

/** "1 billion Bluesky events as JSON" */
export function datasetText(suite: Suite, scaleKey: string): string | null {
	const scale = scales.find((s) => s.key === scaleKey);
	return suite.dataset && scale ? `${scale.label} ${suite.dataset}` : null;
}

/** "m6i.8xlarge (32 vCPU, 128 GiB, gp3 1.5 TB)" */
export function machineText(key: string): string {
	const m = machines.find((m) => m.key === key);
	return m ? `${m.key} (${m.spec})` : key;
}

// --- one suite at one scale and machine ------------------------------------------

export type Metric = 'combined' | 'cold' | 'hot' | 'load' | 'storage';

export const metrics: { key: Metric; label: string }[] = [
	{ key: 'combined', label: 'Combined' },
	{ key: 'cold', label: 'Cold run' },
	{ key: 'hot', label: 'Hot run' },
	{ key: 'load', label: 'Load time' },
	{ key: 'storage', label: 'Storage size' }
];

/** The runs of a suite at a scale and machine, LynxDB releases newest first. */
export function runsAt(suite: SuiteKey, scale: string, machine: string): SystemRun[] {
	return runs.filter((r) => r.suite === suite && r.scale === scale && r.machine === machine);
}

/** LynxDB versions with a run at a suite, scale and machine, newest first. */
export function lynxdbVersions(at: SystemRun[]): string[] {
	return at
		.filter((r) => r.system === 'lynxdb' && r.version !== null)
		.sort((a, b) => (b.date ?? '').localeCompare(a.date ?? ''))
		.map((r) => r.version as string);
}

export interface SuiteFilters {
	scale: string;
	machine: string;
	/** System keys; empty for all. */
	systems: string[];
	/** Type keys; empty for all. */
	types: string[];
	metric: Metric;
	/** LynxDB version of the main row; null for the newest. */
	lynxdb: string | null;
	/** LynxDB version of the second row; null for none. */
	second: string | null;
}

export const defaultFilters: SuiteFilters = {
	scale: defaultScale,
	machine: defaultMachine,
	systems: [],
	types: [],
	metric: 'combined',
	lynxdb: null,
	second: null
};

/** One cell of the comparison matrix. */
export interface Cell {
	value: number;
	ratio: number;
	/** The best value of the row. */
	best: boolean;
}

/** A measured run with its ratios and scores. */
export interface RankedRun {
	/** "lynxdb@26.12.2.9" */
	id: string;
	run: SystemRun;
	system: System;
	/** The LynxDB row picked with "and show ... as a second row". */
	second: boolean;
	load: Cell;
	storage: Cell;
	quality: { rows: number; pct: number };
	/** By query key. */
	cold: Record<string, Cell>;
	hot: Record<string, Cell>;
	scores: Record<Metric, number>;
}

/** A queued or failed run, shown with its reason in place of the bar. */
export interface PendingRun {
	id: string;
	run: SystemRun;
	system: System;
}

export interface SuiteView {
	suite: Suite;
	/** Every run at the scale and machine, before the System and Type filters. */
	all: SystemRun[];
	/** Systems at the scale and machine, each counted once. */
	systemCount: number;
	versions: string[];
	/** The LynxDB version of the main row, null without LynxDB runs. */
	lynxdb: string | null;
	second: string | null;
	/** Measured runs, best score of the metric first; the second LynxDB row among them. */
	ranked: RankedRun[];
	pending: PendingRun[];
	/** Score at which a 1x bar fills its track. */
	barMax: number;
}

function runId(r: SystemRun): string {
	return `${r.system}@${r.version ?? r.status}`;
}

/** The best value of each row of the matrix, over the runs it is computed from. */
interface Bests {
	load: number;
	storage: number;
	cold: Record<string, number>;
	hot: Record<string, number>;
}

function bestsOf(measured: SystemRun[], queries: QueryDef[]): Bests {
	const ms = measured.map((r) => r.measurements!);
	const min = (xs: number[]) => Math.min(...xs);
	const perQuery = (pick: (q: SystemRun['measurements'] & object, key: string) => number) =>
		Object.fromEntries(queries.map((q) => [q.key, min(ms.map((m) => pick(m, q.key)))]));
	return {
		load: min(ms.map((m) => m.loadSec)),
		storage: min(ms.map((m) => m.storageBytes)),
		cold: perQuery((m, k) => m.queries[k].cold),
		hot: perQuery((m, k) => Math.min(...m.queries[k].hot))
	};
}

function rank(
	r: SystemRun,
	b: Bests,
	queries: QueryDef[],
	rows: number,
	second: boolean
): RankedRun {
	const m = r.measurements!;
	const cell = (value: number, best: number, ratio: number): Cell => ({
		value,
		ratio,
		best: value === best
	});
	const cold: Record<string, Cell> = {};
	const hot: Record<string, Cell> = {};
	for (const q of queries) {
		const run = m.queries[q.key];
		const c = run.cold;
		const h = Math.min(...run.hot);
		cold[q.key] = cell(c, b.cold[q.key], timeRatio(c, b.cold[q.key]));
		hot[q.key] = cell(h, b.hot[q.key], timeRatio(h, b.hot[q.key]));
	}
	const load = cell(m.loadSec, b.load, timeRatio(m.loadSec, b.load));
	const storage = cell(m.storageBytes, b.storage, m.storageBytes / b.storage);
	const coldRatios = Object.values(cold).map((c) => c.ratio);
	const hotRatios = Object.values(hot).map((c) => c.ratio);
	return {
		id: runId(r) + (second ? '#second' : ''),
		run: r,
		system: systemOf(r.system),
		second,
		load,
		storage,
		quality: { rows: m.rows, pct: (m.rows / rows) * 100 },
		cold,
		hot,
		scores: {
			combined: geomean([load.ratio, storage.ratio, ...hotRatios]),
			cold: geomean(coldRatios),
			hot: geomean(hotRatios),
			load: load.ratio,
			storage: storage.ratio
		}
	};
}

/**
 * One suite at a scale and machine with the filters applied. Ratios are to
 * the best system of each row among the systems shown; the second LynxDB row
 * is measured against the same best values and never sets one.
 */
export function suiteView(suite: Suite, f: SuiteFilters): SuiteView {
	const all = runsAt(suite.key, f.scale, f.machine);
	const versions = lynxdbVersions(all);
	const lynxdb =
		f.lynxdb !== null && versions.includes(f.lynxdb) ? f.lynxdb : (versions[0] ?? null);
	const second =
		f.second !== null && f.second !== lynxdb && versions.includes(f.second) ? f.second : null;
	const rows = scales.find((s) => s.key === f.scale)?.rows ?? 1;

	const shown = (r: SystemRun) =>
		(f.systems.length === 0 || f.systems.includes(r.system)) &&
		matchesType(systemOf(r.system), f.types);
	const main = all.filter((r) => (r.system !== 'lynxdb' || r.version === lynxdb) && shown(r));
	const measured = main.filter((r) => r.status === 'ok');
	const secondRun = all.find((r) => r.system === 'lynxdb' && r.version === second && shown(r));

	let ranked: RankedRun[] = [];
	if (measured.length > 0) {
		const b = bestsOf(measured, suite.queries);
		ranked = measured.map((r) => rank(r, b, suite.queries, rows, false));
		if (secondRun?.status === 'ok') ranked.push(rank(secondRun, b, suite.queries, rows, true));
		ranked.sort((x, y) => x.scores[f.metric] - y.scores[f.metric]);
	}

	const order = (r: SystemRun) => systems.findIndex((s) => s.key === r.system);
	const pending = main
		.filter((r) => r.status !== 'ok')
		.sort((a, b) => order(a) - order(b))
		.map((r) => ({ id: runId(r), run: r, system: systemOf(r.system) }));

	return {
		suite,
		all,
		systemCount: new Set(all.map((r) => r.system)).size,
		versions,
		lynxdb,
		second,
		ranked,
		pending,
		barMax: Math.max(0, ...ranked.map((r) => r.scores[f.metric])) * 1.08
	};
}

/** Widths in percent of the track of one score at 1x, 10x and 100x zoom. */
export function barWidths(score: number, max: number): [number, number, number] {
	const w = max > 0 ? (score / max) * 100 : 0;
	return [w, Math.min(100, w * 10), Math.min(100, w * 100)];
}

/** Place of a run among the measured runs of its view, 1 for the best score; the second row does not count. */
export function placeOf(view: SuiteView, id: string, metric: Metric): number {
	const main = view.ranked.filter((r) => !r.second);
	const r = main.find((r) => r.id === id);
	if (!r) return 0;
	return main.filter((x) => x.scores[metric] < r.scores[metric]).length + 1;
}

// --- one query --------------------------------------------------------------------

export interface QueryRow {
	run: SystemRun;
	system: System;
	cold: number;
	hot: [number, number, number];
	best: number;
	/** Best hot run against the fastest system's. */
	ratio: number;
	answer: { match: boolean; rows: number };
	/** Log-scale widths of the cold and best hot run, in percent. */
	coldWidth: number;
	bestWidth: number;
}

/** A LynxDB release on one query, for the chart by release. */
export interface ReleasePoint {
	version: string;
	hot: number;
	cold: number;
	memoryBytes: number | null;
}

export interface QueryView {
	suite: Suite;
	query: QueryDef;
	/** Measured systems, fastest best hot run first, with the newest LynxDB release. */
	rows: QueryRow[];
	lynxdb: string | null;
	/** Oldest release first. */
	history: ReleasePoint[];
	/** The fastest other system by best hot and by cold run, for the chart's reference line. */
	fastestHot: { name: string; value: number } | null;
	fastestCold: { name: string; value: number } | null;
	insight: QueryInsight | null;
}

/** Bars below this width in percent are drawn at it, so the fastest system keeps a mark. */
const minBarPct = 0.5;

export function queryView(
	suite: Suite,
	query: QueryDef,
	scale: string,
	machine: string
): QueryView {
	const all = runsAt(suite.key, scale, machine);
	const versions = lynxdbVersions(all);
	const lynxdb = versions[0] ?? null;
	const measured = all.filter(
		(r) => r.status === 'ok' && (r.system !== 'lynxdb' || r.version === lynxdb)
	);
	const timings = measured.map((r) => ({ run: r, q: r.measurements!.queries[query.key] }));
	const fastest = Math.min(...timings.map((t) => Math.min(...t.q.hot)));
	const lo = fastest;
	const hi = Math.max(...timings.map((t) => t.q.cold));
	const logWidth = (v: number) =>
		hi > lo ? Math.max(minBarPct, (Math.log(v / lo) / Math.log(hi / lo)) * 100) : 100;

	const rows: QueryRow[] = timings
		.map(({ run, q }) => {
			const best = Math.min(...q.hot);
			return {
				run,
				system: systemOf(run.system),
				cold: q.cold,
				hot: q.hot,
				best,
				ratio: timeRatio(best, fastest),
				answer: q.answer,
				coldWidth: logWidth(q.cold),
				bestWidth: logWidth(best)
			};
		})
		.sort((a, b) => a.best - b.best);

	const history = all
		.filter((r) => r.system === 'lynxdb' && r.status === 'ok')
		.sort((a, b) => (a.date ?? '').localeCompare(b.date ?? ''))
		.map((r) => {
			const q = r.measurements!.queries[query.key];
			return {
				version: r.version as string,
				hot: Math.min(...q.hot),
				cold: q.cold,
				memoryBytes: q.memoryBytes ?? null
			};
		});

	const others = rows.filter((r) => r.system.key !== 'lynxdb');
	const fastestBy = (pick: (r: QueryRow) => number) => {
		if (others.length === 0) return null;
		const r = others.reduce((a, b) => (pick(b) < pick(a) ? b : a));
		return { name: r.system.name, value: pick(r) };
	};

	return {
		suite,
		query,
		rows,
		lynxdb,
		history,
		fastestHot: fastestBy((r) => r.best),
		fastestCold: fastestBy((r) => r.cold),
		insight:
			insights.find(
				(i) => i.suite === suite.key && i.query === query.key && i.version === lynxdb
			) ?? null
	};
}

/** Tick values of a chart axis from 0 past max: four steps of 1, 2, 2.5 or 5 times a power of ten. */
export function niceTicks(max: number): number[] {
	if (max <= 0) return [0, 1];
	const raw = max / 4;
	const pow = 10 ** Math.floor(Math.log10(raw));
	const step = [1, 2, 2.5, 5, 10].map((m) => m * pow).find((s) => s >= raw) ?? 10 * pow;
	const n = Math.ceil(max / step);
	return Array.from({ length: n + 1 }, (_, i) => +(i * step).toPrecision(12));
}
