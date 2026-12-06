import { afterEach, describe, expect, it } from 'vitest';
import {
	benchmarkUrl,
	canonicalRunPath,
	compareUrl,
	param,
	parseBenchmarkPath,
	queryUrl,
	releasesUrl,
	releaseUrl,
	searchUrl,
	sectionOf,
	setRepositoryCount,
	systemsUrl,
	withParams
} from './url';

describe('benchmark route', () => {
	it('keeps readable characters and encodes the rest', () => {
		expect(benchmarkUrl({ ref: '26.12.2.9' }, 'pkg/vec', 'BenchmarkHash/bytes=8')).toBe(
			'/r/26.12.2.9/b/pkg/vec/BenchmarkHash/bytes=8'
		);
		expect(
			benchmarkUrl({ ref: '26.12.2.9' }, 'pkg/q', 'BenchmarkX/a b?#%', { tab: 'profile' })
		).toBe('/r/26.12.2.9/b/pkg/q/BenchmarkX/a%20b%3F%23%25?tab=profile');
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
		expect(benchmarkUrl({ ref: '1.0.4' }, '.', 'BenchmarkCacheGet')).toBe(
			'/r/1.0.4/b/BenchmarkCacheGet'
		);
		expect(parseBenchmarkPath('BenchmarkCacheGet/n=10')).toEqual({
			pkg: '.',
			name: 'BenchmarkCacheGet/n=10'
		});
	});
});

describe('address of a run', () => {
	const env = 'dc4942fac865';
	const run = { id: '20261205T205714Z-e394d3a', ref: '26.12.2.9', environmentId: env };
	const at = (path: string, search = '') => ({ pathname: path, search, hash: '' });

	it('links a run by its address when it has one', () => {
		expect(releaseUrl({ ...run, address: `26.12.2.9@${env}` })).toBe(`/r/26.12.2.9@${env}`);
		expect(benchmarkUrl({ ...run, address: `26.12.2.9@${env}` }, '.', 'BenchmarkX')).toBe(
			`/r/26.12.2.9@${env}/b/BenchmarkX`
		);
	});

	it("gives a run page the given ref with the run's environment, keeping the rest", () => {
		expect(canonicalRunPath(at('/r/26.12.2.9/b/pkg/q/BenchmarkX', '?tab=profile'), run)).toBe(
			`/r/26.12.2.9@${env}/b/pkg/q/BenchmarkX?tab=profile`
		);
		expect(canonicalRunPath(at('/r/latest'), run)).toBe(`/r/latest@${env}`);
		expect(canonicalRunPath(at('/r/26.12.2.9@DC4942'), run)).toBe(`/r/26.12.2.9@${env}`);
		expect(canonicalRunPath(at('/r/perf%2Fin-subquery-value-set'), run)).toBe(
			`/r/perf%2Fin-subquery-value-set@${env}`
		);
		// A branch with an @ of its own keeps it.
		expect(canonicalRunPath(at('/r/fix@deadbeef'), run)).toBe(`/r/fix@deadbeef@${env}`);
		expect(canonicalRunPath(at(`/r/26.12.2.9@${env}`), run)).toBeNull();
		expect(canonicalRunPath(at(`/r/${run.id}`), run)).toBeNull();
	});

	it('keeps the @ of addresses in Compare parameters', () => {
		expect(compareUrl({ base: `26.12.1.106@${env}`, head: `26.12.2.9@${env}` })).toBe(
			`/compare?base=26.12.1.106@${env}&head=26.12.2.9@${env}`
		);
	});
});

describe('repository of a link', () => {
	afterEach(() => setRepositoryCount(1));

	// Two repositories can tag the same version.
	const mcache = { ref: '1.0.4', repo: 'OrlovEvgeny/go-mcache' };
	const uncloud = { ref: '1.0.4', repo: 'psviderski/uncloud' };

	it('leaves repo out when the store holds one repository', () => {
		setRepositoryCount(1);
		expect(releaseUrl(mcache)).toBe('/r/1.0.4');
		expect(benchmarkUrl(mcache, 'pkg', 'BenchmarkGet')).toBe('/r/1.0.4/b/pkg/BenchmarkGet');
		expect(compareUrl({ repo: mcache.repo, base: '1.0.3', head: '1.0.4' })).toBe(
			'/compare?base=1.0.3&head=1.0.4'
		);
		expect(searchUrl({ q: 'get', repo: mcache.repo })).toBe('/search?q=get');
		expect(releasesUrl({ repo: [mcache.repo] })).toBe('/');
	});

	it('names the repository of each run when the store holds several', () => {
		setRepositoryCount(3);
		expect(releaseUrl(mcache)).toBe('/r/1.0.4?repo=OrlovEvgeny%2Fgo-mcache');
		expect(releaseUrl(uncloud, { tab: 'log' })).toBe('/r/1.0.4?repo=psviderski%2Funcloud&tab=log');
		expect(benchmarkUrl(uncloud, 'pkg', 'BenchmarkGet')).toBe(
			'/r/1.0.4/b/pkg/BenchmarkGet?repo=psviderski%2Funcloud'
		);
		expect(compareUrl({ repo: mcache.repo, base: '1.0.3', head: '1.0.4' })).toBe(
			'/compare?repo=OrlovEvgeny%2Fgo-mcache&base=1.0.3&head=1.0.4'
		);
		expect(searchUrl({ q: 'get', repo: uncloud.repo })).toBe(
			'/search?q=get&repo=psviderski%2Funcloud'
		);
		expect(releasesUrl({ repo: [mcache.repo, uncloud.repo] })).toBe(
			'/?repo=OrlovEvgeny%2Fgo-mcache%2Cpsviderski%2Funcloud'
		);
	});

	it('leaves repo out for a run whose repository is not known', () => {
		setRepositoryCount(3);
		expect(releaseUrl({ ref: '1.0.4' })).toBe('/r/1.0.4');
		expect(releaseUrl({ ref: '1.0.4', repo: null })).toBe('/r/1.0.4');
		expect(compareUrl({})).toBe('/compare');
	});
});

describe('Systems and Query routes', () => {
	afterEach(() => setRepositoryCount(1));

	it('carry the API filter names, and repo as every other page does', () => {
		setRepositoryCount(1);
		expect(
			queryUrl('jsonbench', 'q2', { repo: 'lynxbase/lynxdb', lang: ['lynxdb', 'clickhouse'] })
		).toBe('/systems/jsonbench/q2?lang=lynxdb%2Cclickhouse');
		// The Systems screen hands its scale, machine and own version to a query; unset ones stay out.
		expect(
			queryUrl('jsonbench', 'q2', {
				repo: 'lynxbase/lynxdb',
				scale: null,
				machine: 'm6i.8xlarge',
				version: '26.12.1.106'
			})
		).toBe('/systems/jsonbench/q2?machine=m6i.8xlarge&version=26.12.1.106');
		setRepositoryCount(3);
		expect(
			systemsUrl('jsonbench', {
				repo: 'lynxbase/lynxdb',
				version: '26.12.2.9',
				machine: 'm6i.8xlarge',
				systems: ['lynxdb', 'clickhouse'],
				types: []
			})
		).toBe(
			'/systems/jsonbench?repo=lynxbase%2Flynxdb&version=26.12.2.9&machine=m6i.8xlarge&systems=lynxdb%2Cclickhouse'
		);
		expect(queryUrl('jsonbench', 'q2', { repo: 'lynxbase/lynxdb', scale: '1m' })).toBe(
			'/systems/jsonbench/q2?repo=lynxbase%2Flynxdb&scale=1m'
		);
		expect(systemsUrl()).toBe('/systems');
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
