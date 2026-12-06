import { describe, expect, it } from 'vitest';
import type { CompareResponse, CompareRow, RunSummary } from '#lib/api/types.ts';
import { barScale, ciCell, compareView, defaultPair, scaledPair } from './compare.ts';

function row(name: string, base: number, head: number, significant: boolean): CompareRow {
	const stat = (median: number) => ({ median, ciPct: 1, values: [median] });
	return {
		name,
		procs: 12,
		base: stat(base),
		head: stat(head),
		delta: { pct: base === 0 ? null : (head / base - 1) * 100, significant },
		p: significant ? 0.001 : 0.5,
		test: null,
		profiles: []
	};
}

function response(higherIsBetter: boolean): CompareResponse {
	return {
		higherIsBetter,
		packages: [
			{
				pkg: 'pkg/a',
				geomeanPct: 0,
				changed: 2,
				unchanged: 1,
				rows: [
					row('BenchmarkUp', 100, 120, true),
					row('BenchmarkDown', 100, 90, true),
					row('BenchmarkSame', 100, 101, false)
				]
			},
			{
				pkg: 'pkg/b',
				geomeanPct: 0,
				changed: 1,
				unchanged: 0,
				rows: [row('BenchmarkBig', 100, 50, true)]
			}
		]
	} as CompareResponse;
}

describe('compareView', () => {
	it('counts a rise as slower for sec/op and as faster for B/s', () => {
		expect(compareView(response(false), 'all').counts).toEqual({
			all: 4,
			changed: 3,
			faster: 2,
			slower: 1
		});
		expect(compareView(response(true), 'all').counts).toEqual({
			all: 4,
			changed: 3,
			faster: 1,
			slower: 2
		});
	});

	it('keeps the rows of the toggle and orders the top lists by size', () => {
		const v = compareView(response(false), 'faster');
		expect(v.packages.map((p) => p.shown.map((r) => r.row.name))).toEqual([
			['BenchmarkDown'],
			['BenchmarkBig']
		]);
		expect(v.best.map((t) => t.row.name)).toEqual(['BenchmarkBig', 'BenchmarkDown']);
		expect(v.worst.map((t) => t.row.name)).toEqual(['BenchmarkUp']);
	});

	it('lists changed rows from worse to better, then the others in the run order', () => {
		const data = {
			higherIsBetter: false,
			packages: [
				{
					pkg: 'pkg/q',
					geomeanPct: 0,
					changed: 4,
					unchanged: 2,
					rows: [
						row('BenchmarkSame1', 100, 101, false),
						row('BenchmarkDown3', 100, 97, true),
						row('BenchmarkUp2', 100, 102, true),
						row('BenchmarkSame2', 100, 99, false),
						row('BenchmarkDown14', 100, 86, true),
						row('BenchmarkUp8', 100, 108, true)
					]
				}
			]
		} as CompareResponse;
		const names = (higherIsBetter: boolean) =>
			compareView({ ...data, higherIsBetter }, 'all').packages[0].rows.map((r) => r.row.name);
		expect(names(false)).toEqual([
			'BenchmarkUp8',
			'BenchmarkUp2',
			'BenchmarkDown3',
			'BenchmarkDown14',
			'BenchmarkSame1',
			'BenchmarkSame2'
		]);
		// For B/s a fall is the change for the worse.
		expect(names(true)).toEqual([
			'BenchmarkDown14',
			'BenchmarkDown3',
			'BenchmarkUp2',
			'BenchmarkUp8',
			'BenchmarkSame1',
			'BenchmarkSame2'
		]);
	});
});

describe('barScale', () => {
	it('rounds the largest change up to 1, 2, 4 or 5 times a power of ten, at least 0.5', () => {
		expect(barScale([-3.7, 1.6, null])).toBe(4);
		expect(barScale([4.2])).toBe(5);
		expect(barScale([-12])).toBe(20);
		expect(barScale([0.1])).toBe(0.5);
		expect(barScale([])).toBe(0.5);
	});
});

describe('ciCell', () => {
	it('leaves the interval of fewer than six samples empty and says why', () => {
		const five = [1, 2, 3, 4, 5];
		expect(ciCell({ median: 3, ciPct: null, values: five })).toEqual({
			text: '',
			title: 'The interval needs at least 6 samples; this run has 5'
		});
		expect(ciCell({ median: 3, ciPct: 1.6, values: [...five, 6] }).text).toBe('2%');
		expect(ciCell({ median: 0, ciPct: null, values: [...five, 6] }).text).toBe('?');
	});
});

describe('scaledPair', () => {
	it('prints both medians in one benchstat scale', () => {
		expect(scaledPair(989.9e-6, 1033.0e-6, 'sec/op')).toEqual(['989.9µ', '1033.0µ']);
		expect(scaledPair(1432.5, 1432, 'allocs/op')).toEqual(['1.433k', '1.432k']);
	});
});

describe('defaultPair', () => {
	const run = (ref: string, kind: RunSummary['kind'], previous: string | null) =>
		({
			ref,
			id: 'id-' + ref,
			kind,
			status: 'ok',
			benchmarks: 10,
			previous: previous ? { ref: previous } : null
		}) as RunSummary;
	const runs = [
		run('n2', 'nightly', 'n1'),
		run('n1', 'nightly', 'r2'),
		run('r2', 'release', 'r1'),
		run('r1', 'release', null)
	];

	it('fills head with the newest release and base with the run before head', () => {
		expect(defaultPair(runs, '', '')).toEqual({ base: 'r1', head: 'r2' });
		expect(defaultPair(runs, '', 'n2')).toEqual({ base: 'n1', head: 'n2' });
		expect(defaultPair(runs, 'n1', '')).toEqual({ base: 'n1', head: 'r2' });
		expect(defaultPair(runs, '', 'abcdef0')).toEqual({ base: null, head: 'abcdef0' });
	});

	it('leaves base empty for the oldest run', () => {
		expect(defaultPair(runs, '', 'r1')).toEqual({ base: null, head: 'r1' });
	});
});
