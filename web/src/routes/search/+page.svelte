<script lang="ts">
	import { page } from '$app/state';
	import { getRuns, search } from '#lib/api/client.ts';
	import type { RunSummary, SearchResponse, SearchScope } from '#lib/api/types.ts';
	import ResultRow from '#lib/search/ResultRow.svelte';
	import { groupKeys, scopeLabels, searchGroups, type Group } from '#lib/search/rows.ts';
	import { searchSystems } from '#lib/systems/index.ts';
	import { param, setParams } from '#lib/url.ts';
	import Chevron from '#lib/ui/Chevron.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import RunPicker from '#lib/ui/RunPicker.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import { untrack } from 'svelte';

	/** Results per group, the most the page lists. */
	const limit = 200;
	const scopes: SearchScope[] = ['all', ...groupKeys];

	const q = $derived(param.string(page.url, 'q').trim());
	const inRef = $derived(param.string(page.url, 'in') || null);
	const scope = $derived(param.oneOf(page.url, 'scope', scopes, 'all'));

	interface Answer {
		q: string;
		res: SearchResponse;
		groups: Group[];
	}

	// The answer stays on screen while another run or text loads.
	let answer = $state<Answer | null>(null);
	let failure = $state<unknown>(null);
	let attempt = $state(0);
	let runs = $state<RunSummary[]>([]);
	let collapsed = $state<Record<string, boolean>>({});

	$effect(() => {
		const text = q;
		const ref = inRef;
		void attempt;
		failure = null;
		if (text === '') {
			answer = null;
			return;
		}
		const controller = new AbortController();
		// Untracked: the client counts requests in flight in state of its own.
		untrack(() => search({ q: text, in: ref, limit }, { signal: controller.signal })).then(
			(res) => {
				answer = { q: text, res, groups: searchGroups(res, searchSystems(res.parsed, limit)) };
			},
			(e: unknown) => {
				if (!controller.signal.aborted) failure = e;
			}
		);
		return () => controller.abort();
	});

	$effect(() => {
		const controller = new AbortController();
		untrack(() => getRuns({ signal: controller.signal })).then(
			(r) => (runs = r.runs),
			() => {}
		);
		return () => controller.abort();
	});

	const parseError = $derived(answer?.res.parsed.error ?? null);
	const groups = $derived(
		(answer?.groups ?? []).filter((g) => (scope === 'all' ? g.rows.length > 0 : g.key === scope))
	);
	const counts = $derived.by(() => {
		const c = new Map<SearchScope, number>();
		for (const g of answer?.groups ?? []) c.set(g.key, g.count);
		c.set(
			'all',
			[...c.values()].reduce((a, b) => a + b, 0)
		);
		return c;
	});

	/** An in: filter in the text overrides the in parameter, so the picker changes the filter. */
	function pickRun(ref: string) {
		if (answer?.res.parsed.filters.some((f) => f.key === 'in')) {
			setParams({ q: q.replace(/(^|\s)in:\S+/, `$1in:${ref}`) });
		} else {
			setParams({ in: ref });
		}
	}

	function toggle(key: string) {
		collapsed = { ...collapsed, [key]: !collapsed[key] };
	}
</script>

<svelte:head><title>{q ? `${q} · Search` : 'Search'} · nsop</title></svelte:head>

<TitleRow kind="Search" title={q || 'Search'} mono={q !== ''}>
	{#snippet picker()}
		{#if q}
			<RunPicker
				size="title"
				{runs}
				value={answer?.res.run.ref ?? inRef ?? ''}
				onselect={pickRun}
				label="Run to search"
				note="The run whose benchmarks, profiles and commits are searched"
			/>
		{/if}
	{/snippet}
</TitleRow>
{#if q}
	<Tabs
		param="scope"
		label="Scope"
		active={scope}
		tabs={scopes.map((s) => ({ key: s, label: scopeLabels[s], count: counts.get(s) }))}
	/>
{/if}

{#if q === ''}
	<EmptyState title="Type a search in the header">
		Press / to focus the field. Words match names by prefix and by parts of camel case; filters
		narrow the search: <span class="m">pkg:tokenfilter</span>, <span class="m">func:span</span>,
		<span class="m">is:slower</span>, <span class="m">in:26.12.1.106</span>,
		<span class="m">suite:jsonbench</span>, <span class="m">re:^Hash</span>.
	</EmptyState>
{:else if failure}
	<ErrorState error={failure} what="the results" onretry={() => attempt++} />
{:else if parseError}
	<div class="failure m" role="alert">{parseError}</div>
{:else if answer}
	{#each groups as g (g.key)}
		{@const open = !collapsed[g.key]}
		<section aria-labelledby="group-{g.key}">
			<h2 class="head">
				<button
					type="button"
					aria-expanded={open}
					aria-label="{open ? 'Collapse' : 'Expand'} {g.title}"
					onclick={() => toggle(g.key)}
				>
					<Chevron size={12} dir={open ? 'down' : 'right'} />
				</button>
				<span id="group-{g.key}">{g.title} · {g.count}</span>
				{#if g.count > g.rows.length}
					<span class="muted note">the first {g.rows.length} are listed</span>
				{/if}
			</h2>
			{#if open}
				{#each g.rows as row (row.key)}
					<div class="item"><ResultRow {row} inset={16} /></div>
				{:else}
					<div class="none">No {scopeLabels[g.key].toLowerCase()} match.</div>
				{/each}
			{/if}
		</section>
	{:else}
		<EmptyState title="Nothing matches">
			No benchmark, function, commit or systems query in {answer.res.run.label} matches
			<span class="m">{answer.q}</span>. Filters narrow or widen a search:
			<span class="m">pkg:</span>, <span class="m">func:</span>, <span class="m">is:</span>,
			<span class="m">in:</span>, <span class="m">suite:</span>, <span class="m">re:</span>.
		</EmptyState>
	{/each}
{:else}
	<div class="pending" aria-hidden="true"></div>
{/if}

<style>
	.head {
		display: flex;
		align-items: center;
		gap: 6px;
		margin: 0;
		padding: 6px 16px;
		background: #f1f3f4;
		border-bottom: 1px solid #dadce0;
		font-size: 12px;
		font-weight: 500;
		letter-spacing: 0;
	}
	.head button {
		display: inline-flex;
		padding: 0;
		border: 0;
		background: none;
		color: #5f6368;
		cursor: pointer;
	}
	.note {
		font-weight: 400;
	}
	.item {
		border-bottom: 1px solid #f1f3f4;
	}
	.none {
		padding: 10px 16px;
		font-size: 12px;
		color: #5f6368;
	}
	.failure {
		padding: 16px;
		font-size: 12px;
		color: #b3261e;
		overflow-wrap: anywhere;
	}
	.pending {
		min-height: 60vh;
	}
	@media (pointer: coarse) {
		.head button {
			padding: 8px;
			margin: -8px;
		}
	}
</style>
