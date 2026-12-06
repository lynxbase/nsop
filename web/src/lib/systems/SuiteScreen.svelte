<script lang="ts">
	import { page } from '$app/state';
	import { formatBytes, formatRatio } from '#lib/format.ts';
	import {
		barWidths,
		datasetText,
		defaultFilters,
		formatQuality,
		formatTime,
		machineText,
		metrics,
		qualityColor,
		ratioColor,
		ratioLegend,
		suiteView,
		systemType,
		typeFilters,
		type Metric,
		type SuiteFilters
	} from '#lib/systems/compute.ts';
	import {
		defaultMachine,
		defaultScale,
		machines,
		repo,
		scales,
		suites,
		summaries,
		systems
	} from '#lib/systems/fixture.ts';
	import MultiToggle from '#lib/systems/MultiToggle.svelte';
	import {
		param,
		queryUrl,
		releasesUrl,
		releaseUrl,
		setParams,
		systemsUrl,
		withParams
	} from '#lib/url.ts';
	import Chip from '#lib/ui/Chip.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import Select from '#lib/ui/Select.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';
	import type { Suite } from './types.ts';

	let { suite }: { suite: Suite } = $props();

	const filters: SuiteFilters = $derived.by(() => {
		const url = page.url;
		const systemKeys = systems.map((s) => s.key);
		const typeKeys = typeFilters.map((t) => t.key as string);
		return {
			scale: param.oneOf(
				url,
				'scale',
				scales.map((s) => s.key),
				defaultScale
			),
			machine: param.oneOf(
				url,
				'machine',
				machines.map((m) => m.key),
				defaultMachine
			),
			systems: param.list(url, 'system').filter((k) => systemKeys.includes(k)),
			types: param.list(url, 'type').filter((k) => typeKeys.includes(k)),
			metric: param.oneOf(
				url,
				'metric',
				metrics.map((m) => m.key),
				defaultFilters.metric
			),
			lynxdb: param.string(url, 'lynxdb') || null,
			second: param.string(url, 'second') || null
		};
	});
	const view = $derived(suiteView(suite, filters));
	const metric = $derived(filters.metric);
	const queries = $derived(suite.queries);
	const queryRange = $derived(
		queries.length > 0 ? `${queries[0].label}–${queries[queries.length - 1].label}` : ''
	);
	const machineKey = $derived(filters.machine);

	const barTitle = $derived(
		(
			{
				combined: `Relative time and storage, geometric mean over load, storage and ${queryRange}`,
				cold: `Relative cold run time, geometric mean over ${queryRange}`,
				hot: `Relative hot run time, geometric mean over ${queryRange}`,
				load: 'Relative load time',
				storage: 'Relative storage size'
			} satisfies Record<Metric, string>
		)[metric]
	);
	const timesShown = $derived(metric === 'cold' ? 'cold' : 'hot');

	const title = $derived.by(() => {
		const parts = [datasetText(suite, filters.scale)];
		parts.push(view.systemCount > 0 ? `${view.systemCount} systems` : 'no runs yet');
		parts.push(machineText(machineKey));
		return parts.filter((p) => p !== null).join(' · ');
	});

	/** The system row under the pointer, highlighted in the bars, the matrix and the runs. */
	let hovered: string | null = $state(null);

	// Keeps scale and machine on the links to the Query screen.
	const queryParams = $derived({
		scale: filters.scale === defaultScale ? null : filters.scale,
		machine: filters.machine === defaultMachine ? null : filters.machine
	});

	function rowName(r: { system: { key: string; name: string }; run: { version: string | null } }) {
		return r.system.key === 'lynxdb' && view.second !== null
			? `${r.system.name} ${r.run.version}`
			: r.system.name;
	}

	function download() {
		const body = JSON.stringify(view.all, null, '\t');
		const a = document.createElement('a');
		a.href = URL.createObjectURL(new Blob([body], { type: 'application/json' }));
		a.download = `${suite.key}_${filters.scale}_${filters.machine}.json`;
		a.click();
		URL.revokeObjectURL(a.href);
	}

	const filtered = $derived(filters.systems.length > 0 || filters.types.length > 0);
</script>

<svelte:head><title>{suite.label} · nsop</title></svelte:head>

<TitleRow kind="Suite" subject={suite.label} {title}>
	{#snippet actions()}
		{#if suite.methodology}<a class="btn" href={suite.methodology}>Read the methodology</a>{/if}
		<a class="btn" href="https://github.com/lynxbase/ClickBench">Reproduce the runs</a>
		<button
			type="button"
			class="btn"
			disabled={view.all.length === 0}
			title={view.all.length === 0 ? 'No results at this scale and machine yet' : undefined}
			onclick={download}
		>
			Download all results
		</button>
	{/snippet}
</TitleRow>
<Tabs
	label="Suite"
	active={suite.key}
	tabs={suites.map((s) => ({
		key: s.key,
		label: s.label,
		href: systemsUrl(s.key, Object.fromEntries(page.url.searchParams))
	}))}
/>

<div class="filters">
	<div class="frow">
		<span class="flabel">Scale</span>
		<ToggleGroup
			wrap
			label="Scale"
			param="scale"
			defaultValue={defaultScale}
			value={filters.scale}
			options={scales.map((s) => ({ value: s.key, label: s.key }))}
		/>
	</div>
	<div class="frow">
		<span class="flabel">System</span>
		<MultiToggle
			label="System"
			param="system"
			value={filters.systems}
			options={systems.map((s) => ({ value: s.key, label: s.name }))}
		/>
	</div>
	<div class="frow">
		<span class="flabel">Type</span>
		<MultiToggle
			label="Type"
			param="type"
			value={filters.types}
			options={typeFilters.map((t) => ({ value: t.key, label: t.label }))}
		/>
	</div>
	<div class="frow">
		<span class="flabel">Machine</span>
		<ToggleGroup
			wrap
			label="Machine"
			param="machine"
			defaultValue={defaultMachine}
			value={filters.machine}
			options={machines.map((m) => ({ value: m.key, label: m.key }))}
		/>
	</div>
	<div class="frow">
		<span class="flabel">Metric</span>
		<ToggleGroup
			wrap
			label="Metric"
			param="metric"
			value={metric}
			options={metrics.map((m) => ({ value: m.key, label: m.label }))}
		/>
	</div>
	{#if view.lynxdb !== null}
		<div class="frow">
			<span class="flabel">LynxDB</span>
			<div class="versions">
				<Select
					items={view.versions}
					key={(v) => v}
					value={view.lynxdb}
					label="LynxDB version"
					width={200}
					onselect={(v) =>
						setParams({
							lynxdb: v === view.versions[0] ? null : v,
							second: v === view.second ? null : view.second
						})}
				>
					{#snippet button()}{view.lynxdb}{/snippet}
					{#snippet row(v, { selected })}<span class="m" style:font-weight={selected ? 500 : 400}>
							{v}
						</span>{/snippet}
				</Select>
				<span class="note">and show</span>
				<Select
					items={['', ...view.versions.filter((v) => v !== view.lynxdb)]}
					key={(v) => v || 'none'}
					value={view.second ?? ''}
					label="Second LynxDB version"
					width={200}
					onselect={(v) => setParams({ second: v || null })}
				>
					{#snippet button()}{view.second ?? 'no version'}{/snippet}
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

{#if view.ranked.length === 0 && view.pending.length === 0}
	{#if filtered && view.all.length > 0}
		<EmptyState title="No system matches the filters">
			Pick other systems or types, or <a
				href={withParams(page.url, { system: null, type: null })}
				data-sveltekit-reset="false"
			>
				show all systems
			</a>.
		</EmptyState>
	{:else if suite.queries.length === 0 && summaries.some((s) => s.suite === suite.key)}
		<EmptyState title="No per-query results of {suite.label} yet">
			{suite.label} summary scores are shown on the <a href={releasesUrl()}>Releases screen</a>; the
			per-query results are not published here yet.
		</EmptyState>
	{:else if suite.queries.length === 0}
		<EmptyState title="No runs of {suite.label} yet">
			Once the systems runner has run {suite.label}, its bars, the comparison of every query and the
			table of runs appear here.
		</EmptyState>
	{:else}
		<EmptyState title="No runs of {suite.label} at {filters.scale} on {filters.machine} yet">
			Runs at this scale and machine will appear here; {suite.label} has results at
			<a href={systemsUrl(suite.key)}>{defaultScale} on {defaultMachine}</a>.
		</EmptyState>
	{/if}
{:else}
	<div class="bars">
		<div class="bgrid bhead">
			<span class="bname">System and machine</span><span class="btitle">{barTitle}</span><span
				class="brun"
			>
				Run
			</span><span class="bscore">Score</span>
		</div>
		{#each view.ranked as r (r.id)}
			{@const [w1, w10, w100] = barWidths(r.scores[metric], view.barMax)}
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div
				class="bgrid brow"
				class:lx={r.system.key === 'lynxdb' && !r.second}
				class:hl={hovered === r.id}
				onmouseenter={() => (hovered = r.id)}
				onmouseleave={() => (hovered = null)}
			>
				<div class="bname">
					<span style:font-weight={r.system.key === 'lynxdb' ? 500 : 400}>{rowName(r)}</span>
					<span class="muted">({machineKey})</span>
				</div>
				<div class="track" role="img" aria-label="{formatRatio(r.scores[metric])} of the best">
					<div style:width="{w100}%" style:background="#d2e3fc"></div>
					<div style:width="{w10}%" style:background="#8ab4f8"></div>
					<div style:width="{w1}%" style:background="#1a4fa0"></div>
				</div>
				<span class="m muted brun">{r.run.date}</span><span class="m bscore">
					{formatRatio(r.scores[metric])}
				</span>
			</div>
		{/each}
		{#each view.pending as p (p.id)}
			<!-- svelte-ignore a11y_no_static_element_interactions -->
			<div
				class="bgrid brow"
				class:hl={hovered === p.id}
				onmouseenter={() => (hovered = p.id)}
				onmouseleave={() => (hovered = null)}
			>
				<div class="bname">{p.system.name} <span class="muted">({machineKey})</span></div>
				<div class="reason">{p.run.reason}</div>
				<span class="brun">
					{#if p.run.status === 'failed' && p.run.log}
						<a class="blk" href={p.run.log} title="Open the log of the failed run">
							<Chip tone="bad">failed</Chip>
						</a>
					{:else if p.run.status === 'failed'}
						<span title="The log of the failed run is not published yet">
							<Chip tone="bad">failed</Chip>
						</span>
					{:else}
						<Chip tone="neutral">{p.run.status}</Chip>
					{/if}
				</span><span class="bscore"></span>
			</div>
		{/each}
		{#if view.ranked.length > 0}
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

	{#if view.ranked.length > 0}
		<SectionHeading
			title="Detailed comparison"
			note={timesShown === 'hot'
				? 'Hot run: best of 3 after one cold run. The ratio is to the fastest system for that row, after adding 10 ms to both.'
				: 'Cold run: the first run after dropping the page cache. The ratio is to the fastest system for that row, after adding 10 ms to both.'}
		/>
		<div class="scroll">
			<table class="t matrix">
				<thead>
					<tr>
						<th class="l corner"></th>
						{#each view.ranked as r (r.id)}
							<th
								class="col"
								class:lx={r.system.key === 'lynxdb' && !r.second}
								class:hl={hovered === r.id}
								onmouseenter={() => (hovered = r.id)}
								onmouseleave={() => (hovered = null)}
							>
								{r.system.name}<br /><span class="ver">{r.run.version}</span>
							</th>
						{/each}
					</tr>
				</thead>
				<tbody>
					<tr>
						<td class="l rl">Load time</td>
						{#each view.ranked as r (r.id)}
							{@render cell(r.id, formatTime(r.load.value), r.load.ratio, r.load.best)}
						{/each}
					</tr>
					<tr>
						<td class="l rl">Storage size</td>
						{#each view.ranked as r (r.id)}
							{@render cell(r.id, formatBytes(r.storage.value), r.storage.ratio, r.storage.best)}
						{/each}
					</tr>
					<tr>
						<td class="l rl">Data quality</td>
						{#each view.ranked as r (r.id)}
							<td
								class="c"
								class:hl={hovered === r.id}
								style:background={qualityColor(r.quality.pct)}
								onmouseenter={() => (hovered = r.id)}
								onmouseleave={() => (hovered = null)}
							>
								{r.quality.rows} <span class="rt">({formatQuality(r.quality.pct)})</span>
							</td>
						{/each}
					</tr>
					{#each queries as q (q.key)}
						<tr>
							<td class="l rl">
								<a href={queryUrl(suite.key, q.key, queryParams)} title={q.title}>{q.label}</a>
							</td>
							{#each view.ranked as r (r.id)}
								{@const c = r[timesShown][q.key]}
								{@render cell(r.id, formatTime(c.value), c.ratio, c.best)}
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
			<span class="hint">
				Click a query to see its text in each system, cold and hot runs, and LynxDB across versions.
			</span>
		</div>

		<SectionHeading title="Runs" />
		<div class="scroll">
			<table class="t">
				<thead>
					<tr>
						<th class="l">System</th><th class="l">Version</th><th class="l">Type</th><th class="l">
							Settings
						</th><th>Run date</th><th class="l">Scripts</th><th class="l">Results</th>
					</tr>
				</thead>
				<tbody>
					{#each view.ranked as r (r.id)}
						<tr
							class:hl={hovered === r.id}
							onmouseenter={() => (hovered = r.id)}
							onmouseleave={() => (hovered = null)}
						>
							<td class="l sans">{r.system.name}</td>
							<td class="l">
								{#if r.system.key === 'lynxdb' && r.run.version}<a
										href={releaseUrl({ ref: r.run.version, repo })}
									>
										{r.run.version}
									</a>{:else}{r.run.version}{/if}
							</td>
							<td class="l sans muted">{systemType(r.system)}</td>
							<td class="l sans">
								{r.run.source.kind === 'imported'
									? `imported from ${r.run.source.from}`
									: r.run.settings}
							</td>
							<td>{r.run.date}</td>
							<td class="l sans"><a href={r.run.scripts}>install, load, query</a></td>
							<td class="l sans">
								{@render file('results.json', r.run.results)}{' · '}{@render file('log', r.run.log)}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
	<div style="height: 32px"></div>
{/if}

<!-- A file every ranked run has, linked once the runner publishes it. -->
{#snippet file(label: string, url: string | null)}
	{#if url}<a href={url}>{label}</a>{:else}<span class="muted" title="not published yet">
			{label}
		</span>{/if}
{/snippet}

{#snippet cell(id: string, text: string, ratio: number, best: boolean)}
	<td
		class="c"
		class:hl={hovered === id}
		style:background={ratioColor(ratio)}
		onmouseenter={() => (hovered = id)}
		onmouseleave={() => (hovered = null)}
	>
		<span style:font-weight={best ? 500 : null}>{text}</span>
		<span class="rt">({formatRatio(ratio)})</span>
	</td>
{/snippet}

<style>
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
		grid-template-columns: 250px minmax(0, 1fr) 84px 64px;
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
		background: repeating-linear-gradient(135deg, #f1f3f4 0 6px, #e8eaed 6px 12px);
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
			grid-template-columns: minmax(0, 1fr) auto 64px;
			grid-template-areas: 'name run score' 'bar bar bar';
			gap: 2px 10px;
		}
		.bhead {
			grid-template-areas: 'bar bar bar';
		}
		.bhead .bname,
		.bhead .brun,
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
