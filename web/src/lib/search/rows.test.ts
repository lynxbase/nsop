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
	repo: 'OrlovEvgeny/go-mcache'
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
			searchGroups(response(['.', 'internal/radix']), null, several)[0].rows.map((r) => r.detail);
		expect(details(true)).toEqual([
			'OrlovEvgeny/go-mcache',
			'OrlovEvgeny/go-mcache · internal/radix'
		]);
		expect(details(false)).toEqual(['(root)', 'internal/radix']);
	});
});
