// The suites of a store as the fixture holds them: LynxDB's results on
// JSONBench and ClickBench, the Systems and Query screens that show them, and
// what the Releases page and search draw from them. Only index.ts loads this
// module, and only on the dev server with the fixture switched on.

import { queryUrl, systemsUrl } from '#lib/url.ts';
import { defaultFilters, findSuite, placeOf, queryView, suiteView } from './compute.ts';
import { defaultMachine, defaultScale, repo, runs, suites, summaries, systems } from './fixture.ts';
import type { SuiteKey } from './types.ts';

export { findQuery, findSuite } from './compute.ts';
export { default as QueryScreen } from './QueryScreen.svelte';
export { default as SuiteScreen } from './SuiteScreen.svelte';
export { repo } from './fixture.ts';

/** The suite that /systems opens. */
export const defaultSuite: SuiteKey = suites[0].key;

/** href is null where the Systems screen has no runs of the suite to show. */
export type SuiteScore =
	| { state: 'ok'; score: number; place: number; of: number; href: string | null }
	| { state: 'queued' | 'not-run'; href: string | null };

/**
 * A release's combined score and place on JSONBench and ClickBench at their
 * default scale and machine; null when its repository has no suites. Slugs
 * are compared without regard to case.
 */
export function releaseScores(
	repository: string,
	version: string
): { jsonbench: SuiteScore; clickbench: SuiteScore } | null {
	if (repository.toLowerCase() !== repo) return null;
	return {
		jsonbench: suiteScore('jsonbench', version),
		clickbench: suiteScore('clickbench', version)
	};
}

function suiteScore(key: SuiteKey, version: string): SuiteScore {
	const suite = findSuite(key)!;
	const shown = runs.some((r) => r.suite === key);
	const href = shown ? systemsUrl(key, { lynxdb: version }) : null;
	const suiteHref = shown ? systemsUrl(key) : null;
	const run = runs.find(
		(r) =>
			r.suite === key &&
			r.system === 'lynxdb' &&
			r.version === version &&
			r.scale === defaultScale &&
			r.machine === defaultMachine
	);
	if (run?.status === 'ok') {
		const view = suiteView(suite, { ...defaultFilters, lynxdb: version });
		const main = view.ranked.find((r) => r.system.key === 'lynxdb' && !r.second)!;
		return {
			state: 'ok',
			score: main.scores.combined,
			place: placeOf(view, main.id, 'combined'),
			of: view.ranked.length,
			href
		};
	}
	if (run?.status === 'queued') return { state: 'queued', href: suiteHref };

	const summary = summaries.find((s) => s.suite === key && s.version === version);
	if (summary?.state === 'ok') {
		return { state: 'ok', score: summary.score, place: summary.place, of: summary.of, href };
	}
	if (summary?.state === 'queued') return { state: 'queued', href: suiteHref };
	return { state: 'not-run', href: null };
}

export interface SystemHit {
	suite: string;
	query: string;
	/** "JSONBench Q2" */
	title: string;
	/** The LynxDB query on one line, shortened. */
	text: string;
	/** "aggregation query · 1000m · m6i.8xlarge" */
	detail: string;
	/** LynxDB's best hot run against the fastest system's; null without a LynxDB result. */
	ratio: number | null;
	href: string;
}

/** Longest text of a hit before it is cut with an ellipsis. */
const hitTextLength = 90;

/** Filters of the search syntax that only apply to micro benchmarks; with one, there are no systems hits. */
const microFilters = new Set(['pkg', 'func', 'is']);

/**
 * Queries of every suite that match all terms. A term matches a suite name, a
 * query name or title, a query text in any language or a system name,
 * ignoring case; suite: limits the suites, re: matches a regular expression
 * against the same fields. Without terms, re: or suite: there are no hits.
 */
export function searchSystems(
	parsed: { terms: string[]; filters: { key: string; value: string }[] },
	limit: number
): { total: number; hits: SystemHit[] } {
	const terms = parsed.terms.map((t) => t.toLowerCase()).filter((t) => t !== '');
	const suiteFilter = parsed.filters
		.filter((f) => f.key === 'suite')
		.map((f) => f.value.toLowerCase());
	const patterns: RegExp[] = [];
	for (const f of parsed.filters) {
		if (f.key !== 're') continue;
		try {
			patterns.push(new RegExp(f.value, 'i'));
		} catch {
			return { total: 0, hits: [] };
		}
	}
	if (parsed.filters.some((f) => microFilters.has(f.key))) return { total: 0, hits: [] };
	// The suites measure one repository; repo: matches part of its slug.
	if (parsed.filters.some((f) => f.key === 'repo' && !repo.includes(f.value.toLowerCase()))) {
		return { total: 0, hits: [] };
	}
	if (terms.length === 0 && patterns.length === 0 && suiteFilter.length === 0) {
		return { total: 0, hits: [] };
	}

	const hits: SystemHit[] = [];
	for (const suite of suites) {
		if (
			suiteFilter.length > 0 &&
			!suiteFilter.some((v) => v === suite.key || v === suite.label.toLowerCase())
		) {
			continue;
		}
		const at = runs.filter(
			(r) => r.suite === suite.key && r.scale === defaultScale && r.machine === defaultMachine
		);
		const names = systems.filter((s) => at.some((r) => r.system === s.key)).map((s) => s.name);
		for (const q of suite.queries) {
			const fields = [
				suite.label,
				q.label,
				q.title,
				...Object.values(q.texts).filter((t): t is string => t !== null),
				...names
			];
			const lower = fields.map((f) => f.toLowerCase());
			const match =
				terms.every((t) => lower.some((f) => f.includes(t))) &&
				patterns.every((p) => fields.some((f) => p.test(f)));
			if (!match) continue;
			hits.push({
				suite: suite.key,
				query: q.key,
				title: `${suite.label} ${q.label}`,
				text: oneLine(q.texts.lynxdb ?? ''),
				detail: `${q.kind} · ${defaultScale} · ${defaultMachine}`,
				ratio:
					queryView(suite, q, defaultScale, defaultMachine).rows.find(
						(r) => r.system.key === 'lynxdb'
					)?.ratio ?? null,
				href: queryUrl(suite.key, q.key)
			});
		}
	}
	return { total: hits.length, hits: hits.slice(0, limit) };
}

function oneLine(text: string): string {
	const s = text.replace(/\s+/g, ' ').trim();
	return s.length > hitTextLength ? s.slice(0, hitTextLength - 1).trimEnd() + '…' : s;
}
