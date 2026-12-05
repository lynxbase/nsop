<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { getRuns } from '#lib/api/client.ts';
	import type { RunsResponse, RunSummary } from '#lib/api/types.ts';
	import { formatDate, formatDayTime, formatRatio } from '#lib/format.ts';
	import {
		benchmarksText,
		comparePair,
		geomeanCell,
		groupRuns,
		hasResults,
		shows,
		toggleSelection
	} from '#lib/release/runs.ts';
	import type { SuiteScore } from '#lib/systems/suites.ts';
	import { compareUrl, param, releaseUrl, setParams } from '#lib/url.ts';
	import Chip from '#lib/ui/Chip.svelte';
	import DeltaChip from '#lib/ui/DeltaChip.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import FilterInput from '#lib/ui/FilterInput.svelte';
	import PageHeading from '#lib/ui/PageHeading.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';

	let data = $state<RunsResponse | null>(null);
	let error = $state<unknown>(null);
	let attempt = $state(0);

	$effect(() => {
		void attempt;
		const ac = new AbortController();
		getRuns({ signal: ac.signal }).then(
			(r) => {
				data = r;
				error = null;
			},
			(e) => {
				if (!ac.signal.aborted) error = e;
			}
		);
		return () => ac.abort();
	});

	const show = $derived(param.oneOf(page.url, 'show', shows, 'all'));
	const sel = $derived(param.list(page.url, 'sel'));

	// The field is the source of the filter while typing; the URL follows with
	// replace-state and is read back only when the page is reached another way.
	let q = $state(param.string(page.url, 'q'));
	afterNavigate(({ type }) => {
		if (type !== 'goto') q = param.string(page.url, 'q');
	});

	const suites = $derived(page.data.suites);
	const columns = $derived(suites ? 12 : 9);

	const runs = $derived(data?.runs ?? []);
	const groups = $derived(groupRuns(runs, q, show));
	const pair = $derived(comparePair(runs, sel));
	const selected = $derived(sel.filter((ref) => runs.some((r) => r.ref === ref)).length);
	const repoUrl = $derived(data?.repositories[0]?.url ?? '');
	/** Labels that several runs share, such as a nightly and a rerun of its commit. */
	const repeated = $derived.by(() => {
		const seen = new Set<string>();
		const twice = new Set<string>();
		for (const r of runs) (seen.has(r.label) ? twice : seen).add(r.label);
		return twice;
	});

	/** JSONBench and ClickBench figures of each release, by run id; null for a repository without suites. */
	const scores = $derived.by(() => {
		const repo = data?.repositories[0]?.github ?? '';
		return new Map(
			runs.flatMap((r) =>
				suites && r.kind === 'release' && r.version
					? [[r.id, suites.releaseScores(repo, r.version)] as const]
					: []
			)
		);
	});
	const isLink = (s: SuiteScore) => s.state === 'ok' && s.href !== null;
	/** Suites with a figure that links to the suite among the rows shown. */
	const linkedSuites = $derived.by(() => {
		const shown = groups.flatMap((g) => g.runs.map((r) => scores.get(r.id))).filter((s) => !!s);
		return [
			shown.some((s) => isLink(s.jsonbench)) ? 'JSONBench' : null,
			shown.some((s) => isLink(s.clickbench)) ? 'ClickBench' : null
		].filter((n) => n !== null);
	});

	function tick(ref: string) {
		setParams({ sel: toggleSelection(sel, ref) }, { replace: true });
	}
</script>

<svelte:head><title>Releases · nsop</title></svelte:head>

{#snippet score(s: SuiteScore)}
	{#if s.state === 'ok'}
		{#if isLink(s)}<a href={s.href}>{formatRatio(s.score)}</a>{:else}{formatRatio(s.score)}{/if}
	{:else if s.state === 'queued'}
		<Chip status="queued" />
	{:else}
		<span class="muted">not run</span>
	{/if}
{/snippet}

{#snippet row(run: RunSummary)}
	{@const ticked = sel.includes(run.ref)}
	{@const geo = geomeanCell(run.geomeanPct)}
	{@const figures = scores.get(run.id)}
	<tr class:ticked>
		<td>
			<input
				type="checkbox"
				aria-label="Select {run.label}{repeated.has(run.label) ? ` (${run.id})` : ''} to compare"
				checked={ticked}
				disabled={!hasResults(run)}
				title={hasResults(run) ? undefined : `A ${run.status} run has no results to compare`}
				onchange={() => tick(run.ref)}
			/>
		</td>
		<td class="l">
			<a href={releaseUrl(run.ref)} class:release={run.kind === 'release'}>{run.label}</a>
		</td>
		<td class="l sans muted">
			{run.kind === 'release' ? formatDate(run.date) : formatDayTime(run.date)}
		</td>
		<td class="l">
			{#if repoUrl}
				<a href="{repoUrl}/commit/{run.commit}">{run.shortCommit}</a>
			{:else}
				{run.shortCommit}
			{/if}
		</td>
		<td>{benchmarksText(run)}</td>
		<td>
			{#if geo.kind === 'none'}
				<span class="muted">n/a</span>
			{:else}
				<!-- The geomean has no test of its own; its sign carries the colour. -->
				<DeltaChip delta={{ pct: geo.pct, significant: geo.kind === 'change' }} />
			{/if}
		</td>
		<td class="good">{run.faster ?? ''}</td>
		<td class="bad">{run.slower ?? ''}</td>
		{#if suites}
			{#if figures}
				<td>{@render score(figures.jsonbench)}</td>
				<td class="sans muted">
					{figures.jsonbench.state === 'ok'
						? `${figures.jsonbench.place} of ${figures.jsonbench.of}`
						: ''}
				</td>
				<td>{@render score(figures.clickbench)}</td>
			{:else if figures === null}
				<td><span class="sans muted">no suites</span></td>
				<td></td>
				<td></td>
			{:else}
				<td class="muted">–</td>
				<td></td>
				<td class="muted">–</td>
			{/if}
		{/if}
		<td class="l">
			<span title={run.failure ?? undefined}><Chip status={run.status} /></span>
			{#if (run.status === 'failed' || run.status === 'partial') && run.hasLog}
				<a class="sans" href={releaseUrl(run.ref, { tab: 'log' })}>log</a>
			{/if}
		</td>
	</tr>
{/snippet}

<PageHeading
	title="Releases"
	note={suites
		? 'Every tag runs the micro benchmarks; JSONBench and ClickBench run on the larger machines after each minor release.'
		: 'Every tag runs the micro benchmarks.'}
>
	{#snippet actions()}
		<span class="count">{selected} selected</span>
		{#if pair}
			<a class="cta" href={compareUrl({ base: pair.base.ref, head: pair.head.ref })}>
				Compare selected releases
			</a>
		{:else}
			<button type="button" class="cta" disabled title="Tick two runs with results to compare them">
				Compare selected releases
			</button>
		{/if}
	{/snippet}
</PageHeading>
<div class="toolbar">
	<FilterInput
		value={q}
		placeholder="Filter by version or commit"
		label="Filter releases"
		oninput={(v) => {
			q = v;
			setParams({ q: v }, { replace: true });
		}}
	/>
	<ToggleGroup
		label="Show"
		param="show"
		value={show}
		options={[
			{ value: 'all', label: 'All' },
			{ value: 'releases', label: 'Releases' },
			{ value: 'nightly', label: 'Nightly' },
			{ value: 'failed', label: 'Failed' }
		]}
	/>
</div>

{#if error && !data}
	<ErrorState {error} what="the list of runs" onretry={() => attempt++} />
{:else if data && runs.length === 0}
	<EmptyState title="No runs yet">
		The store holds no micro benchmark runs. Runs appear here once they are imported.
	</EmptyState>
{:else}
	<div class="tbox">
		<table class="t">
			<thead>
				<tr>
					<th style="width: 28px"><span class="sr">Select</span></th>
					<th class="l">Release</th>
					<th class="l">Date</th>
					<th class="l">Commit</th>
					<th>Micro benchmarks</th>
					<th>Geomean vs previous</th>
					<th>Faster</th>
					<th>Slower</th>
					{#if suites}
						<th>JSONBench 1000m</th>
						<th>Place</th>
						<th>ClickBench</th>
					{/if}
					<th class="l">Run</th>
				</tr>
			</thead>
			<tbody>
				{#if !data}
					<tr><td class="l pending" colspan={columns}></td></tr>
				{:else if groups.length === 0}
					<tr>
						<td class="l sans muted" colspan={columns}>
							No runs match{q.trim() ? ` "${q.trim()}"` : ''}{show === 'all' ? '' : ` in ${show}`}.
						</td>
					</tr>
				{/if}
				{#each groups as g (g.key)}
					<tr class="g">
						<td class="l" colspan={columns}>
							<span class="gt">{g.title}</span>
							{#if g.note}<span class="muted">· {g.note}</span>{/if}
						</td>
					</tr>
					{#each g.runs as run (run.id)}
						{@render row(run)}
					{/each}
				{/each}
			</tbody>
		</table>
	</div>
	<div class="foot">
		Open a release for its micro benchmarks. Tick two rows to compare them.{#if linkedSuites.length > 0}{' '}Click
			a {linkedSuites.join(' or ')} figure to open that suite at this release.{/if}
	</div>
{/if}
<div style="height: 24px"></div>

<style>
	.count {
		font-size: 12px;
		color: #5f6368;
	}
	.cta:disabled {
		opacity: 0.5;
		cursor: default;
		transform: none;
	}
	.cta:disabled:hover {
		background: #1967d2 !important;
	}
	.toolbar {
		padding: 0 16px 10px;
	}
	.gt {
		font-weight: 500;
	}
	.release {
		font-weight: 500;
	}
	.sans {
		font-family: Geist, Arial, sans-serif;
	}
	tr.ticked td,
	tr.ticked:hover td {
		background: #e8f0fe;
	}
	/* Room for the rows while the list loads, so the footnote does not jump. */
	.pending {
		height: 240px;
	}
	.sr {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
