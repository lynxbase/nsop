// The Compare screen's view of a CompareResponse: which rows each "show"
// toggle keeps, the counts on the toggles, the largest changes, the scale of
// the geomean bars, and values in benchstat's scaling.

import type { CompareResponse, CompareRow, RunSummary, SampleStat } from '#lib/api/types.ts';
import { commonScale, formatCiPct, formatScaled } from '#lib/format.ts';

export const shows = ['all', 'changed', 'faster', 'slower'] as const;
export type Show = (typeof shows)[number];

/** How head compares with base in one row: better and worse only when the change is significant. */
export type Verdict = 'better' | 'worse' | 'same';

export function verdict(row: CompareRow, higherIsBetter: boolean): Verdict {
	if (!row.delta.significant || row.head.median === row.base.median) return 'same';
	return row.head.median > row.base.median === higherIsBetter ? 'better' : 'worse';
}

function shown(v: Verdict, show: Show): boolean {
	switch (show) {
		case 'all':
			return true;
		case 'changed':
			return v !== 'same';
		case 'faster':
			return v === 'better';
		case 'slower':
			return v === 'worse';
	}
}

export interface RowView {
	row: CompareRow;
	verdict: Verdict;
}

export interface PackageView {
	pkg: string;
	geomeanPct: number | null;
	/** Significant changes from the largest change for the worse to the largest for the better, then the other rows in the run's order. */
	rows: RowView[];
	/** The rows the show toggle keeps. */
	shown: RowView[];
	better: number;
	worse: number;
}

/** A significant change for the top lists. */
export interface TopRow {
	pkg: string;
	row: CompareRow;
}

export interface CompareView {
	packages: PackageView[];
	counts: Record<Show, number>;
	/** The five largest significant changes for the worse and for the better, largest first. */
	worst: TopRow[];
	best: TopRow[];
}

const topSize = 5;

/**
 * How much worse head is than base in a changed row, in percent: a rise for
 * sec/op, a fall for B/s. A change from a base of zero is the largest of its
 * direction.
 */
function worsening(r: RowView, higherIsBetter: boolean): number {
	const pct = r.row.delta.pct ?? (r.verdict === 'worse' ? Infinity : -Infinity);
	return higherIsBetter ? -pct : pct;
}

/** Changed rows from the largest change for the worse to the largest for the better, then the others. */
function byChange(rows: RowView[], higherIsBetter: boolean): RowView[] {
	const changed = rows.filter((r) => r.verdict !== 'same');
	changed.sort((a, b) => worsening(b, higherIsBetter) - worsening(a, higherIsBetter));
	return [...changed, ...rows.filter((r) => r.verdict === 'same')];
}

export function compareView(data: CompareResponse, show: Show): CompareView {
	const counts: Record<Show, number> = { all: 0, changed: 0, faster: 0, slower: 0 };
	const worse: TopRow[] = [];
	const better: TopRow[] = [];
	const packages = data.packages.map((p): PackageView => {
		const rows = byChange(
			p.rows.map((row) => ({ row, verdict: verdict(row, data.higherIsBetter) })),
			data.higherIsBetter
		);
		let b = 0;
		let w = 0;
		for (const r of rows) {
			if (r.verdict === 'better') {
				b++;
				if (r.row.delta.pct !== null) better.push({ pkg: p.pkg, row: r.row });
			} else if (r.verdict === 'worse') {
				w++;
				if (r.row.delta.pct !== null) worse.push({ pkg: p.pkg, row: r.row });
			}
		}
		counts.all += rows.length;
		counts.faster += b;
		counts.slower += w;
		return {
			pkg: p.pkg,
			geomeanPct: p.geomeanPct,
			rows,
			shown: rows.filter((r) => shown(r.verdict, show)),
			better: b,
			worse: w
		};
	});
	counts.changed = counts.faster + counts.slower;
	const bySize = (a: TopRow, b: TopRow) => Math.abs(b.row.delta.pct!) - Math.abs(a.row.delta.pct!);
	return {
		packages,
		counts,
		worst: worse.sort(bySize).slice(0, topSize),
		best: better.sort(bySize).slice(0, topSize)
	};
}

/**
 * Words for the two directions of a metric: a time or a throughput gets
 * faster or slower, anything else (B/op, allocs/op, most custom units) gets
 * smaller or larger.
 */
export function directionWords(metric: string, higherIsBetter: boolean) {
	if (higherIsBetter) {
		return metric === 'B/s'
			? { better: 'faster', worse: 'slower' }
			: { better: 'larger', worse: 'smaller' };
	}
	return metric.startsWith('sec/')
		? { better: 'faster', worse: 'slower' }
		: { better: 'smaller', worse: 'larger' };
}

/** Base and head medians of a row in one benchstat scale: "44.68µ", "48.21µ". */
export function scaledPair(base: number, head: number, unit: string): [string, string] {
	const s = commonScale([base, head], unit);
	return [formatScaled(base, s), formatScaled(head, s)];
}

/** Samples a side needs for a 95% interval of its median. */
const intervalSamples = 6;

/**
 * The ± cell: "2%" as benchstat prints it. A side with fewer than six
 * samples has no interval, so the cell stays empty and its title says why;
 * an interval that reaches past zero prints "?", as benchstat does.
 */
export function ciCell(s: SampleStat): { text: string; title?: string } {
	if (s.ciPct !== null) return { text: formatCiPct(s.ciPct) };
	const n = s.values.length;
	if (n < intervalSamples) {
		return {
			text: '',
			title: `The interval needs at least ${intervalSamples} samples; this run has ${n}`
		};
	}
	return { text: '?', title: 'The interval of the median reaches past zero' };
}

/** Samples of base and head: "10", or "10/8" when the counts differ. */
export function sampleCount(row: CompareRow): string {
	const b = row.base.values.length;
	const h = row.head.values.length;
	return b === h ? String(b) : `${b}/${h}`;
}

/** A benchmark name as the table prints it: without "Benchmark", split at the first sub-benchmark. */
export function displayName(name: string): { parent: string; sub: string } {
	const short = name.replace(/^Benchmark/, '');
	const i = short.indexOf('/');
	return i < 0 ? { parent: short, sub: '' } : { parent: short.slice(0, i), sub: short.slice(i) };
}

/**
 * The half-width in percent of the geomean bars' axis: the largest change
 * rounded up to 1, 2, 4 or 5 times a power of ten, at least 0.5 so that
 * noise does not fill the bars.
 */
export function barScale(pcts: (number | null)[]): number {
	let max = 0;
	for (const p of pcts) if (p !== null) max = Math.max(max, Math.abs(p));
	for (let exp = -1; ; exp++) {
		for (const m of [1, 2, 4, 5]) {
			const s = Number((m * 10 ** exp).toPrecision(1));
			if (s >= 0.5 && max <= s) return s;
		}
	}
}

/** "pkg/vec BenchmarkHash/bytes=8" from onlyBase and onlyHead. */
export function splitOnly(entry: string): { pkg: string; name: string } {
	const i = entry.indexOf(' ');
	return { pkg: entry.slice(0, i), name: entry.slice(i + 1) };
}

/** A run with results, as the pickers list them. */
export function hasResults(r: RunSummary): boolean {
	return r.benchmarks > 0 && (r.status === 'ok' || r.status === 'partial');
}

/**
 * The refs to compare when the URL names one side or none: head is the
 * newest release with results, base the run before head. null where a side
 * cannot be chosen from the list (an unknown ref, a head without a run
 * before it, or no release yet).
 */
export function defaultPair(
	runs: RunSummary[],
	base: string,
	head: string
): { base: string | null; head: string | null } {
	const listed = runs.filter(hasResults);
	const headRef = head || (listed.find((r) => r.kind === 'release')?.ref ?? null);
	if (base) return { base, head: headRef };
	const h = listed.find((r) => r.ref === headRef || r.id === headRef);
	if (!h) return { base: null, head: headRef };
	const before = h.previous?.ref ?? listed[listed.indexOf(h) + 1]?.ref ?? null;
	return { base: before, head: headRef };
}
