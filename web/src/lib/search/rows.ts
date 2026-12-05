// Search results as the header panel and the full results page show them:
// four groups of rows, each row with the text it shows and the place it
// opens (docs/product.md, "Search").

import type { MatchRange, RunRef, SearchResponse, SearchScope } from '#lib/api/types.ts';
import {
	formatDate,
	formatDay,
	formatDelta,
	formatPct,
	formatRatio,
	formatSeconds
} from '#lib/format.ts';
import type { SystemHit } from '#lib/systems/suites.ts';
import { benchmarkUrl, compareUrl, releaseUrl } from '#lib/url.ts';
import { wordRanges } from './highlight.ts';

export type GroupKey = Exclude<SearchScope, 'all'>;

/** The scope chips and tabs, in the panel's order; Systems only where the store has suites. */
export function searchScopes(suites: boolean): SearchScope[] {
	const scopes: SearchScope[] = ['all', 'benchmarks', 'functions', 'commits'];
	return suites ? [...scopes, 'systems'] : scopes;
}

/** Names of the scope chips and tabs. */
export const scopeLabels: Record<SearchScope, string> = {
	all: 'All',
	benchmarks: 'Benchmarks',
	functions: 'Functions',
	commits: 'Releases and commits',
	systems: 'Systems'
};

export interface Row {
	/** Unique within its group. */
	key: string;
	/** Where the row opens; null when there is nowhere to go (no GitHub repository). */
	href: string | null;
	/** Opens outside the site, in a new tab. */
	external: boolean;
	/** The first line, in monospace, with the matched ranges set bold. */
	name: string;
	matches: MatchRange[];
	/** The muted second line. */
	detail: string;
	/** sec/op on the right, in dark monospace. */
	value?: string;
	/** The change after value: "~", "−9.8%". */
	change?: { text: string; tone: 'good' | 'bad' | 'muted' };
	/** Muted text on the right. */
	aside?: string;
	/** "GitHub ↗" on the right. */
	github?: boolean;
}

export interface Group {
	key: GroupKey;
	/** "Benchmarks in 26.12.2.9" */
	title: string;
	/** Matches in total; rows holds the first of them. */
	count: number;
	rows: Row[];
}

/**
 * The groups of a search, in the panel's order. Systems hits come from the
 * store's suites; null leaves the group out.
 */
export function searchGroups(
	res: SearchResponse,
	systems: { total: number; hits: SystemHit[] } | null
): Group[] {
	const label = res.runs.map((r) => r.label).join(', ');
	const groups: Group[] = [
		{
			key: 'benchmarks',
			title: `Benchmarks in ${label}`,
			count: res.counts.benchmarks,
			rows: res.benchmarks.map((b): Row => ({
				key: `${b.pkg} ${b.name}`,
				href: benchmarkUrl(b.run.ref, b.pkg, b.name),
				external: false,
				name: b.name,
				matches: b.matches,
				detail: b.pkg,
				value: formatSeconds(b.secPerOp),
				change: change(b.delta)
			}))
		},
		{
			key: 'functions',
			title: 'Functions in CPU profiles',
			count: res.counts.functions,
			rows: res.functions.map((f): Row => {
				const at = f.link ? `${f.link.file}:${f.link.line} · ` : '';
				if (f.benchmarks === 0 || !f.top) {
					return {
						key: f.name,
						href: f.link?.url || null,
						external: true,
						name: f.short,
						matches: f.matches,
						detail: at + (f.link?.url ? 'no samples, opens the source' : 'no samples'),
						github: !!f.link?.url
					};
				}
				return {
					key: f.name,
					href: benchmarkUrl(f.run.ref, f.top.pkg, f.top.name, { tab: 'profile', fn: f.short }),
					external: false,
					name: f.short,
					matches: f.matches,
					detail: at + `in the profiles of ${plural(f.benchmarks, 'benchmark')}`,
					aside: f.maxCumPct === null ? undefined : `up to ${formatPct(f.maxCumPct)} cum`
				};
			})
		},
		{
			key: 'commits',
			title: 'Releases and commits',
			count: res.counts.commits,
			rows: res.commits.map(({ commit, release, before, matches }): Row => {
				const lead = commit.short + ' ';
				const row = {
					key: commit.sha,
					name: lead + commit.subject,
					matches: matches.map(([a, b]): MatchRange => [a + lead.length, b + lead.length]),
					aside: commitDate(commit.date, res.runs[0])
				};
				if (release && before) {
					return {
						...row,
						href: compareUrl({ base: before.ref, head: release.ref }),
						external: false,
						detail: `first in ${release.label} · opens Compare ${before.label} → ${release.label}`
					};
				}
				if (release) {
					return {
						...row,
						href: releaseUrl(release.ref),
						external: false,
						detail: `first in ${release.label} · opens the release`
					};
				}
				return {
					...row,
					href: commit.url || null,
					external: true,
					detail: commit.url
						? 'in no release yet · opens the commit on GitHub'
						: 'in no release yet'
				};
			})
		}
	];
	if (!systems) return groups;
	groups.push({
		key: 'systems',
		title: 'Systems',
		count: systems.total,
		rows: systems.hits.map((h): Row => {
			const name = `${h.title} · ${h.text}`;
			return {
				key: `${h.suite}/${h.query}`,
				href: h.href,
				external: false,
				name,
				matches: wordRanges(name, res.parsed),
				detail: h.detail,
				aside: h.ratio === null ? 'no LynxDB result' : `LynxDB ${formatRatio(h.ratio)}`
			};
		})
	});
	return groups;
}

function change(delta: SearchResponse['benchmarks'][number]['delta']): Row['change'] {
	if (!delta) return undefined;
	if (!delta.significant) return { text: '~', tone: 'muted' };
	if (delta.pct === null) return { text: '?', tone: 'muted' };
	return { text: formatDelta(delta.pct, '−'), tone: delta.pct < 0 ? 'good' : 'bad' };
}

/** "Dec 4" in the year of the searched run, "Jun 17, 2025" before it. */
function commitDate(date: string, run: RunRef): string {
	return date.slice(0, 4) === run.date.slice(0, 4) ? formatDay(date) : formatDate(date);
}

function plural(n: number, word: string): string {
	return `${n} ${word}${n === 1 ? '' : 's'}`;
}

/**
 * The run a search from the current page looks in: the run of a Release or
 * Benchmark page, head on Compare, in on the full results page. null means
 * the newest release, which the API searches when in is left out.
 */
export function pageRun(page: {
	route: { id: string | null };
	params: Record<string, string>;
	url: { readonly searchParams: { get(key: string): string | null } };
}): string | null {
	const id = page.route.id ?? '';
	if (id.startsWith('/r/[ref]')) return page.params.ref ?? null;
	if (id === '/compare') return page.url.searchParams.get('head') || null;
	if (id === '/search') return page.url.searchParams.get('in') || null;
	return null;
}
