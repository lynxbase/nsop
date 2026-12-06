<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, getRuns } from '#lib/api/client.ts';
	import type { RunsResponse, RunSummary } from '#lib/api/types.ts';
	import { formatDate, formatDayTime } from '#lib/format.ts';
	import MachineCell from '#lib/release/MachineCell.svelte';
	import RepoChooser from '#lib/release/RepoChooser.svelte';
	import {
		benchmarksText,
		comparePair,
		geomeanCell,
		groupRuns,
		hasResults,
		machineView,
		selectionKey,
		shows,
		toggleSelection
	} from '#lib/release/runs.ts';
	import { findRepository } from '#lib/repos.ts';
	import { figureCell, type FigureCell } from '#lib/systems/view.ts';
	import { compareUrl, param, releasesUrl, releaseUrl, setParams, systemsUrl } from '#lib/url.ts';
	import Chip from '#lib/ui/Chip.svelte';
	import DeltaChip from '#lib/ui/DeltaChip.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import FilterInput from '#lib/ui/FilterInput.svelte';
	import PageHeading from '#lib/ui/PageHeading.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';

	const repositories = $derived(page.data.repositories);
	const several = $derived(repositories.length > 1);
	/** The repositories the reader chose; without them, the most recently active. */
	const chosen = $derived(several ? param.list(page.url, 'repo') : []);

	let data = $state<RunsResponse | null>(null);
	let error = $state<unknown>(null);
	let attempt = $state(0);

	$effect(() => {
		void attempt;
		const repo = chosen;
		const ac = new AbortController();
		getRuns({ repo }, { signal: ac.signal }).then(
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

	/** One column per suite of the repositories shown. */
	const suiteColumns = $derived(data?.suites ?? []);
	const columns = $derived(10 + suiteColumns.length);

	const machine = $derived(
		machineView(
			data?.repositories.filter((r) => data?.shown.includes(r.slug)) ?? [],
			param.string(page.url, 'machine')
		)
	);
	const machineRuns = $derived(machine.machines.reduce((n, m) => n + m.runs, 0));
	const runs = $derived((data?.runs ?? []).filter(machine.shows));
	const groups = $derived(groupRuns(runs, q, show, several));
	const keyOf = (run: RunSummary) => selectionKey(run, several);
	const pair = $derived(comparePair(runs, sel, several));
	const acrossRepositories = $derived(pair !== null && pair.base.repo !== pair.head.repo);
	const selected = $derived(sel.filter((key) => runs.some((r) => keyOf(r) === key)).length);
	const repoUrl = (run: RunSummary) => findRepository(repositories, run.repo)?.url ?? '';
	/** The environment of each machine of the repositories, by repository and machine key. */
	const environments = $derived(
		new Map(
			(data?.repositories ?? []).flatMap((r) =>
				r.machines.map((m) => [`${r.slug}\n${m.key}`, m.environment] as const)
			)
		)
	);
	/** The name of a run in its checkbox: the label, and the repository and id where needed. */
	const nameOf = (run: RunSummary) => (several ? `${run.label} of ${run.repo}` : run.label);
	/** Names that several runs share, such as a nightly and a rerun of its commit. */
	const repeated = $derived.by(() => {
		const seen = new Set<string>();
		const twice = new Set<string>();
		for (const r of runs) (seen.has(nameOf(r)) ? twice : seen).add(nameOf(r));
		return twice;
	});
	/** "20 of 34 repositories shown", while the page shows the most recently active of more. */
	const shownNote = $derived(
		data && chosen.length === 0 && data.shown.length < data.repositories.length
			? `the ${data.shown.length} most recently active of ${data.repositories.length} repositories are shown`
			: null
	);
	const unknownRepository = $derived(
		error instanceof ApiError && error.status === 404 && chosen.length > 0
	);

	const cellsOf = (run: RunSummary) => suiteColumns.map((c, i) => figureCell(run, c, i === 0));
	/** Whether a row shown has a suite figure, which links to the Systems screen. */
	const linkedFigures = $derived(
		groups.some((g) =>
			g.runs.some((r) => cellsOf(r).some((c) => c.kind === 'score' || c.kind === 'elsewhere'))
		)
	);
	/** The Systems screen at a run's revision and the machine of its figure. */
	const figureHref = (run: RunSummary, suite: string, machine: string) =>
		systemsUrl(suite, { repo: run.repo, version: run.version ?? run.shortCommit, machine });

	function tick(run: RunSummary) {
		setParams({ sel: toggleSelection(sel, keyOf(run)) }, { replace: true });
	}
</script>

<svelte:head><title>Releases · nsop</title></svelte:head>

{#snippet figure(run: RunSummary, suite: string, c: FigureCell)}
	<td class="figure">
		{#if c.kind === 'score'}
			<a href={figureHref(run, suite, c.machine)} title={c.where}>{c.text}</a>
			{#if c.place}<span class="sans muted place">{c.place}</span>{/if}
			{#if c.chip}<span title={c.title ?? undefined}><Chip status="partial" /></span>{/if}
		{:else if c.kind === 'failed'}
			<span title={c.title ?? undefined}><Chip status="failed" /></span>
		{:else if c.kind === 'elsewhere'}
			<a
				class="sans elsewhere"
				href={figureHref(run, suite, c.machine)}
				title="measured in another environment than this run"
			>
				{c.text}
			</a>
		{:else if c.kind === 'muted'}
			<span class="sans muted">{c.text}</span>
		{/if}
	</td>
{/snippet}

{#snippet row(run: RunSummary)}
	{@const ticked = sel.includes(keyOf(run))}
	{@const url = repoUrl(run)}
	{@const geo = geomeanCell(run.geomeanPct)}
	{@const cells = cellsOf(run)}
	<tr class:ticked>
		<td>
			<input
				type="checkbox"
				aria-label="Select {nameOf(run)}{repeated.has(nameOf(run))
					? ` (${run.id})`
					: ''} to compare"
				checked={ticked}
				disabled={!hasResults(run)}
				title={hasResults(run) ? undefined : `A ${run.status} run has no results to compare`}
				onchange={() => tick(run)}
			/>
		</td>
		<td class="l">
			<a href={releaseUrl(run)} class:release={run.kind === 'release'}>{run.label}</a>
			<!-- Plain text: right under the link to the run, a link here would be a misclick away. -->
			{#if several}<br /><span class="repo">{run.repo}</span>{/if}
		</td>
		<td class="l sans muted">
			{run.kind === 'release' ? formatDate(run.date) : formatDayTime(run.date)}
		</td>
		<td class="l">
			{#if url}
				<a href="{url}/commit/{run.commit}">{run.shortCommit}</a>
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
		{#each suiteColumns as col, i (col.repo + ' ' + col.suite)}
			{@render figure(run, col.suite, cells[i])}
		{/each}
		<td class="l">
			<span title={run.failure ?? undefined}><Chip status={run.status} /></span>
			{#if (run.status === 'failed' || run.status === 'partial') && run.hasLog}
				<a class="sans" href={releaseUrl(run, { tab: 'log' })}>log</a>
			{/if}
		</td>
		<MachineCell
			env={environments.get(`${run.repo}\n${run.machineKey}`)}
			machineKey={run.machineKey}
		/>
	</tr>
{/snippet}

<PageHeading
	title="Releases"
	note={(several ? 'Go repositories. ' : '') +
		(suiteColumns.length > 0
			? 'Every tag runs the micro benchmarks; suites run separately, and their figures show next to the runs of the same commit and environment.'
			: 'Every tag runs the micro benchmarks.')}
>
	{#snippet actions()}
		<span class="count">
			{selected} selected{several ? ' · Compare works within one repository' : ''}
		</span>
		{#if pair && !acrossRepositories}
			<a
				class="cta"
				href={compareUrl({ repo: pair.head.repo, base: pair.base.ref, head: pair.head.ref })}
			>
				Compare selected releases
			</a>
		{:else}
			<button
				type="button"
				class="cta"
				disabled
				title={pair
					? `Compare works within one repository: ${pair.base.label} is in ${pair.base.repo}, ${pair.head.label} in ${pair.head.repo}`
					: several
						? 'Tick two runs of the same repository with results to compare them'
						: 'Tick two runs with results to compare them'}
			>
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
{#if several}
	<div class="toolbar repos">
		<span class="lbl">Repositories</span>
		<RepoChooser
			{repositories}
			value={chosen}
			placeholder="All repositories"
			onchange={(slugs) => setParams({ repo: slugs.length > 0 ? slugs : null })}
		/>
		{#if shownNote}<span class="lbl">{shownNote}</span>{/if}
	</div>
{/if}
{#if machine.selected}
	<div class="toolbar repos">
		<span class="lbl">Machine</span>
		<ToggleGroup
			wrap
			label="Machine"
			param="machine"
			defaultValue={machine.fallback ?? undefined}
			value={machine.selected}
			options={machine.machines.map((m) => ({ value: m.key, label: m.label, count: m.runs }))}
		/>
		<span class="lbl">
			{machineRuns} runs on {machine.machines.length} machines; a run is compared only with runs on its
			own machine
		</span>
	</div>
{/if}

{#if unknownRepository}
	<EmptyState title="No such repository">
		{(error as ApiError).message.replace(/^unknown/, 'The store has no')}. Choose another one above
		or show <a href={releasesUrl()}>all repositories</a>.
	</EmptyState>
{:else if error && !data}
	<ErrorState {error} what="the list of runs" onretry={() => attempt++} />
{:else if data && runs.length === 0}
	<EmptyState title="No runs yet">
		The store holds no micro benchmark runs. Runs appear here once they are imported.
	</EmptyState>
{:else}
	<div class="tbox">
		<table class="t runs">
			<thead>
				<tr>
					<th style="width: 28px"><span class="sr">Select</span></th>
					<th class="l">{several ? 'Release · repository' : 'Release'}</th>
					<th class="l">Date</th>
					<th class="l">Commit</th>
					<th>Micro benchmarks</th>
					<th>Geomean vs previous</th>
					<th>Faster</th>
					<th>Slower</th>
					{#each suiteColumns as col (col.repo + ' ' + col.suite)}
						<th title={several ? col.repo : undefined}>{col.title} {col.scale}</th>
					{/each}
					<th class="l">Run</th>
					<th class="l">Machine</th>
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
		Open a release for its micro benchmarks. Tick two rows{several ? ' of the same repository' : ''} to
		compare them.{#if linkedFigures}{' '}Click a suite figure to open that suite at the run's
			version and machine.{/if}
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
	/* Columns take the width of their content and keep 20 px between them;
	   the room left goes to the last one, so the figures stay near their
	   release at any width. */
	.runs th:not(:last-child) {
		width: 1%;
	}
	.runs th:nth-child(n + 3),
	.runs td:nth-child(n + 3) {
		padding-left: 20px;
	}
	.toolbar.repos {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 8px;
		padding-bottom: 12px;
	}
	.lbl {
		font-size: 12px;
		color: #5f6368;
	}
	.repo {
		font-size: 12px;
		color: #5f6368;
	}
	/* A suite figure keeps its score, place and chip on one line. */
	.figure {
		white-space: nowrap;
	}
	.place {
		font-size: 12px;
		margin-left: 4px;
	}
	/* A figure of another environment: grey, as the doc's table has it, and still a link. */
	.elsewhere {
		color: #5f6368;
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
