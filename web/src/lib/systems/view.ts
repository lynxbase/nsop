// What the Systems, Query and Releases screens make of the server's suite
// figures: their text, the cell colour of a ratio, bar widths and chart
// ticks. The server computes every score, place and ratio
// (docs/suites.md, "Derived figures"); nothing here does.

import type {
	EnvironmentInfo,
	MachineInfo,
	ProfileType,
	RankedResult,
	RunSummary,
	ScaleInfo,
	SuiteFigure,
	SuiteInfo,
	SuiteResult,
	SystemInfo
} from '#lib/api/types.ts';
import { formatRatio } from '#lib/format.ts';
import { machineDetails, machineSize } from '#lib/release/machine.ts';

// --- colours ---------------------------------------------------------------------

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

// --- text ------------------------------------------------------------------------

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

/** "99.9999%" */
export function formatQuality(pct: number): string {
	return `${pct.toFixed(4)}%`;
}

/** "Go · column-oriented · search" */
export function systemType(s: SystemInfo): string {
	return s.tags.join(' · ');
}

const scaleWords: [number, string][] = [
	[1e9, 'billion'],
	[1e6, 'million'],
	[1e3, 'thousand']
];

/** The rows of a scale in words: "1 billion", "100 million", "99,997,497" for an uneven count. */
export function scaleLabel(rows: number): string {
	for (const [n, word] of scaleWords) {
		if (rows >= n && rows % n === 0) return `${rows / n} ${word}`;
	}
	return rows.toLocaleString('en-US');
}

/** "1 billion Bluesky events as JSON"; null for a suite that names no dataset. */
export function datasetText(suite: SuiteInfo, scale: ScaleInfo): string | null {
	return suite.dataset ? `${scaleLabel(scale.rows)} ${suite.dataset}` : null;
}

/**
 * The systems a Systems view shows: "9 systems, 1 failed". A second row of
 * the own system counts once; null when the view shows none.
 */
export function systemsText(
	ranked: { system: string }[],
	failed: { system: string }[]
): string | null {
	const n = new Set(ranked.map((r) => r.system)).size;
	const f = new Set(failed.map((r) => r.system)).size;
	const systems = n > 0 ? `${n} ${n === 1 ? 'system' : 'systems'}` : null;
	const failures = f > 0 ? `${f} failed` : null;
	return [systems, failures].filter((p) => p !== null).join(', ') || null;
}

/**
 * The queries a score is taken over: "Q0–Q42" for numbered labels, else
 * their count, "3 queries".
 */
export function queriesText(labels: string[]): string {
	const first = /^(\D*)\d+$/.exec(labels[0] ?? '');
	const last = /^(\D*)\d+$/.exec(labels[labels.length - 1] ?? '');
	if (labels.length > 1 && first && last && first[1] === last[1]) {
		return `${labels[0]}–${labels[labels.length - 1]}`;
	}
	return `${labels.length} ${labels.length === 1 ? 'query' : 'queries'}`;
}

/**
 * The hardware of one result, one fact per line, for the title of its row:
 * its CPUs and memory, then its environment, CPU, platform, disk and note.
 * The machine's spec states only what every result on it shares.
 */
export function resultMachineTitle(env: EnvironmentInfo): string {
	const size = machineSize(env);
	return [...(size ? [size] : []), ...machineDetails(env).map(([t, v]) => `${t}: ${v}`)].join('\n');
}

/**
 * "m6i.8xlarge (32 cores, 125 GiB, gp3 1.5 TB)", or the label alone when it
 * has no spec or already names it, as that of a machine without a type does.
 */
export function machineText(m: MachineInfo): string {
	return m.spec && !m.label.includes(m.spec) ? `${m.label} (${m.spec})` : m.label;
}

const importFormats: Record<SuiteResult['source']['format'], string | null> = {
	nsop: null,
	clickbench: 'ClickBench',
	jsonbench: 'JSONBench'
};

// --- the Query screen's profile ---------------------------------------------------

/**
 * The sample type the profile block shows: the URL's type when the query's
 * pprof holds it, else the first type the API lists, which is cpu when there.
 */
export function profileTypeOf(types: readonly ProfileType[], picked: string): ProfileType {
	return types.find((t) => t === picked) ?? types[0] ?? 'cpu';
}

/** What a profile of the type is called and what its frame widths measure. */
export function profileWords(type: ProfileType): { title: string; width: string } {
	return {
		cpu: { title: 'CPU profile', width: 'CPU time' },
		alloc_space: { title: 'heap profile', width: 'allocated bytes' },
		alloc_objects: { title: 'heap profile', width: 'allocated objects' },
		inuse_space: { title: 'heap profile', width: 'bytes in use' },
		mutex: { title: 'mutex profile', width: 'contention time' }
	}[type];
}

/** A server error text as a sentence: "no result of …" becomes "No result of …." */
export function sentence(s: string): string {
	return s.charAt(0).toUpperCase() + s.slice(1) + (s.endsWith('.') ? '' : '.');
}

/** How an imported result came to the store: "imported from ClickBench, CC BY 4.0"; null for a result nsop ran. */
export function importText(r: SuiteResult): string | null {
	if (r.source.kind !== 'import') return null;
	const from = importFormats[r.source.format];
	const text = from ? `imported from ${from}` : 'imported';
	return r.source.license ? `${text}, ${r.source.license}` : text;
}

// --- the Systems screen ----------------------------------------------------------

export type Metric = 'combined' | 'cold' | 'hot' | 'load' | 'storage';

export const metrics: { key: Metric; label: string }[] = [
	{ key: 'combined', label: 'Combined' },
	{ key: 'cold', label: 'Cold run' },
	{ key: 'hot', label: 'Hot run' },
	{ key: 'load', label: 'Load time' },
	{ key: 'storage', label: 'Storage size' }
];

/** The metrics of a suite's scoring: searchbench has no combined score. */
export function metricsOf(scoring: SuiteInfo['scoring']): { key: Metric; label: string }[] {
	return scoring === 'searchbench' ? metrics.filter((m) => m.key !== 'combined') : metrics;
}

/** The metric the Systems screen opens on: the one that places results. */
export const defaultMetric = (scoring: SuiteInfo['scoring']): Metric =>
	scoring === 'searchbench' ? 'hot' : 'combined';

/** The queries a metric's score is over: cold for the cold run, else hot; none for load and storage. */
const metricKind = (metric: Metric) =>
	metric === 'cold' ? 'cold' : metric === 'hot' || metric === 'combined' ? 'hot' : null;

/** "62/67": the queries a result completed of the kind a metric's score is over; "" for load and storage. */
export function completedText(r: RankedResult, metric: Metric): string {
	const kind = metricKind(metric);
	return kind ? `${r.completed[kind]}/${r.completed.of}` : '';
}

/**
 * Orders the bars of a metric as the server places results: under
 * searchbench scoring more completed queries of the metric's kind first,
 * then the smaller score, a result without one last.
 */
export function compareBars(
	a: RankedResult,
	b: RankedResult,
	metric: Metric,
	scoring: SuiteInfo['scoring']
): number {
	const kind = metricKind(metric);
	if (scoring === 'searchbench' && kind) {
		const c = b.completed[kind] - a.completed[kind];
		if (c !== 0) return c;
	}
	const x = a.scores[metric];
	const y = b.scores[metric];
	if (x === null || y === null) return x === y ? 0 : x === null ? 1 : -1;
	return x - y;
}

// --- chart labels ---------------------------------------------------------------

/** A rectangle of a chart in its own units: x grows right, y grows down. */
export interface Box {
	x0: number;
	x1: number;
	y0: number;
	y1: number;
}

const overlaps = (a: Box, b: Box) => a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1;

/**
 * The index of the first candidate place for a label that overlaps none of
 * the obstacles; when every place overlaps something, the one that overlaps
 * fewest, the earlier on a tie.
 */
export function clearPlace(candidates: Box[], obstacles: Box[]): number {
	let best = 0;
	let fewest = Infinity;
	candidates.forEach((c, i) => {
		const n = obstacles.filter((o) => overlaps(c, o)).length;
		if (n < fewest) {
			best = i;
			fewest = n;
		}
	});
	return best;
}

/** Widths in percent of the track of one score at 1x, 10x and 100x zoom. */
export function barWidths(score: number, max: number): [number, number, number] {
	const w = max > 0 ? (score / max) * 100 : 0;
	return [w, Math.min(100, w * 10), Math.min(100, w * 100)];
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

// --- figures next to a run -------------------------------------------------------

/** What a suite cell of the Releases page shows (docs/suites.md, "Releases"). */
export type FigureCell =
	| {
			kind: 'score';
			text: string;
			place: string;
			chip: 'partial' | null;
			/** Why the result is partial. */
			title: string | null;
			machine: string;
			/** "2 of 9 on m6i.8xlarge" */
			where: string;
	  }
	| { kind: 'failed'; title: string | null }
	| { kind: 'elsewhere'; text: string; machine: string }
	| { kind: 'muted'; text: 'not run' | '–' | 'no suites' }
	| { kind: 'empty' };

/**
 * The cell of a run in a suite column. figures is the run's suites, absent
 * for a repository without suite results; columns of another repository
 * than the run's are empty, and the first column of a repository without
 * suite results says so.
 */
export function figureCell(
	run: Pick<RunSummary, 'kind' | 'repo' | 'suites'>,
	column: { repo: string; suite: string; scale: string },
	first: boolean
): FigureCell {
	if (!run.suites) return first ? { kind: 'muted', text: 'no suites' } : { kind: 'empty' };
	if (column.repo.toLowerCase() !== run.repo.toLowerCase()) return { kind: 'empty' };
	const f = run.suites.find((s) => s.suite === column.suite && s.scale === column.scale);
	return f ? cellOf(f, run.kind) : { kind: 'empty' };
}

function cellOf(f: SuiteFigure, kind: RunSummary['kind']): FigureCell {
	switch (f.state) {
		case 'ok':
		case 'partial':
			return {
				kind: 'score',
				text: f.score === null ? '' : `${f.metric === 'hot' ? 'hot ' : ''}${formatRatio(f.score)}`,
				place: f.place !== null && f.of !== null ? `${f.place} of ${f.of}` : '',
				chip: f.state === 'partial' ? 'partial' : null,
				title: f.state === 'partial' ? f.failure : null,
				machine: f.machine?.key ?? '',
				where: [
					f.place !== null && f.of !== null ? `${f.place} of ${f.of}` : null,
					f.machine ? `on ${f.machine.label}` : null
				]
					.filter((p) => p !== null)
					.join(' ')
			};
		case 'failed':
			return { kind: 'failed', title: f.failure };
		case 'other-environment':
			return {
				kind: 'elsewhere',
				text: `on ${f.machine?.label ?? 'another machine'}`,
				machine: f.machine?.key ?? ''
			};
		default:
			return { kind: 'muted', text: kind === 'release' ? 'not run' : '–' };
	}
}

/** A figure of the Release page: "JSONBench 1000m ×1.83, 2 of 9 on m6i.8xlarge". */
export function figureText(f: SuiteFigure): string {
	const name = `${f.title} ${f.scale}`;
	const on = f.machine ? ` on ${f.machine.label}` : '';
	switch (f.state) {
		case 'ok':
		case 'partial': {
			const score =
				f.score === null ? '' : ` ${f.metric === 'hot' ? 'hot ' : ''}${formatRatio(f.score)}`;
			const place = f.place !== null && f.of !== null ? `, ${f.place} of ${f.of}` : '';
			return `${name}${score}${place}${on}${f.state === 'partial' ? ', partial' : ''}`;
		}
		case 'failed':
			return `${name} failed${on}`;
		case 'other-environment':
			return `${name} measured${on}, another environment`;
		default:
			return `${name} not run`;
	}
}
