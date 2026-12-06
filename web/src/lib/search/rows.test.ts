import { describe, expect, it } from 'vitest';
import type { RunRef, SearchResponse } from '#lib/api/types.ts';
import { searchGroups } from './rows.ts';

const run: RunRef = {
	id: '20261006T111928Z-f013678',
	ref: '1.0.4',
	kind: 'release',
	version: '1.0.4',
	label: '1.0.4',
	commit: 'f013678dfad6d28679c81b193ec3983f3b208337',
	shortCommit: 'f013678',
	branch: 'master',
	date: '2026-10-06T11:19:28Z',
	status: 'ok',
	repo: 'OrlovEvgeny/go-mcache',
	environmentId: '6ccec965df30',
	address: '1.0.4@6ccec965df30'
};

function response(pkgs: string[]): SearchResponse {
	return {
		query: 'get',
		parsed: { terms: ['get'], filters: [], error: null },
		repositories: [run.repo],
		runs: [run],
		counts: { benchmarks: pkgs.length, functions: 0, commits: 0 },
		benchmarks: pkgs.map((pkg) => ({
			pkg,
			name: 'BenchmarkCacheGet',
			secPerOp: 8.8e-9,
			delta: null,
			matches: [],
			run
		})),
		functions: [],
		commits: []
	};
}

describe('benchmark hits', () => {
	it('name the root package by its repository alone, or as (root)', () => {
		const details = (several: boolean) =>
			searchGroups(response(['.', 'internal/radix']), several)[0].rows.map((r) => r.detail);
		expect(details(true)).toEqual([
			'OrlovEvgeny/go-mcache',
			'OrlovEvgeny/go-mcache · internal/radix'
		]);
		expect(details(false)).toEqual(['(root)', 'internal/radix']);
	});
});

describe('commit hits', () => {
	it('link a commit in no release to GitHub, or to nothing without a GitHub name', () => {
		const row = (url: string | null) => {
			const res = response([]);
			res.counts.commits = 1;
			res.commits = [
				{
					commit: {
						sha: run.commit,
						short: run.shortCommit,
						subject: 'Faster gets',
						type: 'perf',
						label: 'Performance',
						date: run.date,
						url
					},
					release: null,
					before: null,
					matches: [],
					repo: run.repo
				}
			];
			return searchGroups(res)[2].rows[0];
		};
		const linked = row('https://github.com/OrlovEvgeny/go-mcache/commit/' + run.commit);
		expect(linked.href).toBe('https://github.com/OrlovEvgeny/go-mcache/commit/' + run.commit);
		expect(linked.detail).toBe('in no release yet · opens the commit on GitHub');
		const bare = row(null);
		expect(bare.href).toBeNull();
		expect(bare.detail).toBe('in no release yet');
	});
});
