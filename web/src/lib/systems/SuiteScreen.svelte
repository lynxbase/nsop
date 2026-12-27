<!--
	The Systems screen: one suite of one repository at one scale and machine.
	The server ranks the results with the filters that change the baseline
	(systems, types, the own version and the second row) as request
	parameters; the metric only reorders the rows it sent.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, getSuiteView } from '#lib/api/client.ts';
	import type {
		Cell,
		RankedResult,
		SuiteInfo,
		SuiteRepository,
		SuiteResult,
		SuiteView
	} from '#lib/api/types.ts';
	import { formatBytes, formatRatio } from '#lib/format.ts';
	import MultiToggle from '#lib/systems/MultiToggle.svelte';
	import {
		barWidths,
		datasetText,
		formatQuality,
		formatTime,
		importText,
		machineText,
		metricsOf,
		defaultMetric,
		qualityColor,
		ratioColor,
		resultMachineTitle,
		ratioLegend,
		compareBars,
		completedText,
		queriesText,
		sentence,
		systemsText,
		systemType,
		type Metric
	} from '#lib/systems/view.ts';
	import { param, queryUrl, releaseUrl, setParams, systemsUrl, withParams } from '#lib/url.ts';
	import Chip from '#lib/ui/Chip.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import Select from '#lib/ui/Select.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';

	interface Props {
		/** Every repository with suite results, for the repository select. */
		repos: SuiteRepository[];
		repo: SuiteRepository;
		suite: SuiteInfo;
	}

	let { repos, repo, suite }: Props = $props();

	// --- URL state and the request ----------------------------------------------------

	const scaleParam = $derived(param.string(page.url, 'scale') || null);
	const machineParam = $derived(param.string(page.url, 'machine') || null);
	const systemsParam = $derived(param.list(page.url, 'systems'));
	const typesParam = $derived(param.list(page.url, 'types'));
	const versionParam = $derived(param.string(page.url, 'version') || null);
	const secondParam = $derived(param.string(page.url, 'second') || null);
	const metrics = $derived(metricsOf(suite.scoring));
	const metric = $derived(
		param.oneOf(
			page.url,
			'metric',
			metrics.map((m) => m.key),
			defaultMetric(suite.scoring)
		)
	);

	type Load =
		| { state: 'loading'; view: SuiteView | null }
		| { state: 'ok'; view: SuiteView }
		| { state: 'error'; error: unknown; view: null };

	let load = $state.raw<Load>({ state: 'loading', view: null });
	let retries = $state(0);

	$effect(() => {
		const ac = new AbortController();
		const q = {
			repo: repo.repo,
			scale: scaleParam,
			machine: machineParam,
			systems: systemsParam,
			types: typesParam,
			version: versionParam,
			second: secondParam
		};
		const fresh = retries > 0;
		// The ranking on screen stays until the next one arrives.
		load = { state: 'loading', view: untrack(() => load.view) };
		getSuiteView(suite.key, q, { signal: ac.signal, fresh }).then(
			(view) => (load = { state: 'ok', view }),
			(error) => {
				if (!ac.signal.aborted) load = { state: 'error', error, view: null };
			}
		);
		return () => ac.abort();
	});

	const view = $derived(load.view);
	const notFound = $derived(
		load.state === 'error' && load.error instanceof ApiError && load.error.status === 404
	);

	/**
	 * The view the filter rows offer their choices from: the one shown, else,
	 * when the choice has no result, the last one of this suite, else the
	 * suite's view without the machine and versions (and then without the
	 * scale). The rows stay, so the reader can change the choice that emptied
	 * the screen.
	 */
	let lastView = $state.raw<{ key: string; view: SuiteView } | null>(null);
	const lastKey = $derived(`${repo.repo} ${suite.key}`);
	$effect(() => {
		if (view) lastView = { key: untrack(() => lastKey), view };
	});
	$effect(() => {
		if (!notFound || untrack(() => lastView?.key) === lastKey) return;
		const key = lastKey;
		const ac = new AbortController();
		const q = { repo: repo.repo, systems: systemsParam, types: typesParam };
		getSuiteView(suite.key, { ...q, scale: scaleParam }, { signal: ac.signal })
			.catch(() => getSuiteView(suite.key, q, { signal: ac.signal }))
			.then(
				(v) => (lastView = { key, view: v }),
				() => {}
			);
		return () => ac.abort();
	});
	const filterView = $derived(view ?? (lastView?.key === lastKey ? lastView.view : null));

	// --- what the view shows ---------------------------------------------------------

	const scaleKey = $derived(view?.scale.key ?? scaleParam ?? suite.defaultScale);
	const machineKey = $derived(view?.machine.key ?? machineParam ?? '');
	const machineLabel = $derived(
		suite.machines.find((m) => m.key === machineKey)?.label ?? machineKey
	);
	const own = $derived(repo.system);

	/** A row's score in the metric; null sorts last, for a result without that figure. */
	const scoreOf = (r: RankedResult) => r.scores[metric];
	const ranked = $derived(
		view ? [...view.ranked].sort((a, b) => compareBars(a, b, metric, view.suite.scoring)) : []
	);
	/** What the Queries column of the bars counts; "" for load and storage, which it leaves empty. */
	const queriesTitle = $derived(
		{
			combined: "Queries with a hot time, of the suite's queries",
			cold: "Queries with a cold time, of the suite's queries",
			hot: "Queries with a hot time, of the suite's queries",
			load: '',
			storage: ''
		}[metric]
	);
	const barMax = $derived(Math.max(0, ...ranked.map((r) => scoreOf(r) ?? 0)) * 1.08);
	const queries = $derived(suite.queries);
	const queryRange = $derived(queriesText(queries.map((q) => q.label)));

	const barTitle = $derived(
		(
			{
				combined:
					suite.scoring === 'clickbench'
						? `Relative time and storage, ClickBench's weighted geometric mean: hot run 60%, cold run 20%, load time 10%, storage size 10%, over ${queryRange}`
						: suite.scoring === 'jsonbench'
							? `Relative time and storage, JSONBench's weighted geometric mean: hot run 60%, cold run 20%, load time 10%, storage size 10%, over ${queryRange}, divided by the share of the documents loaded`
							: `Relative time and storage, geometric mean over load, storage and ${queryRange}`,
				cold: `Relative cold run time, geometric mean over ${queryRange}`,
				hot: `Relative hot run time, geometric mean over ${queryRange}`,
				load: 'Relative load time',
				storage: 'Relative storage size'
			} satisfies Record<Metric, string>
		)[metric]
	);
	const timesShown = $derived(metric === 'cold' ? 'cold' : 'hot');

	const title = $derived.by(() => {
		if (!view) return '';
		return [
			datasetText(suite, view.scale),
			systemsText(
				view.ranked.map((r) => r.result),
				view.failed
			),
			machineText(view.machine)
		]
			.filter((p) => p !== null)
			.join(' · ');
	});

	/** Tags of the systems at the scale and machine, for the Type filter. */
	const tags = $derived(
		[...new Set(filterView?.systems.flatMap((s) => s.tags) ?? [])].sort((a, b) =>
			a.localeCompare(b, 'en', { sensitivity: 'base' })
		)
	);
	const nameOf = (key: string) => view?.systems.find((s) => s.key === key)?.name ?? key;
	const systemOf = (key: string) => view?.systems.find((s) => s.key === key) ?? null;
	const isOwn = (r: SuiteResult) => r.revision !== null;

	/** The system row under the pointer, highlighted in the bars, the matrix and the runs. */
	let hovered: string | null = $state(null);
	const rowId = (r: RankedResult) => r.result.id + (r.second ? '#second' : '');

	// Keeps the repository, scale and machine on the links to the Query screen.
	/** A query opens at the scale, machine and own version shown; the second row stays here. */
	const queryParams = $derived({
		repo: repo.repo,
		scale: scaleParam,
		machine: machineParam,
		version: versionParam
	});

	function rowName(r: RankedResult) {
		const name = nameOf(r.result.system);
		return isOwn(r.result) && view?.second !== null ? `${name} ${r.result.version}` : name;
	}

	function download() {
		if (!view) return;
		const a = document.createElement('a');
		a.href = URL.createObjectURL(
			new Blob([JSON.stringify(view, null, '\t')], { type: 'application/json' })
		);
		a.download = `${suite.key}_${view.scale.key}_${view.machine.key}.json`;
		a.click();
		URL.revokeObjectURL(a.href);
	}

	/** The other repository's Systems screen: the same suite when it has one, else its first. */
	function pickRepository(r: SuiteRepository) {
		const key = r.suites.some((s) => s.key === suite.key) ? suite.key : r.suites[0]?.key;
		goto(systemsUrl(key, { repo: r.repo }));
	}

	/** Whether a cell of the matrix shows a penalty, for the legend. */
	const hasPenalty = $derived(
		ranked.some((r) => [r.load, r.storage, ...Object.values(r[timesShown])].some((c) => c?.penalty))
	);
	/** Under searchbench, clickbench and jsonbench scoring a missing time that is no term of the score has no cell. */
	const scoring = $derived(view?.suite.scoring ?? suite.scoring);
	/** Whether a query cell of the matrix shows such a time, for the legend. */
	const hasMissing = $derived(
		scoring !== 'nsop' &&
			ranked.some((r) => queries.some((q) => (r[timesShown][q.key] ?? null) === null))
	);

	const filtered = $derived(systemsParam.length > 0 || typesParam.length > 0);
	const ownScripts = $derived(
		view?.ranked.find((r) => isOwn(r.result) && !r.second)?.result.source.scripts ?? null
	);
</script>

<svelte:head><title>{suite.title} · nsop</title></svelte:head>

<TitleRow kind="Suite" subject={suite.title} {title}>
	{#snippet actions()}
		{#if suite.methodology}<a class="btn" href={suite.methodology}>Read the methodology</a>{/if}
		{#if ownScripts}<a class="btn" href={ownScripts}>Reproduce the runs</a>{/if}
		<button
			type="button"
			class="btn"
			disabled={!view || view.ranked.length + view.failed.length === 0}
			title={!view ? 'No results at this scale and machine' : undefined}
			onclick={download}
		>
			Download all results
		</button>
	{/snippet}
</TitleRow>
<Tabs
	label="Suite"
	active={suite.key}
	tabs={repo.suites.map((s) => ({
		key: s.key,
		label: s.title,
		href: systemsUrl(s.key, { repo: repo.repo })
	}))}
/>

<div class="filters">
	{#if repos.length > 1}
		<div class="frow">
			<span class="flabel">Repository</span>
			<span>
				<Select
					items={repos}
					key={(r) => r.repo}
					value={repo.repo}
					label="Repository"
					width={280}
					onselect={pickRepository}
				>
					{#snippet button()}{repo.repo}{/snippet}
					{#snippet row(r, { selected })}<span class="m" style:font-weight={selected ? 500 : 400}>
							{r.repo}
						</span>{/snippet}
				</Select>
			</span>
		</div>
	{/if}
	<div class="frow">
		<span class="flabel">Scale</span>
		<ToggleGroup
			wrap
			label="Scale"
			param="scale"
			defaultValue={suite.defaultScale}
			value={scaleKey}
			options={suite.scales.map((s) => ({ value: s.key, label: s.key }))}
		/>
	</div>
	{#if filterView && filterView.systems.length > 0}
		<div class="frow">
			<span class="flabel">System</span>
			<MultiToggle
				label="System"
				param="systems"
				value={systemsParam}
				options={filterView.systems.map((s) => ({ value: s.key, label: s.name }))}
			/>
		</div>
		<div class="frow">
			<span class="flabel">Type</span>
			<MultiToggle
				label="Type"
				param="types"
				value={typesParam}
				options={tags.map((t) => ({ value: t, label: t }))}
			/>
		</div>
	{/if}
	<div class="frow">
		<span class="flabel">Machine</span>
		<ToggleGroup
			wrap
			label="Machine"
			value={machineKey}
			options={suite.machines.map((m) => ({
				value: m.key,
				label: m.label,
				href: withParams(page.url, { machine: m.key }),
				keep: true
			}))}
		/>
	</div>
	<div class="frow">
		<span class="flabel">Metric</span>
		<ToggleGroup
			wrap
			label="Metric"
			param="metric"
			defaultValue={defaultMetric(suite.scoring)}
			value={metric}
			options={metrics.map((m) => ({ value: m.key, label: m.label }))}
		/>
	</div>
	{#if filterView && filterView.version !== null}
		{@const versions = filterView.versions}
		{@const shownVersion = view?.version ?? versionParam ?? filterView.version}
		{@const shownSecond = view ? view.second : secondParam}
		<div class="frow">
			<span class="flabel">{own?.name ?? 'Version'}</span>
			<div class="versions">
				<Select
					items={versions}
					key={(v) => v.ref}
					value={shownVersion}
					label="{own?.name ?? 'Own'} version"
					width={200}
					onselect={(v) =>
						setParams({
							version: v.ref === versions[0]?.ref ? null : v.ref,
							second: v.ref === shownSecond ? null : shownSecond
						})}
				>
					{#snippet button()}{shownVersion}{/snippet}
					{#snippet row(v, { selected })}<span class="m" style:font-weight={selected ? 500 : 400}>
							{v.ref}
						</span>{/snippet}
				</Select>
				<span class="note">and show</span>
				<Select
					items={['', ...versions.map((v) => v.ref).filter((v) => v !== shownVersion)]}
					key={(v) => v || 'none'}
					value={shownSecond ?? ''}
					label="Second {own?.name ?? 'own'} version"
					width={200}
					onselect={(v) => setParams({ second: v || null })}
				>
					{#snippet button()}{shownSecond ?? 'no version'}{/snippet}
					{#snippet row(v, { selected })}<span
							class:m={v !== ''}
							style:font-weight={selected ? 500 : 400}
						>
							{v || 'no version'}
						</span>{/snippet}
				</Select>
				<span class="note">as a second row</span>
			</div>
		</div>
	{/if}
</div>

{#if load.state === 'error' && notFound}
	<EmptyState
		title="No results of {suite.title} at {scaleKey}{machineParam ? ` on ${machineLabel}` : ''}"
	>
		{load.error instanceof Error ? sentence(load.error.message) : ''}
		{#if machineParam || versionParam || secondParam}
			<a
				href={withParams(page.url, { machine: null, version: null, second: null })}
				data-sveltekit-reset="false"
			>
				Show {scaleKey} on the machine of its newest result
			</a>, or
		{/if}
		<a href={systemsUrl(suite.key, { repo: repo.repo })}>the suite at its default scale</a>.
	</EmptyState>
{:else if load.state === 'error'}
	<ErrorState error={load.error} what="the results of {suite.title}" onretry={() => retries++} />
{:else if !view}
	<div class="pending"></div>
{:else if view.ranked.length === 0 && view.failed.length === 0}
	{#if filtered}
		<EmptyState title="No system matches the filters">
			Pick other systems or types, or <a
				href={withParams(page.url, { systems: null, types: null })}
				data-sveltekit-reset="false"
			>
				show all systems
			</a>.
		</EmptyState>
	{:else}
		<EmptyState title="No results of {suite.title} at {scaleKey} on {machineLabel}" />
	{/if}
{:else}
	<div class="bars" class:stale={load.state === 'loading'}>
		<div class="bgrid bhead">
			<span class="bname">System and machine</span><span class="btitle">{barTitle}</span><span
				class="brun"
			>
				Run
			</span><span class="bq" title={queriesTitle}>{queriesTitle ? 'Queries' : ''}</span><span
				class="bscore"
			>
				Score
			</span>
		</div>
		{#each ranked as r (rowId(r))}
			{@const score = scoreOf(r)}
			{@const [w1, w10, w100] = barWidths(score ?? 0, barMax)}
			{@const id = rowId(r)}
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div
				class="bgrid brow"
				class:lx={isOwn(r.result) && !r.second}
				class:hl={hovered === id}
				onmouseenter={() => (hovered = id)}
				onmouseleave={() => (hovered = null)}
			>
				<div class="bname">
					<span style:font-weight={isOwn(r.result) ? 500 : 400}>{rowName(r)}</span>
					<span class="muted" title={resultMachineTitle(r.result.environment)}>
						({machineLabel})
					</span>
				</div>
				{#if score === null}
					<div class="reason">
						No {metrics.find((m) => m.key === metric)?.label.toLowerCase()} in this result
					</div>
				{:else}
					<div class="track" role="img" aria-label="{formatRatio(score)} of the best">
						<div style:width="{w100}%" style:background="#d2e3fc"></div>
						<div style:width="{w10}%" style:background="#8ab4f8"></div>
						<div style:width="{w1}%" style:background="#1a4fa0"></div>
					</div>
				{/if}
				<span class="brun">
					{#if r.result.status === 'partial'}
						<span title={r.result.failure ?? undefined}><Chip status="partial" /></span>
					{:else}
						<span class="m muted">{r.result.date}</span>
					{/if}
				</span><span class="m muted bq">{completedText(r, metric)}</span><span class="m bscore">
					{score === null ? '' : formatRatio(score)}
				</span>
			</div>
		{/each}
		{#each view.failed as f (f.id)}
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div
				class="bgrid brow"
				class:hl={hovered === f.id}
				onmouseenter={() => (hovered = f.id)}
				onmouseleave={() => (hovered = null)}
			>
				<div class="bname">{nameOf(f.system)} <span class="muted">({machineLabel})</span></div>
				<div class="reason" title={f.failure ?? undefined}>{f.failure ?? 'Failed'}</div>
				<span class="brun">
					{#if f.files.log}
						<a class="blk" href={f.files.log} title="Open the log of the failed run">
							<Chip tone="bad">failed</Chip>
						</a>
					{:else}
						<span title="The result has no log"><Chip tone="bad">failed</Chip></span>
					{/if}
				</span><span class="bq"></span><span class="bscore"></span>
			</div>
		{/each}
		{#if ranked.length > 0}
			<div class="legend">
				<span class="key"><span class="sw" style:background="#1a4fa0"></span>1x</span>
				<span class="key"><span class="sw" style:background="#8ab4f8"></span>10x zoom</span>
				<span class="key"><span class="sw" style:background="#d2e3fc"></span>100x zoom</span>
				<span>
					The same value at three scales, so small differences stay visible. Lower is better.
				</span>
			</div>
		{/if}
	</div>

	{#if ranked.length > 0}
		<SectionHeading
			title="Detailed comparison"
			note={timesShown === 'hot'
				? 'Hot run: the best hot attempt after one cold run. The ratio is to the fastest system for that row, after adding 10 ms to both.'
				: 'Cold run: the first run after dropping the page cache. The ratio is to the fastest system for that row, after adding 10 ms to both.'}
		/>
		<div class="scroll">
			<table class="t matrix">
				<thead>
					<tr>
						<th class="l corner"></th>
						{#each ranked as r (rowId(r))}
							{@const id = rowId(r)}
							<th
								class="col"
								title={resultMachineTitle(r.result.environment)}
								class:lx={isOwn(r.result) && !r.second}
								class:hl={hovered === id}
								onmouseenter={() => (hovered = id)}
								onmouseleave={() => (hovered = null)}
							>
								{nameOf(r.result.system)}<br /><span class="ver">{r.result.version}</span>
							</th>
						{/each}
					</tr>
				</thead>
				<tbody>
					<tr>
						<td class="l rl">Load time</td>
						{#each ranked as r (rowId(r))}
							{@render cell(rowId(r), r.load, formatTime)}
						{/each}
					</tr>
					<tr>
						<td class="l rl">Storage size</td>
						{#each ranked as r (rowId(r))}
							{@render cell(rowId(r), r.storage, (v) => formatBytes(v))}
						{/each}
					</tr>
					<tr>
						<td class="l rl">Data quality</td>
						{#each ranked as r (rowId(r))}
							{@const id = rowId(r)}
							<td
								class="c"
								class:hl={hovered === id}
								style:background={r.quality ? qualityColor(r.quality.pct) : null}
								onmouseenter={() => (hovered = id)}
								onmouseleave={() => (hovered = null)}
							>
								{#if r.quality}
									{r.quality.rows} <span class="rt">({formatQuality(r.quality.pct)})</span>
								{:else}
									<span class="muted">–</span>
								{/if}
							</td>
						{/each}
					</tr>
					<tr>
						<td
							class="l rl"
							title="Queries with a successful {timesShown} attempt, of the suite's queries"
						>
							Queries
						</td>
						{#each ranked as r (rowId(r))}
							{@const id = rowId(r)}
							<td
								class="c"
								class:hl={hovered === id}
								style:background={qualityColor((r.completed[timesShown] / r.completed.of) * 100)}
								onmouseenter={() => (hovered = id)}
								onmouseleave={() => (hovered = null)}
							>
								{r.completed[timesShown]}/{r.completed.of}
							</td>
						{/each}
					</tr>
					{#each queries as q, i (i)}
						<tr>
							<td class="l rl">
								<a href={queryUrl(suite.key, q.key, queryParams)} title={q.title}>{q.label}</a>
							</td>
							{#each ranked as r (rowId(r))}
								{@render cell(rowId(r), r[timesShown][q.key] ?? null, formatTime, scoring)}
							{/each}
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
		<div class="ratios">
			<span>Ratio</span>
			{#each ratioLegend as b (b.label)}<span class="m sw2" style:background={b.color}>
					{b.label}
				</span>{/each}
			{#if hasPenalty}
				<span class="key">
					<span class="m muted pen">n/a</span> no successful attempt, counted as a penalty in the score
				</span>
			{/if}
			{#if hasMissing}
				<span class="key">
					<span class="m muted pen">n/a</span> no successful attempt, not counted{scoring ===
					'searchbench'
						? '; more completed queries rank first'
						: ''}
				</span>
			{/if}
			<span class="hint">
				Click a query to see its text in each system, cold and hot runs, and {own?.name ??
					'the project'} across versions.
			</span>
		</div>
	{/if}

	<SectionHeading title="Runs" />
	<div class="scroll">
		<table class="t">
			<thead>
				<tr>
					<th class="l">System</th><th class="l">Version</th><th class="l">Type</th><th class="l">
						Settings
					</th><th>Run date</th><th class="l">Source</th><th class="l">Scripts</th><th class="l">
						Results
					</th>
				</tr>
			</thead>
			<tbody>
				{#each ranked as r (rowId(r))}
					{@render runRow(rowId(r), r.result)}
				{/each}
				{#each view.failed as f (f.id)}
					{@render runRow(f.id, f)}
				{/each}
			</tbody>
		</table>
	</div>
	<div style="height: 32px"></div>
{/if}

{#snippet runRow(id: string, r: SuiteResult)}
	{@const system = systemOf(r.system)}
	{@const imported = importText(r)}
	<tr
		class:hl={hovered === id}
		onmouseenter={() => (hovered = id)}
		onmouseleave={() => (hovered = null)}
	>
		<td class="l sans">
			{nameOf(r.system)}
			{#if r.status !== 'ok'}
				<span title={r.failure ?? undefined}><Chip status={r.status} /></span>
			{/if}
		</td>
		<td class="l">
			{#if r.revision?.run}<a href={releaseUrl(r.revision.run)}>
					{r.version}
				</a>{:else}{r.version}{/if}
		</td>
		<td class="l sans muted">{system ? systemType(system) : ''}</td>
		<td class="l sans">{r.settings ?? `as in ${suite.title}`}</td>
		<td>{r.date}</td>
		<td class="l sans">
			{#if imported && r.source.url}<a href={r.source.url}>
					{imported}
				</a>{:else if imported}{imported}{:else}<span class="muted">
					run by <a href="https://github.com/lynxbase/nsop">nsop</a>
				</span>{/if}
		</td>
		<td class="l sans">
			{#if r.source.scripts}<a href={r.source.scripts}>install, load, query</a>{:else}<span
					class="muted"
				>
					not recorded
				</span>{/if}
		</td>
		<td class="l sans">
			<a href={r.files.result}>result.json</a>{#if r.files.original}{' · '}<a
					href={r.files.original}
				>
					original
				</a>{/if}{#if r.files.log}{' · '}<a href={r.files.log}>log</a>{/if}
		</td>
	</tr>
{/snippet}

{#snippet cell(
	id: string,
	c: Cell | null,
	format: (v: number) => string,
	missing: SuiteInfo['scoring'] | null = null
)}
	<td
		class="c"
		class:hl={hovered === id}
		style:background={c && !c.penalty && c.ratio !== null ? ratioColor(c.ratio) : null}
		onmouseenter={() => (hovered = id)}
		onmouseleave={() => (hovered = null)}
	>
		{#if c?.penalty}
			<span
				class="muted pen"
				title={c.attemptFailed
					? `One hot attempt failed, so the query has no hot time. Counted as ${format(c.value)} in the score.`
					: `No successful attempt. Counted as ${format(c.value)} in the score.`}
			>
				n/a
			</span>
		{:else if c}
			<span style:font-weight={c.best ? 500 : null}>{format(c.value)}</span>
			{#if c.ratio !== null}<span class="rt">({formatRatio(c.ratio)})</span>{/if}
		{:else if missing !== null && missing !== 'nsop'}
			<span
				class="muted pen"
				title={missing === 'searchbench'
					? 'No successful attempt. Not counted in the score; results with more completed queries rank first.'
					: 'No successful attempt. Not counted in the score.'}
			>
				n/a
			</span>
		{:else}
			<span class="muted">–</span>
		{/if}
	</td>
{/snippet}

<style>
	.pending {
		height: 240px;
	}
	.stale {
		opacity: 0.6;
	}
	.pen {
		text-decoration: underline dotted;
		text-underline-offset: 2px;
	}
	button.btn:disabled {
		color: #9aa0a6;
		cursor: default;
		background: none;
		transform: none;
	}
	.filters {
		display: flex;
		flex-direction: column;
		gap: 8px;
		padding: 14px 16px;
		border-bottom: 1px solid #dadce0;
	}
	.frow {
		display: grid;
		grid-template-columns: 90px minmax(0, 1fr);
		gap: 8px;
		align-items: baseline;
	}
	.flabel,
	.note {
		font-size: 12px;
		color: #5f6368;
	}
	.versions {
		display: flex;
		gap: 8px;
		align-items: center;
		flex-wrap: wrap;
	}

	.bars {
		padding: 16px;
		border-bottom: 1px solid #dadce0;
	}
	.bgrid {
		display: grid;
		grid-template-columns: 250px minmax(0, 1fr) 84px 44px 64px;
		gap: 10px;
		font-size: 12px;
	}
	.bhead {
		color: #5f6368;
		margin-bottom: 4px;
	}
	.bhead .bname {
		text-align: right;
	}
	.btitle {
		text-align: center;
	}
	.bq,
	.bscore {
		text-align: right;
	}
	.brow {
		align-items: center;
		height: 22px;
	}
	.brow.lx {
		background: #e8f0fe;
	}
	.brow.hl {
		background: #f1f3f4;
	}
	.brow.lx.hl {
		background: #d2e3fc;
	}
	.bname {
		text-align: right;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.track {
		position: relative;
		height: 14px;
	}
	.track > div {
		position: absolute;
		left: 0;
		top: 0;
		bottom: 0;
	}
	.reason {
		height: 14px;
		background: #f1f3f4;
		display: flex;
		align-items: center;
		padding: 0 8px;
		font-size: 12px;
		color: #5f6368;
		min-width: 0;
		overflow: hidden;
		white-space: nowrap;
	}
	.brun :global(.chip) {
		justify-self: start;
	}
	.legend {
		display: flex;
		gap: 16px;
		font-size: 12px;
		color: #5f6368;
		justify-content: center;
		margin-top: 6px;
		flex-wrap: wrap;
	}
	.key {
		display: inline-flex;
		gap: 4px;
		align-items: center;
	}
	.sw {
		width: 10px;
		height: 10px;
		display: inline-block;
	}

	.scroll {
		overflow-x: auto;
		padding: 0 16px;
	}
	.matrix .corner {
		background: #ffffff;
	}
	.matrix .col {
		text-align: center;
		white-space: normal;
		min-width: 104px;
	}
	.matrix .col.lx {
		background: #e8f0fe;
	}
	.matrix .col.hl {
		background: #f1f3f4;
	}
	.matrix .col.lx.hl {
		background: #d2e3fc;
	}
	.ver {
		font-weight: 400;
	}
	.matrix .corner,
	.matrix .rl {
		position: sticky;
		left: 0;
		z-index: 1;
		background: #ffffff;
	}
	/* The column sticks inside the box's 16px padding; this covers cells scrolling through that gutter. */
	.matrix .corner::before,
	.matrix .rl::before {
		content: '';
		position: absolute;
		top: 0;
		bottom: 0;
		left: -16px;
		width: 16px;
		background: #ffffff;
	}
	.rl,
	.sans {
		font-family: Geist, Arial, sans-serif;
		font-size: 12px;
	}
	.matrix td.c {
		text-align: center;
	}
	.matrix td.hl {
		box-shadow:
			inset 1px 0 #9aa0a6,
			inset -1px 0 #9aa0a6;
	}
	.rt {
		color: #202124;
	}
	.ratios {
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
		padding: 10px 16px;
		font-size: 12px;
		color: #5f6368;
		align-items: center;
	}
	.sw2 {
		color: #202124;
		padding: 1px 6px;
		border-radius: 2px;
	}
	.hint {
		margin-left: 12px;
	}
	tr.hl td {
		background: #f1f3f4;
	}

	@media (max-width: 700px) {
		.bgrid {
			grid-template-columns: minmax(0, 1fr) auto auto 64px;
			grid-template-areas: 'name run queries score' 'bar bar bar bar';
			gap: 2px 10px;
		}
		.bhead {
			grid-template-areas: 'bar bar bar bar';
		}
		.bhead .bname,
		.bhead .brun,
		.bhead .bq,
		.bhead .bscore {
			display: none;
		}
		.btitle {
			text-align: left;
		}
		.brow {
			height: auto;
			padding: 3px 0;
		}
		.bname {
			grid-area: name;
			text-align: left;
		}
		.track,
		.reason,
		.btitle {
			grid-area: bar;
		}
		.brun {
			grid-area: run;
		}
		.bq {
			grid-area: queries;
		}
		.bscore {
			grid-area: score;
		}
		.hint {
			margin-left: 0;
		}
	}
	@media (max-width: 600px) {
		.frow {
			grid-template-columns: minmax(0, 1fr);
			gap: 4px;
		}
	}
</style>
