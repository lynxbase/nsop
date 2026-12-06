// URLs of the app's routes and the view state in their query parameters.
// docs/architecture.md, "Routes", lists every route and parameter.

import { goto } from '$app/navigation';
import { page } from '$app/state';

/** A query parameter value; null, undefined, '' and [] remove the parameter. */
export type ParamValue = string | number | boolean | string[] | null | undefined;
export type ParamUpdates = Record<string, ParamValue>;

// --- reading parameters ---------------------------------------------------------

/** A URL, such as page.url, or its search parameters. */
type Search = { readonly searchParams: Params } | Params;
type Params = { get(key: string): string | null };

function params(from: Search): Params {
	return 'searchParams' in from ? from.searchParams : from;
}

/** Typed readers of query parameters, each with a default for a missing or invalid value. */
export const param = {
	string(from: Search, key: string, fallback = ''): string {
		return params(from).get(key) ?? fallback;
	},

	/** One of the allowed values, as in tab=changed. */
	oneOf<T extends string>(from: Search, key: string, allowed: readonly T[], fallback: T): T {
		const v = params(from).get(key);
		return v !== null && (allowed as readonly string[]).includes(v) ? (v as T) : fallback;
	},

	number(from: Search, key: string, fallback: number): number {
		const v = params(from).get(key);
		if (v === null || v.trim() === '') return fallback;
		const n = Number(v);
		return Number.isFinite(n) ? n : fallback;
	},

	/** "1" or "true" is true, "0" or "false" false. */
	bool(from: Search, key: string, fallback = false): boolean {
		const v = params(from).get(key);
		if (v === '1' || v === 'true') return true;
		if (v === '0' || v === 'false') return false;
		return fallback;
	},

	/** A comma-separated list, as in cols=mbs,custom; empty items are dropped. */
	list(from: Search, key: string): string[] {
		const v = params(from).get(key);
		return v ? v.split(',').filter((s) => s !== '') : [];
	}
};

// --- changing parameters ---------------------------------------------------------

function setAll(search: URLSearchParams, updates: ParamUpdates) {
	for (const [key, v] of Object.entries(updates)) {
		if (v === null || v === undefined || v === '' || (Array.isArray(v) && v.length === 0)) {
			search.delete(key);
		} else if (Array.isArray(v)) {
			search.set(key, v.join(','));
		} else if (typeof v === 'boolean') {
			search.set(key, v ? '1' : '0');
		} else {
			search.set(key, String(v));
		}
	}
}

/**
 * The path and query of url with some parameters changed and the others
 * kept, for links such as tabs. Pass null for a parameter at its default so
 * the URL stays short.
 */
export function withParams(
	url: { readonly pathname: string; readonly search: string; readonly hash: string },
	updates: ParamUpdates
): string {
	const search = new URLSearchParams(url.search);
	setAll(search, updates);
	return url.pathname + query(search) + url.hash;
}

/**
 * Changes parameters of the current page without reloading it, keeping
 * scroll position and focus. replace: true replaces the history entry, for
 * input that changes with every key (filters); the default pushes one, for
 * choices the Back button should undo (tabs, metrics).
 */
export function setParams(updates: ParamUpdates, opts: { replace?: boolean } = {}): Promise<void> {
	return goto(withParams(page.url, updates), { replace: opts.replace ?? false, reset: false });
}

// An @ stays as it is, so that base=26.12.1.106@dc4942fac865 reads as written.
function query(search: URLSearchParams): string {
	const s = search.toString().replace(/%40/g, '@');
	return s ? '?' + s : '';
}

function withQuery(path: string, updates: ParamUpdates = {}): string {
	const search = new URLSearchParams();
	setAll(search, updates);
	return path + query(search);
}

// --- repositories -------------------------------------------------------------------

// A link to a run-scoped page carries repo only when the store holds more than
// one repository, so that the URLs of a store with one stay as they were. The
// root layout sets this from GET /runs before any page renders.
let severalRepositories = false;

/** Sets how many repositories the store holds. */
export function setRepositoryCount(n: number) {
	severalRepositories = n > 1;
}

/**
 * A run as a link names it: its address ("26.12.2.9@dc4942fac865") when
 * known, else a ref, and the slug of its repository when known.
 */
export interface RunLink {
	ref: string;
	address?: string;
	repo?: string | null;
}

/** The path segment of a run: its address, else its ref. */
export function runSegment(run: RunLink): string {
	return encodeSegment(run.address ?? run.ref);
}

function repoParam(repo: string | null | undefined): string | undefined {
	return severalRepositories && repo ? repo : undefined;
}

// --- routes -------------------------------------------------------------------------

/**
 * Percent-encodes one path segment. Characters a segment may hold as they
 * are (RFC 3986 pchar: letters, digits, -._~!$&'()*+,;=:@) stay, so
 * BenchmarkHash/bytes=8 reads as written.
 */
export function encodeSegment(s: string): string {
	return encodeURIComponent(s).replace(/%(21|24|26|27|28|29|2A|2B|2C|3B|3D|3A|40)/gi, (m) =>
		decodeURIComponent(m)
	);
}

function encodePath(path: string): string {
	return path.split('/').map(encodeSegment).join('/');
}

/** Releases, the start page. Parameters: repo (the repositories the reader chose), q, show, sel. */
export function releasesUrl(
	p: { repo?: string[]; q?: string; show?: string; sel?: string[] } = {}
): string {
	return withQuery('/', { ...p, repo: severalRepositories ? p.repo : undefined });
}

/** Release: one run's micro benchmarks. Parameters: repo, tab, pkg, q, cols, closed. */
export function releaseUrl(run: RunLink, p?: ParamUpdates): string {
	return withQuery(`/r/${runSegment(run)}`, { repo: repoParam(run.repo), ...p });
}

/**
 * Benchmark: one benchmark in one run, /r/{ref}/b/{pkg}/{name}; a benchmark
 * of the module's root package "." leaves the package out, as browsers drop
 * a "." segment. Parameters: repo, tab, metric, type, view, fn, zoom, src.
 */
export function benchmarkUrl(run: RunLink, pkg: string, name: string, p?: ParamUpdates): string {
	const dir = pkg === '.' ? '' : `${encodePath(pkg)}/`;
	return withQuery(`/r/${runSegment(run)}/b/${dir}${encodePath(name)}`, {
		repo: repoParam(run.repo),
		...p
	});
}

/**
 * Splits the decoded rest of a Benchmark route, "pkg/vec/BenchmarkHash/bytes=8",
 * into package and name: the package ends at the first segment that starts
 * with "Benchmark", and is the root package "." when that segment comes
 * first. null when there is no such segment.
 */
export function parseBenchmarkPath(rest: string): { pkg: string; name: string } | null {
	const segs = rest.split('/').filter((s) => s !== '');
	const i = segs.findIndex((s) => s.startsWith('Benchmark'));
	if (i < 0) return null;
	return { pkg: i === 0 ? '.' : segs.slice(0, i).join('/'), name: segs.slice(i).join('/') };
}

/**
 * The address a link should have named a run by, or null when given does:
 * the ref given with the run's environment, so that a ref without one, or
 * with a prefix of one, becomes an address that keeps naming a run of that
 * environment. A run id names its run as it is. The server redirects a
 * page it serves by the same rule.
 */
export function canonicalAddress(
	given: string,
	run: { id: string; environmentId: string }
): string | null {
	if (given === run.id) return null;
	const at = given.lastIndexOf('@');
	const env = given.slice(at + 1).toLowerCase();
	const ref =
		at >= 0 && env.length >= 6 && run.environmentId.startsWith(env) ? given.slice(0, at) : given;
	const address = `${ref}@${run.environmentId}`;
	return address === given ? null : address;
}

/**
 * The path and query of a run page (/r/{ref}...) with the run's segment
 * replaced by its canonical address, or null when it has it.
 */
export function canonicalRunPath(
	url: { readonly pathname: string; readonly search: string; readonly hash: string },
	run: { id: string; environmentId: string }
): string | null {
	const segs = url.pathname.split('/');
	const address = canonicalAddress(decodeURIComponent(segs[2] ?? ''), run);
	if (address === null) return null;
	segs[2] = encodeSegment(address);
	return segs.join('/') + url.search + url.hash;
}

/**
 * Compare: two runs of one repository, each named by its address. Parameters:
 * repo, base, head, metric, show.
 */
export function compareUrl(p: {
	repo?: string | null;
	base?: string;
	head?: string;
	metric?: string;
	show?: string;
}): string {
	const { repo, ...rest } = p;
	return withQuery('/compare', { repo: repoParam(repo), ...rest });
}

/**
 * Systems: one suite, or the default suite without one. Parameters: repo,
 * scale, machine, systems, types, metric, version, second.
 */
export function systemsUrl(suite?: string, p: ParamUpdates = {}): string {
	return withQuery(suite ? `/systems/${encodeSegment(suite)}` : '/systems', suiteParams(p));
}

/** Query: one query of a suite. Parameters: repo, scale, machine, lang. */
export function queryUrl(suite: string, query: string, p: ParamUpdates = {}): string {
	return withQuery(`/systems/${encodeSegment(suite)}/${encodeSegment(query)}`, suiteParams(p));
}

function suiteParams({ repo, ...rest }: ParamUpdates): ParamUpdates {
	return { repo: repoParam(typeof repo === 'string' ? repo : undefined), ...rest };
}

/** Full search results. Parameters: q, scope, in, repo (one repository to search in). */
export function searchUrl(p: {
	q: string;
	scope?: string;
	in?: string;
	repo?: string | null;
}): string {
	return withQuery('/search', { ...p, repo: repoParam(p.repo) });
}

/** The header section a path belongs to, for the underline in the header. */
export function sectionOf(pathname: string): 'releases' | 'compare' | 'systems' | null {
	if (pathname === '/' || pathname === '/r' || pathname.startsWith('/r/')) return 'releases';
	if (pathname === '/compare' || pathname.startsWith('/compare/')) return 'compare';
	if (pathname === '/systems' || pathname.startsWith('/systems/')) return 'systems';
	return null;
}
