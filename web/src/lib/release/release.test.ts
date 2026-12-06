import { expect, test } from 'vitest';
import type { BenchmarkRow, PackageGroup, Repository, RunSummary } from '#lib/api/types.ts';
import {
	comparePair,
	groupRuns,
	machineView,
	selectionKey,
	shortCommand,
	splitFlags,
	toggleSelection
} from './runs.ts';
import { customText, nameFilter, nextSort, shownPackages, sortRows, tabCounts } from './table.ts';

function run(
	ref: string,
	kind: RunSummary['kind'],
	date: string,
	status: RunSummary['status'] = 'ok',
	repo = 'lynxbase/lynxdb'
) {
	return {
		id: `${repo}/${ref}`,
		ref,
		kind,
		version: kind === 'release' ? ref : null,
		label: kind === 'release' ? ref : `main @ ${ref}`,
		commit: ref + '00',
		shortCommit: ref,
		branch: 'main',
		date,
		status,
		repo,
		machineKey: 'm6i.8xlarge',
		benchmarks: 1,
		benchmarksExpected: 1,
		previous: null,
		geomeanPct: null,
		faster: null,
		slower: null,
		failure: null,
		hasLog: true
	} satisfies RunSummary;
}

function row(name: string, secPerOp: number, delta: BenchmarkRow['delta']): BenchmarkRow {
	return {
		name,
		procs: 8,
		n: 1,
		samples: 6,
		secPerOp,
		ciPct: 1,
		bytesPerSec: null,
		bytesPerOp: null,
		allocsPerOp: null,
		custom: [],
		delta,
		history: [],
		src: null,
		test: null,
		profiles: []
	};
}

test('ticking a third run drops the one ticked first', () => {
	expect(toggleSelection(['a', 'b'], 'c')).toEqual(['b', 'c']);
	expect(toggleSelection(['a', 'b'], 'a')).toEqual(['b']);
});

test('the older of two ticked runs is the base; runs without results do not count', () => {
	const runs = [
		run('n2', 'nightly', '2026-12-06T02:00:00Z'),
		run('1.2', 'release', '2026-12-05T10:00:00Z'),
		run('x', 'commit', '2026-12-07T02:00:00Z', 'failed')
	];
	expect(comparePair(runs, ['n2', '1.2'])).toMatchObject({
		base: { ref: '1.2' },
		head: { ref: 'n2' }
	});
	expect(comparePair(runs, ['n2', 'x'])).toBeNull();
});

test('a version two repositories tag names the run of the ticked row', () => {
	const runs = [
		run('1.0.4', 'release', '2026-11-06T10:00:00Z', 'ok', 'psviderski/uncloud'),
		run('1.0.4', 'release', '2026-10-06T11:00:00Z', 'ok', 'OrlovEvgeny/go-mcache'),
		run('1.0.3', 'release', '2026-07-06T14:00:00Z', 'ok', 'OrlovEvgeny/go-mcache')
	];
	const [uncloud, mcache, older] = runs;
	expect(selectionKey(mcache, true)).toBe('OrlovEvgeny/go-mcache@1.0.4');
	expect(selectionKey(mcache, false)).toBe('1.0.4');

	const sel = [selectionKey(older, true), selectionKey(mcache, true)];
	expect(comparePair(runs, sel, true)).toMatchObject({
		base: { id: older.id },
		head: { id: mcache.id }
	});
	// Across repositories the pair is there, for the page to refuse.
	const across = comparePair(runs, [selectionKey(uncloud, true), selectionKey(older, true)], true);
	expect([across?.base.repo, across?.head.repo]).toEqual([older.repo, uncloud.repo]);
});

test('groups keep releases first, newest release date first, and drop empty groups', () => {
	const runs = [
		run('n1', 'nightly', '2026-12-06T02:00:00Z'),
		run('1.1', 'release', '2026-11-01T00:00:00Z'),
		run('1.2', 'release', '2026-12-01T00:00:00Z')
	];
	const groups = groupRuns(runs, '', 'all');
	expect(groups.map((g) => [g.title, g.runs.map((r) => r.ref)])).toEqual([
		['Releases', ['1.2', '1.1']],
		['Nightly on main', ['n1']]
	]);
	expect(groupRuns(runs, '1.1', 'all').map((g) => g.key)).toEqual(['release']);
});

test('an invalid regexp is reported and filters nothing', () => {
	expect(nameFilter('Hash[')).toEqual({ re: null, error: 'unterminated character class' });
	expect(nameFilter('hash')?.re?.test('BenchmarkHash128')).toBe(true);
});

test('a header click sorts largest first, then smallest first, then restores the order', () => {
	const s1 = nextSort(null, 'delta');
	const s2 = nextSort(s1, 'delta');
	expect([s1, s2, nextSort(s2, 'delta')]).toEqual([
		{ key: 'delta', desc: true },
		{ key: 'delta', desc: false },
		null
	]);
});

test('a change that is not significant sorts as none, and missing changes go last', () => {
	const rows = [
		row('BenchmarkA', 1, null),
		row('BenchmarkB', 1, { pct: 9, significant: false }),
		row('BenchmarkC', 1, { pct: 3, significant: true }),
		row('BenchmarkD', 1, { pct: -2, significant: true })
	];
	const names = (s: Parameters<typeof sortRows>[1]) => sortRows(rows, s).map((r) => r.name);
	expect(names({ key: 'delta', desc: true })).toEqual([
		'BenchmarkC',
		'BenchmarkB',
		'BenchmarkD',
		'BenchmarkA'
	]);
	expect(names({ key: 'delta', desc: false })).toEqual([
		'BenchmarkD',
		'BenchmarkB',
		'BenchmarkC',
		'BenchmarkA'
	]);
});

test('tab counts and shown packages follow the package and name filters', () => {
	const packages: PackageGroup[] = [
		{
			pkg: 'pkg/a',
			files: [],
			geomeanPct: null,
			faster: 1,
			slower: 1,
			benchmarks: [
				row('BenchmarkHash', 1, { pct: -5, significant: true }),
				row('BenchmarkSort', 1, { pct: 5, significant: true }),
				row('BenchmarkHashSet', 1, { pct: 1, significant: false })
			]
		},
		{
			pkg: 'pkg/b',
			files: [],
			geomeanPct: null,
			faster: 0,
			slower: 0,
			benchmarks: [row('BenchmarkX', 1, null)]
		}
	];
	const re = nameFilter('hash').re;
	expect(tabCounts(packages, '', re)).toEqual({ all: 2, changed: 1, faster: 1, slower: 0 });
	expect(tabCounts(packages, 'pkg/b', null)).toEqual({ all: 1, changed: 0, faster: 0, slower: 0 });
	const slower = shownPackages(packages, { tab: 'slower', pkg: '', re: null, sort: null });
	expect(slower.map((p) => [p.group.pkg, p.rows.map((r) => r.name)])).toEqual([
		['pkg/a', ['BenchmarkSort']]
	]);
});

test('custom metrics in seconds print back in nanoseconds as go test wrote them', () => {
	expect(customText({ unit: 'sec/token', value: 4.7635e-9 })).toEqual({
		value: '4.763',
		unit: 'ns/token'
	});
	expect(customText({ unit: 'values', value: 312 })).toEqual({ value: '312', unit: 'values' });
});

test('a long command is cut at a word and marked', () => {
	const cmd =
		"go test -run '^$' -bench . -benchmem -count 10 -benchtime 30ms ./pkg/colstore/tokenfilter ./pkg/vec";
	expect(shortCommand(cmd)).toBe(
		"go test -run '^$' -bench . -benchmem -count 10 -benchtime 30ms …"
	);
	expect(shortCommand('go test ./pkg/vec')).toBe('go test ./pkg/vec');
});

test('flags keep their values', () => {
	expect(splitFlags('-benchtime 30ms -count 10 -benchmem')).toEqual([
		'-benchtime 30ms',
		'-count 10',
		'-benchmem'
	]);
	expect(
		splitFlags("go test -run '^$' -bench . -benchmem -count 10 -benchtime 100ms ./...")
	).toEqual([
		'go',
		'test',
		"-run '^$'",
		'-bench .',
		'-benchmem',
		'-count 10',
		'-benchtime 100ms',
		'./...'
	]);
	expect(splitFlags('go test -count 10 …')).toEqual(['go', 'test', '-count 10 …']);
});

function repository(
	slug: string,
	defaultMachine: string,
	runs: Record<string, number>
): Repository {
	return {
		slug,
		module: 'example.com/' + slug,
		github: slug,
		url: null,
		runs: Object.values(runs).reduce((a, b) => a + b, 0),
		lastRunAt: '2026-12-06T00:00:00Z',
		machines: Object.entries(runs).map(([key, n]) => ({
			key,
			label: key,
			spec: null,
			runs: n,
			environment: {
				id: key,
				machine: key,
				name: null,
				machineType: key,
				cpu: null,
				cores: null,
				memoryBytes: null,
				os: null,
				arch: null,
				nodes: 1,
				osVersion: null,
				kernel: null,
				disk: null,
				note: null
			}
		})),
		defaultMachine
	};
}

test("runs of two machines list one machine at a time, the newest run's by default", () => {
	const repo = repository('acme/toy', 'c8g.4xlarge', { '32vcpu-128gb': 3, 'c8g.4xlarge': 3 });
	const a = {
		...run('1.1.0', 'release', '2026-11-15T10:00:00Z', 'ok', 'acme/toy'),
		machineKey: '32vcpu-128gb'
	};
	const b = { ...a, id: 'b', machineKey: 'c8g.4xlarge' };

	const byDefault = machineView([repo], '');
	expect(byDefault.machines.map((m) => [m.key, m.runs])).toEqual([
		['32vcpu-128gb', 3],
		['c8g.4xlarge', 3]
	]);
	expect([byDefault.selected, byDefault.fallback]).toEqual(['c8g.4xlarge', 'c8g.4xlarge']);
	expect([a, b].filter(byDefault.shows)).toEqual([b]);

	const chosen = machineView([repo], '32vcpu-128gb');
	expect([chosen.selected, chosen.fallback]).toEqual(['32vcpu-128gb', 'c8g.4xlarge']);
	expect([a, b].filter(chosen.shows)).toEqual([a]);
	// A machine no run is on shows the default one.
	expect(machineView([repo], 'm6i.8xlarge').selected).toBe('c8g.4xlarge');
});

test('runs of one machine show no machine selector and all runs', () => {
	const view = machineView([repository('acme/toy', 'c8g.4xlarge', { 'c8g.4xlarge': 3 })], 'x');
	expect(view.machines).toEqual([]);
	expect(view.selected).toBeNull();
	expect(view.shows(run('1.1.0', 'release', '2026-11-15T10:00:00Z'))).toBe(true);
});
