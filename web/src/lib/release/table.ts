// The benchmark table of the Release screen: tabs, filters, sorting,
// optional columns and the text of its cells.

import type { BenchmarkRow, PackageGroup, RunRef } from '#lib/api/types.ts';
import { formatGoTest, formatPlain, formatSeconds } from '#lib/format.ts';

export const tabKeys = ['all', 'changed', 'faster', 'slower', 'log'] as const;
export type Tab = (typeof tabKeys)[number];
export type TableTab = Exclude<Tab, 'log'>;

// --- filtering -------------------------------------------------------------------

/**
 * The name filter as a regular expression, ignoring case. An invalid
 * expression filters nothing; error is the engine's reason without the
 * expression it repeats ("unterminated character class").
 */
export function nameFilter(q: string): { re: RegExp | null; error: string | null } {
	if (q === '') return { re: null, error: null };
	try {
		return { re: new RegExp(q, 'i'), error: null };
	} catch (e) {
		const reason = (e instanceof Error ? e.message : String(e))
			.replace(/^Invalid regular expression:\s*(\/.*\/[a-z]*:\s*)?/, '')
			.trim();
		return { re: null, error: reason.charAt(0).toLowerCase() + reason.slice(1) };
	}
}

/** Which tab a row belongs to besides All: a significant change of sec/op. */
function inTab(row: BenchmarkRow, tab: TableTab): boolean {
	if (tab === 'all') return true;
	const d = row.delta;
	if (!d?.significant) return false;
	if (tab === 'changed') return true;
	if (d.pct === null) return false;
	return tab === 'faster' ? d.pct < 0 : d.pct > 0;
}

function packagesIn(packages: PackageGroup[], pkg: string): PackageGroup[] {
	return pkg === '' ? packages : packages.filter((p) => p.pkg === pkg);
}

/** Rows a package shows on a tab with the name filter. */
function rowsOf(group: PackageGroup, tab: TableTab, re: RegExp | null): BenchmarkRow[] {
	return group.benchmarks.filter((b) => inTab(b, tab) && (re === null || re.test(b.name)));
}

/** Counts of the four table tabs under the package and name filters. */
export function tabCounts(
	packages: PackageGroup[],
	pkg: string,
	re: RegExp | null
): Record<TableTab, number> {
	const counts = { all: 0, changed: 0, faster: 0, slower: 0 };
	for (const g of packagesIn(packages, pkg)) {
		for (const b of rowsOf(g, 'all', re)) {
			counts.all++;
			if (inTab(b, 'changed')) counts.changed++;
			if (inTab(b, 'faster')) counts.faster++;
			if (inTab(b, 'slower')) counts.slower++;
		}
	}
	return counts;
}

export interface ShownPackage {
	group: PackageGroup;
	/** Rows after the filters, in the chosen order. */
	rows: BenchmarkRow[];
}

/** Packages with at least one row on the tab, in the run's order. */
export function shownPackages(
	packages: PackageGroup[],
	opts: { tab: TableTab; pkg: string; re: RegExp | null; sort: Sort | null }
): ShownPackage[] {
	const out: ShownPackage[] = [];
	for (const group of packagesIn(packages, opts.pkg)) {
		const rows = rowsOf(group, opts.tab, opts.re);
		if (rows.length > 0) out.push({ group, rows: sortRows(rows, opts.sort) });
	}
	return out;
}

// --- sorting -----------------------------------------------------------------------

export const sortKeys = ['n', 'ns', 'ci', 'mbs', 'bop', 'allocs', 'delta'] as const;
export type SortKey = (typeof sortKeys)[number];
export interface Sort {
	key: SortKey;
	desc: boolean;
}

/** Reads sort=ns (ascending) or sort=-delta (descending); null for the run's order. */
export function parseSort(s: string): Sort | null {
	const desc = s.startsWith('-');
	const key = desc ? s.slice(1) : s;
	return (sortKeys as readonly string[]).includes(key) ? { key: key as SortKey, desc } : null;
}

export function sortParam(s: Sort | null): string | null {
	return s === null ? null : (s.desc ? '-' : '') + s.key;
}

/**
 * The order after a click on a column header: largest first, then smallest
 * first, then the run's order again.
 */
export function nextSort(cur: Sort | null, key: SortKey): Sort | null {
	if (cur?.key !== key) return { key, desc: true };
	return cur.desc ? { key, desc: false } : null;
}

/**
 * The value a column sorts by. A change that is not significant sorts as
 * no change, as the table shows it ("~").
 */
function sortValue(row: BenchmarkRow, key: SortKey): number | null {
	switch (key) {
		case 'n':
			return row.n;
		case 'ns':
			return row.secPerOp;
		case 'ci':
			return row.ciPct;
		case 'mbs':
			return row.bytesPerSec;
		case 'bop':
			return row.bytesPerOp;
		case 'allocs':
			return row.allocsPerOp;
		case 'delta':
			if (row.delta === null) return null;
			return row.delta.significant ? row.delta.pct : 0;
	}
}

/** Rows in the given order; missing values go last either way. Ties keep the run's order. */
export function sortRows(rows: BenchmarkRow[], sort: Sort | null): BenchmarkRow[] {
	if (sort === null) return rows;
	const sign = sort.desc ? -1 : 1;
	return rows.toSorted((a, b) => {
		const va = sortValue(a, sort.key);
		const vb = sortValue(b, sort.key);
		if (va === null || vb === null) return va === vb ? 0 : va === null ? 1 : -1;
		return sign * (va - vb);
	});
}

// --- columns -----------------------------------------------------------------------

/** Columns that Choose columns can hide; their keys go into cols. */
export const optionalColumns = [
	{ key: 'n', label: 'N' },
	{ key: 'ci', label: '±' },
	{ key: 'mbs', label: 'MB/s' },
	{ key: 'bop', label: 'B/op' },
	{ key: 'allocs', label: 'allocs/op' },
	{ key: 'custom', label: 'Custom metrics' },
	{ key: 'delta', label: 'Change against previous' },
	{ key: 'history', label: 'Last 6 releases' },
	{ key: 'links', label: 'Links' }
] as const;
export type ColumnKey = (typeof optionalColumns)[number]['key'];

// --- cells -------------------------------------------------------------------------

/** "BenchmarkPhrase" and "/phrase-16": the parent in link colour, the rest muted. */
export function nameParts(row: BenchmarkRow): { parent: string; rest: string } {
	const i = row.name.indexOf('/');
	const parent = i < 0 ? row.name : row.name.slice(0, i);
	const sub = i < 0 ? '' : row.name.slice(i);
	// go test leaves the suffix out when GOMAXPROCS is 1.
	return { parent, rest: sub + (row.procs === 1 ? '' : `-${row.procs}`) };
}

/**
 * A custom metric as go test prints it. The store keeps units tidied the
 * way benchstat does (ns/token as sec/token); they are printed back in ns.
 */
export function customText(c: { unit: string; value: number }): { value: string; unit: string } {
	if (c.unit.startsWith('sec/')) {
		return { value: formatGoTest(c.value * 1e9), unit: 'ns/' + c.unit.slice(4) };
	}
	return { value: formatPlain(c.value), unit: c.unit };
}

/** Custom metrics the table cell shows before "+N"; the Benchmark page shows all. */
export const customShown = 2;

/** A custom metric as one string: "312 values". */
export function customLabel(c: { unit: string; value: number }): string {
	const t = customText(c);
	return `${t.value} ${t.unit}`;
}

/** Number of releases the sparkline covers. */
export const historyLength = 6;

/** The newest points of a row's history with the runs they belong to. */
export function recentHistory(
	row: BenchmarkRow,
	runs: RunRef[]
): { values: (number | null)[]; title: string } {
	const values = row.history.slice(-historyLength);
	const labels = runs.slice(-historyLength).map((r) => r.label);
	const title = values
		.map((v, i) => `${labels[i] ?? ''}: ${v === null ? 'not run' : formatSeconds(v)}`)
		.join('\n');
	return { values, title };
}

/** "phrase_test.go and 3 more", or null without test files. */
export function filesText(files: string[]): string | null {
	if (files.length === 0) return null;
	return files.length === 1 ? files[0] : `${files[0]} and ${files.length - 1} more`;
}
