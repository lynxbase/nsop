import { describe, expect, test } from 'vitest';
import { formatRatio } from '#lib/format.ts';
import { defaultFilters, findSuite, niceTicks, suiteView, timeRatio } from './compute.ts';
import { releaseScores, searchSystems } from './suites.ts';

const jsonbench = findSuite('jsonbench')!;

describe('suiteView', () => {
	test('ranks the systems by the geometric mean of their ratios', () => {
		const view = suiteView(jsonbench, defaultFilters);
		expect(view.ranked.map((r) => [r.system.name, formatRatio(r.scores.combined)])).toEqual([
			['ClickHouse', '×1.57'],
			['LynxDB', '×1.83'],
			['VictoriaLogs', '×3.04'],
			['GreptimeDB', '×3.68'],
			['StarRocks', '×4.06'],
			['Apache Doris', '×6.64'],
			['Elasticsearch', '×7.94'],
			['OpenSearch', '×40.99'],
			['DuckDB', '×126.85']
		]);
		expect(view.pending.map((p) => p.run.status)).toEqual(['queued', 'failed']);
	});

	test('adds 10 ms to both times of a ratio', () => {
		expect(timeRatio(0.128, 0.049)).toBeCloseTo(0.138 / 0.059);
		const duckdb = suiteView(jsonbench, defaultFilters).ranked.find(
			(r) => r.system.key === 'duckdb'
		)!;
		expect(formatRatio(duckdb.hot.q1.ratio)).toBe('×4773.42');
	});

	test('measures the second LynxDB row against the same best values', () => {
		const view = suiteView(jsonbench, { ...defaultFilters, second: '26.12.1.106' });
		const second = view.ranked.find((r) => r.second)!;
		expect(formatRatio(second.scores.combined)).toBe('×1.97');
		expect(view.ranked.filter((r) => !r.second).map((r) => r.scores.combined)).toEqual(
			suiteView(jsonbench, defaultFilters).ranked.map((r) => r.scores.combined)
		);
	});

	test('takes the best values from the systems the filters leave', () => {
		const view = suiteView(jsonbench, { ...defaultFilters, systems: ['lynxdb', 'duckdb'] });
		expect(view.ranked.map((r) => r.system.key)).toEqual(['lynxdb', 'duckdb']);
		expect(view.ranked[0].hot.q2.ratio).toBe(1);
	});
});

test('releaseScores reports the score the Systems screen shows', () => {
	const scores = (version: string) => releaseScores('lynxbase/lynxdb', version)!;
	const ranked = suiteView(jsonbench, defaultFilters).ranked;
	const lynxdb = ranked.find((r) => r.system.key === 'lynxdb')!;
	const s = scores('26.12.2.9');
	expect(s.jsonbench).toMatchObject({
		state: 'ok',
		score: lynxdb.scores.combined,
		place: 2,
		of: 9
	});
	expect(s.jsonbench.href).toBe('/systems/jsonbench?lynxdb=26.12.2.9');
	expect(s.clickbench).toEqual({ state: 'queued', href: null });
	// The fixture has ClickBench scores but no runs to open on the Systems screen.
	expect(scores('26.12.1.106').clickbench).toMatchObject({ state: 'ok', href: null });
	const older = ['26.12.1.106', '26.11.1.896', '0.2.5'].map(scores);
	expect(
		older.map((s) =>
			s.jsonbench.state === 'ok' ? [formatRatio(s.jsonbench.score), s.jsonbench.place] : null
		)
	).toEqual([
		['×1.97', 2],
		['×2.41', 2],
		['×3.62', 3]
	]);
	expect(scores('0.2.4').jsonbench).toEqual({ state: 'not-run', href: null });
	expect(releaseScores('LynxBase/LynxDB', '26.12.2.9')).not.toBeNull();
	expect(releaseScores('lynxbase/filetrace', '26.12.2.9')).toBeNull();
});

describe('searchSystems', () => {
	const search = (terms: string[], filters: { key: string; value: string }[] = []) =>
		searchSystems({ terms, filters }, 10);

	test('matches query texts in any language and system names', () => {
		expect(search(['uniqExact']).hits.map((h) => h.title)).toEqual(['JSONBench Q2']);
		expect(search(['count_uniq']).hits.map((h) => h.query)).toEqual(['q2']);
		expect(search(['victorialogs']).total).toBe(5);
		expect(search(['DISTINCT', 'quickwit']).hits.map((h) => h.query)).toEqual(['q2']);
	});

	test('limits by suite and needs a term or a suite', () => {
		expect(search([], [{ key: 'suite', value: 'jsonbench' }]).total).toBe(5);
		expect(search(['q2'], [{ key: 'suite', value: 'clickbench' }]).total).toBe(0);
		expect(search([]).total).toBe(0);
	});

	test('reports LynxDB against the fastest system', () => {
		const [hit] = search(['q2']).hits;
		expect(formatRatio(hit.ratio!)).toBe('×1.64');
		expect(hit.href).toBe('/systems/jsonbench/q2');
		expect(hit.detail).toBe('aggregation query · 1000m · m6i.8xlarge');
	});
});

test('niceTicks steps by 1, 2, 2.5 or 5', () => {
	expect(niceTicks(9.84)).toEqual([0, 2.5, 5, 7.5, 10]);
	expect(niceTicks(7.12)).toEqual([0, 2, 4, 6, 8]);
});
