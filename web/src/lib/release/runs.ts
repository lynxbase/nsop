// The Releases screen: which runs show, how they group, and the two runs
// ticked for Compare.

import type { RepoMachine, Repository, RunRef, RunSummary } from '#lib/api/types.ts';

export const shows = ['all', 'releases', 'nightly', 'failed'] as const;
export type Show = (typeof shows)[number];

/** Runs that have rows to compare; queued, running and failed runs have none. */
export function hasResults(run: { status: RunRef['status'] }): boolean {
	return run.status === 'ok' || run.status === 'partial';
}

/** The machine the Releases page lists the runs of. */
export interface MachineView {
	/** The machines of the repositories shown, by key, with their runs; empty when there is one. */
	machines: RepoMachine[];
	/** Key of the machine listed; null when every run is on one machine. */
	selected: string | null;
	/** Key of the machine listed without the machine parameter. */
	fallback: string | null;
	/** Whether the page lists the run. */
	shows: (run: RunSummary) => boolean;
}

/**
 * The machine of the machine parameter when a repository shown has runs on
 * it; else each repository's default machine, the machine of its newest run
 * with results, and the selector names that of the first repository with
 * several. Runs of two machines are never listed together.
 */
export function machineView(repos: Repository[], param: string): MachineView {
	const byKey = new Map<string, RepoMachine>();
	for (const repo of repos) {
		for (const m of repo.machines) {
			const seen = byKey.get(m.key);
			byKey.set(m.key, seen ? { ...seen, runs: seen.runs + m.runs } : { ...m });
		}
	}
	if (byKey.size <= 1) return { machines: [], selected: null, fallback: null, shows: () => true };
	const machines = [...byKey.values()].sort((a, b) => (a.key < b.key ? -1 : 1));
	const fallback = (repos.find((r) => r.machines.length > 1) ?? repos[0]).defaultMachine;
	if (byKey.has(param)) {
		return { machines, selected: param, fallback, shows: (run) => run.machineKey === param };
	}
	const defaults = new Map(repos.map((r) => [r.slug, r.defaultMachine]));
	return {
		machines,
		selected: fallback,
		fallback,
		shows: (run) => run.machineKey === defaults.get(run.repo)
	};
}

/**
 * True when the filter text is part of the run's version, label, ref or
 * commit (full or short), ignoring case.
 */
export function matchesRun(run: RunSummary, q: string): boolean {
	const t = q.trim().toLowerCase();
	if (t === '') return true;
	return [run.version ?? '', run.label, run.ref, run.commit].some((s) =>
		s.toLowerCase().includes(t)
	);
}

function shown(run: RunSummary, show: Show): boolean {
	switch (show) {
		case 'all':
			return true;
		case 'releases':
			return run.kind === 'release';
		case 'nightly':
			return run.kind === 'nightly';
		case 'failed':
			return run.status === 'failed' || run.status === 'partial';
	}
}

export interface RunGroup {
	key: string;
	title: string;
	note: string | null;
	runs: RunSummary[];
}

/**
 * The table's groups after filtering: releases, nightly runs per branch,
 * then other commits, each newest first by its date (release date for
 * releases). Groups without rows are left out. Runs of several repositories
 * interleave by date.
 */
export function groupRuns(runs: RunSummary[], q: string, show: Show, several = false): RunGroup[] {
	const visible = runs.filter((r) => shown(r, show) && matchesRun(r, q));
	const byDate = (a: RunSummary, b: RunSummary) => Date.parse(b.date) - Date.parse(a.date);

	const groups: RunGroup[] = [];
	const add = (key: string, title: string, note: string | null, rows: RunSummary[]) => {
		if (rows.length > 0) groups.push({ key, title, note, runs: rows.toSorted(byDate) });
	};

	add(
		'release',
		'Releases',
		null,
		visible.filter((r) => r.kind === 'release')
	);
	const nightly = visible.filter((r) => r.kind === 'nightly');
	const branches = [...new Set(nightly.map((r) => r.branch ?? ''))];
	for (const b of branches) {
		add(
			`nightly:${b}`,
			b ? `Nightly on ${b}` : 'Nightly',
			several
				? 'micro benchmarks only, compared with the night before in the same repository'
				: 'micro benchmarks only, compared with the night before',
			nightly.filter((r) => (r.branch ?? '') === b)
		);
	}
	add(
		'commit',
		'Other commits',
		null,
		visible.filter((r) => r.kind === 'commit')
	);
	return groups;
}

/**
 * How the sel parameter names a ticked run: its ref, and in a store of
 * several repositories its repository too, "OrlovEvgeny/go-mcache@1.0.4",
 * since two repositories can tag the same version.
 */
export function selectionKey(run: RunRef, several: boolean): string {
	return several ? `${run.repo}@${run.ref}` : run.ref;
}

/**
 * The selection after ticking or unticking a run's key. At most two runs
 * stay ticked: ticking a third drops the one ticked first.
 */
export function toggleSelection(sel: string[], key: string): string[] {
	if (sel.includes(key)) return sel.filter((k) => k !== key);
	return [...sel, key].slice(-2);
}

/**
 * Base and head for Compare from two ticked runs: the older run is the
 * base. null unless exactly two ticked keys name runs with results. The
 * two may be of different repositories, which Compare does not take.
 */
export function comparePair(
	runs: RunSummary[],
	sel: string[],
	several = false
): { base: RunSummary; head: RunSummary } | null {
	const picked = sel
		.map((key) => runs.find((r) => selectionKey(r, several) === key))
		.filter((r): r is RunSummary => r !== undefined && hasResults(r));
	if (picked.length !== 2) return null;
	const [a, b] = picked;
	const da = Date.parse(a.date);
	const db = Date.parse(b.date);
	// Runs list newest first, so on equal dates the later one in the list is older.
	const aOlder = da < db || (da === db && runs.indexOf(a) > runs.indexOf(b));
	return aOlder ? { base: a, head: b } : { base: b, head: a };
}

/**
 * The run's command as the title row shows it: cut at a word before max
 * characters and marked with "…", so a long package list keeps the row on
 * one line. Its title holds the whole command.
 */
export function shortCommand(command: string, max = 72): string {
	if (command.length <= max) return command;
	const cut = command.lastIndexOf(' ', max - 2);
	return command.slice(0, cut > 0 ? cut : max - 2) + ' …';
}

/** go test flags that take no value. */
const boolFlags = new Set([
	'-benchmem',
	'-cover',
	'-failfast',
	'-fullpath',
	'-json',
	'-race',
	'-short',
	'-v'
]);

/**
 * A go test command or its flags in pieces that each stay on one line: a
 * flag with its value, any other word alone, and the "…" of a cut command
 * with the word before it. "-benchtime 30ms -count 10 -benchmem ./..." gives
 * "-benchtime 30ms", "-count 10", "-benchmem", "./...".
 */
export function splitFlags(flags: string): string[] {
	const out: string[] = [];
	let wantsValue = false;
	for (const word of flags.split(/\s+/).filter((w) => w !== '')) {
		if (out.length > 0 && (word === '…' || (wantsValue && !word.startsWith('-')))) {
			out[out.length - 1] += ' ' + word;
			wantsValue = false;
			continue;
		}
		out.push(word);
		wantsValue = word.startsWith('-') && !word.includes('=') && !boolFlags.has(word);
	}
	return out;
}

/** The micro benchmarks cell: "142", or "118 of 131" for a run that did not finish them all. */
export function benchmarksText(run: RunSummary): string {
	if (run.benchmarks === 0 && run.benchmarksExpected === 0) return '';
	if (run.benchmarks < run.benchmarksExpected) {
		return `${run.benchmarks} of ${run.benchmarksExpected}`;
	}
	return String(run.benchmarks);
}

/**
 * The geomean cell: nothing to compare, a change that rounds to 0.0%
 * (shown as "~"), or a change in percent.
 */
export function geomeanCell(
	pct: number | null
): { kind: 'none' } | { kind: 'same'; pct: number } | { kind: 'change'; pct: number } {
	if (pct === null) return { kind: 'none' };
	if (Math.abs(pct) < 0.05) return { kind: 'same', pct };
	return { kind: 'change', pct };
}
