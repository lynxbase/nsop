import { describe, expect, it } from 'vitest';
import { benchmarkUrl, param, parseBenchmarkPath, sectionOf, withParams } from './url';

describe('benchmark route', () => {
	it('keeps readable characters and encodes the rest', () => {
		expect(benchmarkUrl('26.12.2.9', 'pkg/vec', 'BenchmarkHash/bytes=8')).toBe(
			'/r/26.12.2.9/b/pkg/vec/BenchmarkHash/bytes=8'
		);
		expect(benchmarkUrl('26.12.2.9', 'pkg/q', 'BenchmarkX/a b?#%', { tab: 'profile' })).toBe(
			'/r/26.12.2.9/b/pkg/q/BenchmarkX/a%20b%3F%23%25?tab=profile'
		);
	});

	it('splits package and name at the first Benchmark segment', () => {
		expect(parseBenchmarkPath('pkg/colstore/tokenfilter/BenchmarkPhrase/phrase')).toEqual({
			pkg: 'pkg/colstore/tokenfilter',
			name: 'BenchmarkPhrase/phrase'
		});
		expect(parseBenchmarkPath('pkg/vec/BenchmarkHash/BenchmarkInner')).toEqual({
			pkg: 'pkg/vec',
			name: 'BenchmarkHash/BenchmarkInner'
		});
		expect(parseBenchmarkPath('pkg/vec')).toBeNull();
	});

	it('leaves the root package out of the path', () => {
		expect(benchmarkUrl('1.0.4', '.', 'BenchmarkCacheGet')).toBe('/r/1.0.4/b/BenchmarkCacheGet');
		expect(parseBenchmarkPath('BenchmarkCacheGet/n=10')).toEqual({
			pkg: '.',
			name: 'BenchmarkCacheGet/n=10'
		});
	});
});

describe('view state', () => {
	const url = new URL('http://x/r/26.12.2.9?tab=changed&q=Hash&closed=pkg%2Fvec#runlog');

	it('changes some parameters and keeps the others', () => {
		expect(withParams(url, { tab: null, q: 'Phrase' })).toBe(
			'/r/26.12.2.9?q=Phrase&closed=pkg%2Fvec#runlog'
		);
		expect(withParams(url, { closed: ['pkg/vec', 'pkg/query'] })).toBe(
			'/r/26.12.2.9?tab=changed&q=Hash&closed=pkg%2Fvec%2Cpkg%2Fquery#runlog'
		);
	});

	it('reads typed parameters with defaults', () => {
		expect(param.oneOf(url, 'tab', ['all', 'changed'] as const, 'all')).toBe('changed');
		expect(param.oneOf(url, 'q', ['all', 'changed'] as const, 'all')).toBe('all');
		expect(param.list(url, 'closed')).toEqual(['pkg/vec']);
		expect(param.number(url, 'zoom', 0)).toBe(0);
	});

	it('maps paths to header sections', () => {
		expect(sectionOf('/')).toBe('releases');
		expect(sectionOf('/r/26.12.2.9/b/pkg/vec/BenchmarkHash')).toBe('releases');
		expect(sectionOf('/compare')).toBe('compare');
		expect(sectionOf('/systems/jsonbench/q2')).toBe('systems');
		expect(sectionOf('/search')).toBeNull();
	});
});
