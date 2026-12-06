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
	formatSeconds,
	pkgLabel
} from '#lib/format.ts';
import { sameSlug } from '#lib/repos.ts';
import { benchmarkUrl, compareUrl, queryUrl, releaseUrl } from '#lib/url.ts';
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
	/** Repositories the matches are in, when rows holds them all and they are in several. */
	repositories?: number;
}

/** True when every run a search looked in failed, so only releases and commits were searched. */
export function nothingToSearch(runs: RunRef[]): boolean {
	return runs.length > 0 && runs.every((r) => r.status !== 'ok' && r.status !== 'partial');
}

/** The runs a search looked in: "26.12.2.9", or "1.0.4 of OrlovEvgeny/go-mcache, …" across repositories. */
export function searchedRuns(runs: RunRef[], several: boolean): string {
	return runs.map((r) => (several ? `${r.label} of ${r.repo}` : r.label)).join(', ');
}

/**
 * The groups of a search, in the panel's order; Systems only when the answer
 * has suite queries, which it leaves out when no repository in scope has
 * suite results. In a store of several repositories each row names its
 * repository first. ownName names the own system of a repository's suites,
 * for the ratio of a query hit.
 */
export function searchGroups(
	res: SearchResponse,
	several = false,
	ownName: (repo: string) => string | null = () => null
): Group[] {
	const of = (repo: string) => (several ? `${repo} · ` : '');
	const spread = (count: number, repos: string[]) => {
		const n = new Set(repos.map((r) => r.toLowerCase())).size;
		return several && count === repos.length && n > 1 ? n : undefined;
	};
	const groups: Group[] = [
		{
			key: 'benchmarks',
			title:
				several && res.runs.length > 1
					? 'Benchmarks, latest release of each repository'
					: `Benchmarks in ${res.runs.map((r) => r.label).join(', ')}`,
			count: res.counts.benchmarks,
			repositories: spread(
				res.counts.benchmarks,
				res.benchmarks.map((b) => b.run.repo)
			),
			rows: res.benchmarks.map((b): Row => ({
				key: `${b.run.repo} ${b.pkg} ${b.name}`,
				href: benchmarkUrl(b.run, b.pkg, b.name),
				external: false,
				name: b.name,
				matches: b.matches,
				// A benchmark of the root package names only its repository.
				detail: b.pkg === '.' && several ? b.run.repo : of(b.run.repo) + pkgLabel(b.pkg),
				value: formatSeconds(b.secPerOp),
				change: change(b.delta)
			}))
		},
		{
			key: 'functions',
			title: 'Functions in CPU profiles',
			count: res.counts.functions,
			repositories: spread(
				res.counts.functions,
				res.functions.map((f) => f.run.repo)
			),
			rows: res.functions.map((f): Row => {
				const at = of(f.run.repo) + (f.link ? `${f.link.file}:${f.link.line} · ` : '');
				if (f.benchmarks === 0 || !f.top) {
					return {
						key: `${f.run.repo} ${f.name}`,
						href: f.link?.url || null,
						external: true,
						name: f.short,
						matches: f.matches,
						detail: at + (f.link?.url ? 'no samples, opens the source' : 'no samples'),
						github: !!f.link?.url
					};
				}
				return {
					key: `${f.run.repo} ${f.name}`,
					href: benchmarkUrl(f.run, f.top.pkg, f.top.name, { tab: 'profile', fn: f.short }),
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
			repositories: spread(
				res.counts.commits,
				res.commits.map((c) => c.repo)
			),
			rows: res.commits.map(({ commit, release, before, matches, repo }): Row => {
				const lead = commit.short + ' ';
				const searched = res.runs.find((r) => sameSlug(r.repo, repo)) ?? res.runs[0];
				const row = {
					key: `${repo} ${commit.sha}`,
					name: lead + commit.subject,
					matches: matches.map(([a, b]): MatchRange => [a + lead.length, b + lead.length]),
					aside: searched ? commitDate(commit.date, searched) : formatDate(commit.date)
				};
				if (release && before) {
					return {
						...row,
						href: compareUrl({ repo: release.repo, base: before.address, head: release.address }),
						external: false,
						detail:
							of(repo) +
							`first in ${release.label} · opens Compare ${before.label} → ${release.label}`
					};
				}
				if (release) {
					return {
						...row,
						href: releaseUrl(release),
						external: false,
						detail: of(repo) + `first in ${release.label} · opens the release`
					};
				}
				return {
					...row,
					href: commit.url,
					external: true,
					detail:
						of(repo) +
						(commit.url ? 'in no release yet · opens the commit on GitHub' : 'in no release yet')
				};
			})
		}
	];
	if (!res.queries) return groups;
	groups.push({
		key: 'systems',
		title: 'Systems',
		count: res.counts.queries ?? res.queries.length,
		repositories: spread(
			res.counts.queries ?? 0,
			res.queries.map((h) => h.repo)
		),
		rows: res.queries.map((h): Row => {
			const name = h.text ? `${h.title} · ${h.text}` : h.title;
			const own = ownName(h.repo) ?? 'own system';
			return {
				key: `${h.repo} ${h.suite}/${h.query}`,
				href: queryUrl(h.suite, h.query, { repo: h.repo }),
				external: false,
				name,
				matches: wordRanges(name, res.parsed),
				detail: of(h.repo) + h.detail,
				aside: h.ratio === null ? `no ${own} result` : `${own} ${formatRatio(h.ratio)}`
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
 * The run a search from the current page looks in, and its repository: the
 * run of a Release or Benchmark page, head on Compare, in on the full
 * results page, each with the page's repo. A null ref means the newest
 * release, which the API searches when in is left out; a null repo, every
 * repository.
 */
export function pageRun(page: {
	route: { id: string | null };
	params: Record<string, string>;
	url: { readonly searchParams: { get(key: string): string | null } };
}): { ref: string | null; repo: string | null } {
	const id = page.route.id ?? '';
	const get = (key: string) => page.url.searchParams.get(key) || null;
	if (id.startsWith('/r/[ref]')) return { ref: page.params.ref ?? null, repo: get('repo') };
	if (id === '/compare') return { ref: get('head'), repo: get('repo') };
	if (id === '/search') return { ref: get('in'), repo: get('repo') };
	return { ref: null, repo: null };
}
