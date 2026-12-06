<!--
	The results panel of the header search: scope chips, grouped results,
	keyboard selection (docs/product.md, "Search"). SearchBox renders it under
	the field and forwards the keys pressed there.

	It searches the run of the current page (pageRun) as the reader types,
	after a short pause, and keeps the previous results on screen until the
	answer to the newest text arrives; answers to older text are dropped. In a
	store of several repositories the In select changes the repository: all
	of them, or one, at the page's run when it is the page's repository.
-->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { search } from '#lib/api/client.ts';
	import type { SearchResponse, SearchScope } from '#lib/api/types.ts';
	import ResultRow from '#lib/search/ResultRow.svelte';
	import { sameSlug } from '#lib/repos.ts';
	import {
		nothingToSearch,
		pageRun,
		scopeLabels,
		searchedRuns,
		searchGroups,
		searchScopes,
		type Group,
		type Row
	} from '#lib/search/rows.ts';
	import Select from '#lib/ui/Select.svelte';
	import { searchUrl } from '#lib/url.ts';
	import { tick } from 'svelte';

	interface Props {
		/** The text in the search field; the panel may change it (a scope or filter chip). */
		query: string;
		/** True while the field is in use; false after Esc or a click elsewhere. */
		open: boolean;
		/** Closes the panel and leaves the field. */
		onclose: () => void;
		/** Id of the results listbox, for the field's aria-controls. */
		id: string;
		/** True while the panel shows; for the field's aria-expanded. */
		expanded?: boolean;
		/** Id of the active result, for the field's aria-activedescendant. */
		activeId?: string;
		/** Moves focus back to the field after a click on a chip. */
		onrefocus: () => void;
	}

	let {
		query = $bindable(),
		open,
		onclose,
		id,
		expanded = $bindable(false),
		activeId = $bindable(),
		onrefocus
	}: Props = $props();

	/** Results per group with all groups shown; a chosen scope shows all the API returned. */
	const perGroup = 3;
	/** The API's default limit, and the most systems hits taken. */
	const limit = 20;
	const debounceMs = 120;
	const suites = $derived(page.data.suites);
	const scopes = $derived(searchScopes(suites !== null));
	const several = $derived(page.data.repositories.length > 1);
	// The examples fit on one line of the panel: with several repositories
	// they are shorter, and next to the suite: example func: gives way, as
	// plain words find functions too.
	const filterHints = $derived([
		...(several ? ['repo:lynxdb', 'pkg:vec'] : ['pkg:tokenfilter']),
		...(several && suites ? [] : ['func:span']),
		'is:slower',
		'in:26.12.1.106',
		...(suites ? ['suite:jsonbench'] : []),
		're:^Hash'
	]);

	interface Answer {
		res: SearchResponse;
		groups: Group[];
	}

	let answer = $state<Answer | null>(null);
	let failure = $state<string | null>(null);
	let scope = $state<SearchScope>('all');
	// The first result is active until the reader moves; Enter opens the active one.
	let active = $state(0);
	let body: HTMLDivElement | undefined = $state();

	const text = $derived(query.trim());
	const at = $derived(pageRun(page));
	/** The repository of the In select; undefined while it is the page's. */
	let chosenRepo = $state<string | null | undefined>(undefined);
	const inRepo = $derived(chosenRepo === undefined ? at.repo : chosenRepo);
	const inRef = $derived(chosenRepo === undefined || sameSlug(chosenRepo, at.repo) ? at.ref : null);
	// Bumped for every new text: an answer is shown only if no newer text was typed since.
	let generation = 0;

	$effect(() => {
		const q = text;
		const ref = inRef;
		const repo = inRepo;
		if (!open) return;
		const gen = ++generation;
		if (q === '') {
			answer = null;
			failure = null;
			return;
		}
		const controller = new AbortController();
		const timer = setTimeout(() => {
			search({ q, in: ref, repo }, { signal: controller.signal }).then(
				(res) => {
					if (gen !== generation) return;
					const systems =
						suites && (!repo || sameSlug(repo, suites.repo))
							? { ...suites.searchSystems(res.parsed, limit), repo: suites.repo }
							: null;
					answer = {
						res,
						groups: res.parsed.error ? [] : searchGroups(res, systems, several)
					};
					failure = res.parsed.error;
					active = 0;
				},
				(e: unknown) => {
					if (gen !== generation || controller.signal.aborted) return;
					answer = null;
					failure = e instanceof Error ? e.message : String(e);
					active = 0;
				}
			);
		}, debounceMs);
		return () => {
			clearTimeout(timer);
			controller.abort();
		};
	});

	// A closed panel forgets its results, so that it never opens on the answer to other text.
	$effect(() => {
		if (open) return;
		answer = null;
		failure = null;
		scope = 'all';
		chosenRepo = undefined;
		active = 0;
	});

	const visibleGroups = $derived(
		(answer?.groups ?? [])
			.filter((g) => (scope === 'all' ? g.rows.length > 0 : g.key === scope))
			.map((g) => ({ ...g, rows: scope === 'all' ? g.rows.slice(0, perGroup) : g.rows }))
	);
	const flat: Row[] = $derived(visibleGroups.flatMap((g) => g.rows));
	const counts = $derived.by(() => {
		const c: Record<SearchScope, number> = {
			all: 0,
			benchmarks: 0,
			functions: 0,
			commits: 0,
			systems: 0
		};
		for (const g of answer?.groups ?? []) {
			c[g.key] = g.count;
			c.all += g.count;
		}
		return c;
	});
	const shown = $derived(open && text !== '' && (answer !== null || failure !== null));

	$effect(() => {
		expanded = shown;
	});
	$effect(() => {
		activeId = shown && active < flat.length ? optionId(active) : undefined;
	});

	function optionId(i: number): string {
		return `${id}-${i}`;
	}

	function fullUrl(s: SearchScope): string {
		return searchUrl({
			q: text,
			scope: s === 'all' ? undefined : s,
			in: inRef ?? undefined,
			repo: inRepo
		});
	}

	async function move(to: number) {
		if (flat.length === 0) return;
		active = (to + flat.length) % flat.length;
		await tick();
		document.getElementById(optionId(active))?.scrollIntoView({ block: 'nearest' });
	}

	/**
	 * Handles a key pressed in the search field (arrows, Enter, Shift+Enter).
	 * Returns true when the panel used the key; Esc never reaches it.
	 */
	export function keydown(e: KeyboardEvent): boolean {
		if (!shown || e.altKey || e.ctrlKey || e.metaKey) return false;
		if (e.key === 'ArrowDown') {
			move(active + 1);
			return true;
		}
		if (e.key === 'ArrowUp') {
			move(active - 1);
			return true;
		}
		if (e.key === 'Enter' && e.shiftKey) {
			onclose();
			goto(fullUrl(scope));
			return true;
		}
		if (e.key === 'Enter') {
			const el = document.getElementById(optionId(active));
			if (el instanceof HTMLAnchorElement) {
				el.click();
				return true;
			}
		}
		return false;
	}

	/** A plain click opens the row here, so the panel goes; a click that opens a tab keeps it. */
	function onrowclick(e: MouseEvent) {
		if (!(e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0)) onclose();
	}

	function chooseScope(s: SearchScope) {
		scope = s;
		active = 0;
		body?.scrollTo({ top: 0 });
		onrefocus();
	}

	function chooseRepo(slug: string) {
		chosenRepo = slug || null;
		active = 0;
		onrefocus();
	}

	function addFilter(f: string) {
		query = query.trimEnd() === '' ? f : `${query.trimEnd()} ${f}`;
		onrefocus();
	}

	// Chips keep the focus in the field, so the arrows and Esc go on working.
	const keepFocus = (e: MouseEvent) => e.preventDefault();
</script>

{#if shown}
	<div class="panel">
		{#if failure}
			<div class="failure m" role="alert">{failure}</div>
		{:else if answer}
			<div class="chips" role="group" aria-label="Scope">
				{#each scopes as s (s)}
					<button
						type="button"
						class="tg"
						class:on={scope === s}
						aria-pressed={scope === s}
						disabled={s !== 'all' && counts[s] === 0}
						title={s !== 'all' && counts[s] === 0 ? 'Nothing in this group matches' : undefined}
						onmousedown={keepFocus}
						onclick={() => chooseScope(s)}
					>
						{scopeLabels[s]}
						{counts[s]}
					</button>
				{/each}
				{#if several}
					<span class="spacer"></span>
					<span class="in">In</span>
					<Select
						items={['', ...page.data.repositories.map((r) => r.slug)]}
						key={(s) => s}
						value={inRepo ?? ''}
						onselect={chooseRepo}
						label="Repository to search"
						width={280}
					>
						{#snippet button()}{inRepo ?? 'All repositories'}{/snippet}
						{#snippet row(s)}<span class:m={s !== ''}>{s || 'All repositories'}</span>{/snippet}
					</Select>
				{/if}
			</div>
		{/if}
		<div class="body" bind:this={body} {id} role="listbox" aria-label="Search results">
			{#if answer && !failure}
				{#each visibleGroups as g, gi (g.key)}
					{@const offset = visibleGroups.slice(0, gi).reduce((n, x) => n + x.rows.length, 0)}
					<div class="group" role="group" aria-labelledby="{id}-{g.key}">
						<div class="head">
							<span id="{id}-{g.key}">{g.title} · {g.count}</span>
							<a href={fullUrl(g.key)} onclick={onrowclick} tabindex="-1">
								all {g.count}{g.repositories ? ` in ${g.repositories} repositories` : ''}
							</a>
						</div>
						{#each g.rows as row, ri (row.key)}
							<ResultRow
								{row}
								option
								id={optionId(offset + ri)}
								active={active === offset + ri}
								onpointermove={() => (active = offset + ri)}
								onclick={onrowclick}
							/>
						{/each}
					</div>
				{/each}
				{#if flat.length === 0}
					{@const searched = searchedRuns(answer.res.runs, several)}
					<div class="none">
						{#if nothingToSearch(answer.res.runs)}
							Nothing matches. {searched} has no results, so only its releases and commits are searched.
						{:else if scope === 'all'}
							Nothing matches in {searched}. A filter below narrows the search, in: searches another
							release.
						{:else}
							No {scopeLabels[scope].toLowerCase()} match in {searched}.
						{/if}
					</div>
				{/if}
			{/if}
		</div>
		<div class="foot">
			<span>Filters:</span>
			{#each filterHints as f (f)}
				<button type="button" class="m filter" onmousedown={keepFocus} onclick={() => addFilter(f)}>
					{f}
				</button>
			{/each}
			<span class="keys">↑ ↓ move · Enter open · Esc close</span>
		</div>
	</div>
{/if}

<style>
	.panel {
		position: absolute;
		top: 30px;
		right: 0;
		width: 640px;
		max-width: calc(100vw - 32px);
		background: #ffffff;
		color: #202124;
		border: 1px solid #dadce0;
		border-radius: 6px;
		box-shadow: 0 4px 12px rgba(60, 64, 67, 0.28);
		/* Visible, so that the menu of the In select can reach past a short panel. */
		overflow: visible;
		text-align: left;
		display: flex;
		flex-direction: column;
		max-height: calc(100vh - 48px);
	}
	.failure {
		padding: 10px 14px;
		font-size: 12px;
		color: #b3261e;
		overflow-wrap: anywhere;
	}
	.chips {
		display: flex;
		gap: 4px;
		padding: 10px 14px 8px;
		flex-wrap: wrap;
	}
	.chips {
		align-items: center;
	}
	.chips .tg {
		font-size: 12px;
		padding: 2px 8px;
	}
	.spacer {
		flex: 1;
	}
	.in {
		font-size: 12px;
		color: #5f6368;
	}
	.chips :global(.sel) {
		font-size: 12px;
		padding: 2px 8px;
	}
	.chips .tg:disabled {
		color: #9aa0a6;
		cursor: default;
	}
	.chips .tg:disabled:hover {
		border-color: #dadce0;
	}
	.body {
		overflow-y: auto;
		min-height: 0;
		flex: 0 1 auto;
	}
	.group {
		border-top: 1px solid #f1f3f4;
		padding: 4px 0;
	}
	.head {
		display: flex;
		padding: 6px 14px 2px;
		font-size: 12px;
		font-weight: 500;
		color: #5f6368;
	}
	.head a {
		margin-left: auto;
		font-size: 12px;
	}
	.none {
		border-top: 1px solid #f1f3f4;
		padding: 10px 14px;
		font-size: 12px;
		color: #5f6368;
	}
	.foot {
		border-top: 1px solid #dadce0;
		background: #f8f9fa;
		border-radius: 0 0 6px 6px;
		padding: 8px 14px;
		font-size: 12px;
		color: #5f6368;
		display: flex;
		flex-wrap: wrap;
		gap: 6px 14px;
	}
	.filter {
		font-size: 12px;
		color: #202124;
		background: none;
		border: 0;
		padding: 0;
		cursor: pointer;
	}
	.filter:hover {
		color: #1967d2;
	}
	.keys {
		margin-left: auto;
	}
	@media (max-width: 760px) {
		.panel {
			left: -12px;
			right: -12px;
			width: auto;
			max-width: none;
			border-radius: 0;
			border-inline: 0;
		}
		.keys {
			display: none;
		}
	}
</style>
