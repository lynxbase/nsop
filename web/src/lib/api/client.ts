// Typed calls to the nsop API (docs/architecture.md, "API"). Every call
// takes an optional AbortSignal. Identical requests in flight share one
// fetch, and answers are kept in memory for a few minutes so that going back
// to a page renders at once. Answers are shared between callers: treat them
// as read-only.

import { untrack } from 'svelte';
import { loading } from '#lib/loading.svelte.ts';
import type {
	BenchmarkDetail,
	CompareResponse,
	ProfileResponse,
	ProfileSourceResponse,
	ProfileType,
	QueryProfile,
	QueryView,
	RunDetail,
	RunsResponse,
	SearchResponse,
	SearchScope,
	SourceResponse,
	SuitesResponse,
	SuiteView
} from './types';

const base = '/api/v1';
const maxAge = 5 * 60_000;
const maxEntries = 64;

/** A failed API call: the HTTP status (0 when the server was not reached) and the server's message. */
export class ApiError extends Error {
	readonly status: number;
	readonly url: string;

	constructor(status: number, message: string, url: string) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.url = url;
	}
}

export interface RequestOptions {
	signal?: AbortSignal;
	/** Skip the in-memory cache; a request already in flight is still shared. */
	fresh?: boolean;
}

type Query = Record<string, string | number | null | undefined>;

/** The URL of an API path with its query; null and undefined parameters are left out. */
export function apiUrl(path: string, query: Query = {}): string {
	const search = new URLSearchParams();
	for (const [k, v] of Object.entries(query)) {
		if (v !== null && v !== undefined) search.set(k, String(v));
	}
	const s = search.toString();
	return base + path + (s ? '?' + s : '');
}

/**
 * A run as the API names it: a ref, and the slug of its repository. Without
 * repo the server looks the ref up in every repository and the newest match
 * wins.
 */
export interface RunAt {
	ref: string;
	repo?: string | null;
	/** Key of the machine to resolve ref on; without it, the repository's default machine first. */
	onMachine?: string | null;
}

/** The path and query of a run-scoped endpoint. */
function runUrl(run: RunAt, path = '', query: Query = {}): string {
	return apiUrl('/runs/' + encodeURIComponent(run.ref) + path, {
		repo: run.repo,
		machine: run.onMachine,
		...query
	});
}

// --- JSON endpoints ------------------------------------------------------------

/**
 * Every repository, and the runs of those in repo, newest first; without
 * repo the runs of the 20 most recently active repositories.
 */
export function getRuns(
	q: { repo?: readonly string[] } = {},
	opts?: RequestOptions
): Promise<RunsResponse> {
	return getJSON(apiUrl('/runs', { repo: q.repo?.length ? q.repo.join(',') : null }), opts);
}

/** One run: metadata, summary against its previous run, benchmark table. */
export function getRun(run: RunAt, opts?: RequestOptions): Promise<RunDetail> {
	return getJSON(runUrl(run), opts, onceInRun);
}

export function getBenchmark(
	run: RunAt,
	pkg: string,
	name: string,
	opts?: RequestOptions
): Promise<BenchmarkDetail> {
	return getJSON(runUrl(run, '/benchmark', { pkg, name }), opts, onceInBenchmark);
}

/** A profile's call tree and functions; with base, a run of the same repository, both runs merged for a diff. */
export function getProfile(
	run: RunAt,
	q: { pkg: string; name: string; type: ProfileType; base?: string | null },
	opts?: RequestOptions
): Promise<ProfileResponse> {
	return getJSON(runUrl(run, '/profile', q), opts);
}

/** The lines of one function with flat and cum values. func is the full symbol. */
export function getProfileSource(
	run: RunAt,
	q: { pkg: string; name: string; type: ProfileType; func: string },
	opts?: RequestOptions
): Promise<ProfileSourceResponse> {
	return getJSON(runUrl(run, '/profile/source', q), opts);
}

/** Lines of a source file at the run's commit; start and end are 1-based and inclusive. */
export function getSource(
	run: RunAt,
	q: { path: string; start?: number; end?: number },
	opts?: RequestOptions
): Promise<SourceResponse> {
	return getJSON(runUrl(run, '/source', q), opts);
}

/** head against base, two runs of repo, in one metric (sec/op when left out). */
export function getCompare(
	q: {
		repo?: string | null;
		base: string;
		head: string;
		metric?: string | null;
		machine?: string | null;
	},
	opts?: RequestOptions
): Promise<CompareResponse> {
	return getJSON(apiUrl('/compare', q), opts, onceInCompare);
}

/**
 * Search in the repositories of repo (a comma-separated list), all without
 * it; in names the one run to search, the newest release of each repository
 * when left out.
 */
export function search(
	q: {
		q: string;
		in?: string | null;
		repo?: string | null;
		scope?: SearchScope | null;
		limit?: number | null;
	},
	opts?: RequestOptions
): Promise<SearchResponse> {
	return getJSON(apiUrl('/search', q), opts);
}

// --- suites ----------------------------------------------------------------------

/** The repositories with suite results and their suites; empty when the store holds none. */
export function getSuites(opts?: RequestOptions): Promise<SuitesResponse> {
	return getJSON(apiUrl('/suites'), opts);
}

/** The parameters of the Systems screen's request; null and empty values are left out. */
export interface SuiteViewQuery {
	repo?: string | null;
	scale?: string | null;
	machine?: string | null;
	systems?: readonly string[];
	types?: readonly string[];
	version?: string | null;
	second?: string | null;
}

/** One suite at one scale and machine, ranked by the server. */
export function getSuiteView(
	suite: string,
	q: SuiteViewQuery,
	opts?: RequestOptions
): Promise<SuiteView> {
	return getJSON(
		apiUrl('/suites/' + encodeURIComponent(suite), {
			...q,
			systems: q.systems?.length ? q.systems.join(',') : null,
			types: q.types?.length ? q.types.join(',') : null
		}),
		opts
	);
}

/** One query of a suite across systems and the own system's revisions. */
export function getSuiteQuery(
	suite: string,
	query: string,
	q: {
		repo?: string | null;
		scale?: string | null;
		machine?: string | null;
		version?: string | null;
	},
	opts?: RequestOptions
): Promise<QueryView> {
	return getJSON(
		apiUrl(`/suites/${encodeURIComponent(suite)}/queries/${encodeURIComponent(query)}`, q),
		opts
	);
}

/** The profile view of a query, at the path QueryInsight.profile names. */
export function getQueryProfile(
	path: string,
	type: ProfileType,
	opts?: RequestOptions
): Promise<QueryProfile> {
	return getJSON(withQuery(path, { type }), opts);
}

/** A text file of a suite result, such as the explain output QueryInsight.explain names. */
export function getText(path: string, opts?: RequestOptions): Promise<string> {
	return get(path, opts, 'text') as Promise<string>;
}

/** path, an API path that may already have a query, with more parameters. */
function withQuery(path: string, query: Query): string {
	const [p, s = ''] = path.split('?');
	const search = new URLSearchParams(s);
	for (const [k, v] of Object.entries(query))
		if (v !== null && v !== undefined) search.set(k, String(v));
	const qs = search.toString();
	return p + (qs ? '?' + qs : '');
}

// --- downloads -------------------------------------------------------------------

/** All go test output of a run, text/plain; inline shows it in the browser. */
export const rawUrl = (run: RunAt, inline = false) =>
	runUrl(run, '/raw', { inline: inline ? 1 : null });
/** The runner log of a run, text/plain. */
export const logUrl = (run: RunAt) => runUrl(run, '/log');
/** The benchmark table of a run, text/csv. */
export const csvUrl = (run: RunAt) => runUrl(run, '/csv');
/** Every profile of a run as a zip file. */
export const profilesZipUrl = (run: RunAt) => runUrl(run, '/profiles.zip');
/** One .pprof file; type is cpu, mem or mutex. */
export const pprofUrl = (run: RunAt, pkg: string, name: string, type: 'cpu' | 'mem' | 'mutex') =>
	runUrl(run, '/pprof', { pkg, name, type });
/** The comparison in benchstat's text format, all units. */
export const benchstatUrl = (q: { repo?: string | null; base: string; head: string }) =>
	apiUrl('/compare/benchstat', q);
/** The comparison table, text/csv. */
export const compareCsvUrl = (q: {
	repo?: string | null;
	base: string;
	head: string;
	metric?: string | null;
}) => apiUrl('/compare/csv', q);

// --- fetching ----------------------------------------------------------------------

interface Inflight {
	promise: Promise<unknown>;
	controller: AbortController;
	/** Callers still waiting; the fetch is aborted when the last one gives up. */
	waiters: number;
}

const cache = new Map<string, { at: number; value: unknown }>();
const inflight = new Map<string, Inflight>();

function getJSON<T>(url: string, opts: RequestOptions = {}, once?: (v: T) => T): Promise<T> {
	return get(url, opts, 'json', once as ((v: unknown) => unknown) | undefined) as Promise<T>;
}

// The pages key their lists of benchmarks by name, and a key that repeats
// stops the page. The server lists each benchmark once, but a store can hold
// a run with a benchmark twice (docs/server.md), so the client makes sure:
// of entries with the same key, the last one stays, as the server keeps the
// later of two it cannot tell apart.

/** items with each key once, the last of the items with that key in its place. */
export function uniqueBy<T>(items: readonly T[], key: (item: T) => string): T[] {
	const last = new Map<string, number>();
	items.forEach((item, i) => last.set(key(item), i));
	return last.size === items.length
		? [...items]
		: items.filter((item, i) => last.get(key(item)) === i);
}

function onceInRun(d: RunDetail): RunDetail {
	if (!Array.isArray(d.packages)) return d;
	return {
		...d,
		packages: uniqueBy(d.packages, (p) => p.pkg).map((p) => ({
			...p,
			benchmarks: uniqueBy(p.benchmarks, (b) => b.name)
		}))
	};
}

function onceInBenchmark(d: BenchmarkDetail): BenchmarkDetail {
	if (!Array.isArray(d.siblings)) return d;
	return { ...d, siblings: uniqueBy(d.siblings, (r) => r.name) };
}

function onceInCompare(d: CompareResponse): CompareResponse {
	if (!Array.isArray(d.packages)) return d;
	return {
		...d,
		packages: uniqueBy(d.packages, (p) => p.pkg).map((p) => ({
			...p,
			rows: uniqueBy(p.rows, (r) => r.name)
		})),
		onlyBase: uniqueBy(d.onlyBase, (s) => s),
		onlyHead: uniqueBy(d.onlyHead, (s) => s)
	};
}

/** A GET through the cache; text answers are kept apart from JSON ones of the same URL. */
function get(
	path: string,
	opts: RequestOptions = {},
	kind: 'json' | 'text' = 'json',
	once?: (v: unknown) => unknown
): Promise<unknown> {
	const url = kind === 'json' ? path : 'text:' + path;
	if (!opts.fresh) {
		const hit = cache.get(url);
		if (hit && Date.now() - hit.at < maxAge) {
			// Map order is the eviction order: move the entry to the end.
			cache.delete(url);
			cache.set(url, hit);
			return Promise.resolve(hit.value);
		}
	}
	let f = inflight.get(url);
	if (!f) {
		const controller = new AbortController();
		const fetched = fetchBody(path, controller.signal, kind);
		const promise = once ? fetched.then(once) : fetched;
		const entry: Inflight = { promise, controller, waiters: 0 };
		f = entry;
		inflight.set(url, entry);
		promise.then(
			(value) => {
				cache.delete(url);
				cache.set(url, { at: Date.now(), value });
				while (cache.size > maxEntries) cache.delete(cache.keys().next().value!);
			},
			() => {}
		);
		promise.finally(() => forget(url, entry)).catch(() => {});
	}
	return wait(url, f, opts.signal);
}

/** Removes a fetch from the ones in flight, unless a newer one for the same URL took its place. */
function forget(url: string, f: Inflight) {
	if (inflight.get(url) === f) inflight.delete(url);
}

function wait(url: string, f: Inflight, signal?: AbortSignal): Promise<unknown> {
	if (signal?.aborted) return Promise.reject(signal.reason);
	f.waiters++;
	return new Promise((resolve, reject) => {
		const onAbort = () => {
			if (--f.waiters === 0) {
				// At once, so that a request made right after starts a fetch of its own.
				forget(url, f);
				f.controller.abort();
			}
			reject(signal!.reason);
		};
		signal?.addEventListener('abort', onAbort, { once: true });
		f.promise.then(
			(v) => {
				signal?.removeEventListener('abort', onAbort);
				f.waiters--;
				resolve(v);
			},
			(e) => {
				signal?.removeEventListener('abort', onAbort);
				f.waiters--;
				reject(e);
			}
		);
	});
}

async function fetchBody(
	url: string,
	signal: AbortSignal,
	kind: 'json' | 'text'
): Promise<unknown> {
	// Untracked, so an effect that calls the client does not depend on the
	// count and rerun (aborting its own request) when another request starts.
	untrack(() => loading.pending++);
	try {
		let res: Response;
		try {
			const accept = kind === 'json' ? 'application/json' : 'text/plain';
			res = await fetch(url, { signal, headers: { Accept: accept } });
		} catch (e) {
			if (signal.aborted) throw e;
			throw new ApiError(0, 'Could not reach the server.', url);
		}
		if (!res.ok) throw new ApiError(res.status, await errorMessage(res), url);
		return kind === 'json' ? await res.json() : await res.text();
	} finally {
		loading.pending--;
	}
}

/** The server's {"error": "..."} message, or the status text when the body has none. */
async function errorMessage(res: Response): Promise<string> {
	const text = await res.text().catch(() => '');
	try {
		const body = JSON.parse(text) as { error?: unknown };
		if (typeof body.error === 'string' && body.error) return body.error;
	} catch {
		// Not JSON: a proxy or a server that is not nsop.
	}
	const plain = text.trim();
	if (plain && !plain.startsWith('<') && plain.length <= 300) return plain;
	return res.statusText || `HTTP ${res.status}`;
}
