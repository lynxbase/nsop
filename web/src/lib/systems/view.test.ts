import { describe, expect, it } from 'vitest';
import type { MachineInfo, RankedResult, RunSummary, SuiteFigure } from '#lib/api/types.ts';
import {
	clearPlace,
	compareBars,
	completedText,
	figureCell,
	figureText,
	machineText,
	resultMachineTitle,
	profileTypeOf,
	profileWords,
	queriesText,
	scaleLabel,
	systemsText
} from './view.ts';

const m6i: MachineInfo = { key: 'm6i.8xlarge', label: 'm6i.8xlarge', spec: null };
const column = { repo: 'lynxbase/lynxdb', suite: 'jsonbench', scale: '1000m' };

function figure(f: Partial<SuiteFigure>): SuiteFigure {
	return {
		suite: 'jsonbench',
		title: 'JSONBench',
		scale: '1000m',
		state: 'not-run',
		metric: 'combined',
		score: null,
		place: null,
		of: null,
		result: null,
		machine: null,
		failure: null,
		...f
	};
}

function run(
	kind: RunSummary['kind'],
	suites?: SuiteFigure[],
	repo = 'lynxbase/lynxdb'
): Pick<RunSummary, 'kind' | 'repo' | 'suites'> {
	return { kind, repo, suites };
}

describe('figureCell', () => {
	it('shows the score and place of an ok or partial result', () => {
		const ok = figure({ state: 'ok', score: 1.8312, place: 2, of: 9, machine: m6i });
		expect(figureCell(run('release', [ok]), column, true)).toEqual({
			kind: 'score',
			text: '×1.83',
			place: '2 of 9',
			chip: null,
			title: null,
			machine: 'm6i.8xlarge',
			where: '2 of 9 on m6i.8xlarge'
		});
		const partial = figure({ ...ok, state: 'partial', failure: 'q4 timed out' });
		expect(figureCell(run('release', [partial]), column, true)).toMatchObject({
			kind: 'score',
			chip: 'partial',
			title: 'q4 timed out'
		});
	});

	it('gives each suite column the place of its own figure', () => {
		const click = figure({
			suite: 'clickbench',
			scale: '100m',
			state: 'other-environment',
			machine: m6i
		});
		const json = figure({ state: 'ok', score: 1.95, place: 2, of: 4, machine: m6i });
		const r = run('release', [click, json]);
		const clickColumn = { repo: 'lynxbase/lynxdb', suite: 'clickbench', scale: '100m' };
		expect(figureCell(r, clickColumn, true)).toMatchObject({ kind: 'elsewhere' });
		expect(figureCell(r, column, false)).toMatchObject({
			kind: 'score',
			text: '×1.95',
			place: '2 of 4'
		});
	});

	it('names the failure, the other machine, or why there is nothing', () => {
		const failed = figure({ state: 'failed', failure: 'load ran out of disk', machine: m6i });
		expect(figureCell(run('release', [failed]), column, true)).toEqual({
			kind: 'failed',
			title: 'load ran out of disk'
		});
		const elsewhere = figure({ state: 'other-environment', machine: m6i });
		expect(figureCell(run('release', [elsewhere]), column, true)).toEqual({
			kind: 'elsewhere',
			text: 'on m6i.8xlarge',
			machine: 'm6i.8xlarge'
		});
		expect(figureCell(run('release', [figure({})]), column, true)).toEqual({
			kind: 'muted',
			text: 'not run'
		});
		expect(figureCell(run('nightly', [figure({})]), column, true)).toEqual({
			kind: 'muted',
			text: '–'
		});
	});

	it('says no suites once for a repository without suite results', () => {
		const other = run('release', undefined, 'OrlovEvgeny/go-mcache');
		expect(figureCell(other, column, true)).toEqual({ kind: 'muted', text: 'no suites' });
		expect(figureCell(other, column, false)).toEqual({ kind: 'empty' });
		const mcache = { repo: 'OrlovEvgeny/go-mcache', suite: 'cachebench', scale: '1m' };
		expect(figureCell(run('release', [figure({})]), mcache, false)).toEqual({ kind: 'empty' });
	});
});

describe('figureText', () => {
	it('reads as the Release page lists it', () => {
		const ok = figure({ state: 'ok', score: 1.8312, place: 2, of: 9, machine: m6i });
		expect(figureText(ok)).toBe('JSONBench 1000m ×1.83, 2 of 9 on m6i.8xlarge');
		const click = figure({ suite: 'clickbench', title: 'ClickBench', scale: '100m' });
		expect(figureText({ ...click, state: 'other-environment', machine: m6i })).toBe(
			'ClickBench 100m measured on m6i.8xlarge, another environment'
		);
	});

	it('names the hot score of a suite without a combined one', () => {
		const hot = figure({
			title: 'SearchBench',
			scale: '1b',
			state: 'ok',
			metric: 'hot',
			score: 12.17,
			place: 7,
			of: 17
		});
		expect(figureText(hot)).toBe('SearchBench 1b hot ×12.17, 7 of 17');
	});
});

describe('profile of a query', () => {
	it('shows the type the URL picks when the pprof holds it, else the first listed', () => {
		expect(profileTypeOf(['cpu'], '')).toBe('cpu');
		expect(profileTypeOf(['cpu'], 'alloc_space')).toBe('cpu');
		const heap = ['alloc_space', 'alloc_objects', 'inuse_space'] as const;
		expect(profileTypeOf(heap, '')).toBe('alloc_space');
		expect(profileTypeOf(heap, 'inuse_space')).toBe('inuse_space');
	});

	it('names the profile and what its widths measure', () => {
		expect(profileWords('cpu')).toEqual({ title: 'CPU profile', width: 'CPU time' });
		expect(profileWords('inuse_space')).toEqual({ title: 'heap profile', width: 'bytes in use' });
	});
});

describe('clearPlace', () => {
	const box = (x0: number, y0: number) => ({ x0, x1: x0 + 100, y0, y1: y0 + 11 });

	it('takes the first place that meets no obstacle', () => {
		// Above the line at the right end meets the last value; below is free.
		const value = box(450, 95);
		expect(clearPlace([box(480, 100), box(480, 118), box(50, 100)], [value])).toBe(1);
		expect(clearPlace([box(480, 100), box(480, 118)], [])).toBe(0);
	});

	it('falls back to the place with fewest overlaps', () => {
		const obstacles = [box(480, 100), box(480, 118), box(60, 118)];
		expect(
			clearPlace(
				[box(480, 100), box(480, 118), box(50, 100), box(50, 118)],
				[...obstacles, box(40, 100)]
			)
		).toBe(0);
	});
});

describe('compareBars', () => {
	const row = (key: string, hot: number, score: number | null) =>
		({
			result: { system: key },
			completed: { cold: 3, hot, of: 3 },
			scores: { combined: score, cold: 1, hot: score, load: hot, storage: null }
		}) as unknown as RankedResult;
	const rows = [row('fast', 2, 1), row('full', 3, 4), row('none', 0, null), row('slow', 2, 2)];
	const order = (metric: 'combined' | 'hot' | 'load', scoring: 'nsop' | 'searchbench') =>
		[...rows].sort((a, b) => compareBars(a, b, metric, scoring)).map((r) => r.result.system);

	it('puts more completed queries first under searchbench, then the smaller score, none last', () => {
		expect(order('hot', 'searchbench')).toEqual(['full', 'fast', 'slow', 'none']);
		expect(order('combined', 'nsop')).toEqual(['fast', 'slow', 'full', 'none']);
		expect(order('load', 'searchbench')).toEqual(['none', 'fast', 'slow', 'full']);
	});

	it('counts the queries of the kind a metric is over', () => {
		expect(completedText(rows[0], 'hot')).toBe('2/3');
		expect(completedText(rows[0], 'cold')).toBe('3/3');
		expect(completedText(rows[0], 'storage')).toBe('');
	});
});

describe('systemsText', () => {
	const of = (...keys: string[]) => keys.map((system) => ({ system }));

	it('counts the systems ranked and names the failed ones', () => {
		expect(systemsText(of('clickhouse', 'lynxdb', 'duckdb'), of('quickwit'))).toBe(
			'3 systems, 1 failed'
		);
		expect(systemsText(of('lynxdb', 'lynxdb', 'clickhouse'), [])).toBe('2 systems');
		expect(systemsText(of('lynxdb'), [])).toBe('1 system');
		expect(systemsText([], of('quickwit'))).toBe('1 failed');
		expect(systemsText([], [])).toBeNull();
	});
});

describe('machineText', () => {
	it('adds the spec to the label once', () => {
		const spec = '32 cores, 125 GiB, gp3 1.5 TB';
		expect(machineText({ key: 'm6i.8xlarge', label: 'm6i.8xlarge', spec })).toBe(
			`m6i.8xlarge (${spec})`
		);
		expect(
			machineText({
				key: '6ccec965df30',
				label: 'Apple M4 Pro, 12 cores, 24 GiB',
				spec: '12 cores, 24 GiB'
			})
		).toBe('Apple M4 Pro, 12 cores, 24 GiB');
		expect(machineText({ key: 'm', label: 'm', spec: null })).toBe('m');
	});
});

describe('resultMachineTitle', () => {
	it("names a result's own hardware, note and disk", () => {
		const env = {
			id: '1c0a2f3e4d5b',
			machine: '32vcpu-128gb',
			name: '32vcpu-128gb',
			machineType: null,
			cpu: null,
			cores: 32,
			memoryBytes: 128 * 2 ** 30,
			os: null,
			arch: null,
			nodes: 1,
			osVersion: null,
			kernel: null,
			disk: null,
			note: 'GCP n2-standard-32, 3 TB pd-ssd'
		};
		expect(resultMachineTitle(env)).toBe(
			'32 vCPU · 128 GiB\nEnvironment: 32vcpu-128gb, ID 1c0a2f3e4d5b\nNote: GCP n2-standard-32, 3 TB pd-ssd'
		);
	});
});

describe('queriesText', () => {
	it('gives a range of numbered queries and counts the others', () => {
		expect(queriesText(['Q0', 'Q1', 'Q42'])).toBe('Q0–Q42');
		expect(queriesText(['GET', 'SET', 'MIXED'])).toBe('3 queries');
		expect(queriesText(['Q1'])).toBe('1 query');
		expect(queriesText(['Q1', 'WARM2'])).toBe('2 queries');
	});
});

describe('scaleLabel', () => {
	it('names round row counts in words', () => {
		expect(scaleLabel(1e9)).toBe('1 billion');
		expect(scaleLabel(1e8)).toBe('100 million');
		expect(scaleLabel(99997497)).toBe('99,997,497');
	});
});
