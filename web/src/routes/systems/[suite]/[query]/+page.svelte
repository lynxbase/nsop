<script lang="ts">
	import { page } from '$app/state';
	import { formatBytes } from '#lib/format.ts';
	import { buildTree, resolveZoom, zoomPath } from '#lib/profile/flame.ts';
	import FlameGraph from '#lib/profile/FlameGraph.svelte';
	import {
		formatRatio,
		formatTime,
		formatTimeShort,
		queryView,
		ratioColor,
		systemOf
	} from '#lib/systems/compute.ts';
	import {
		defaultMachine,
		defaultScale,
		languageOrder,
		lynxdbQuerySource,
		machines,
		scales
	} from '#lib/systems/fixture.ts';
	import ReleaseChart from '#lib/systems/ReleaseChart.svelte';
	import { param, queryUrl, systemsUrl, withParams } from '#lib/url.ts';
	import Breadcrumbs from '#lib/ui/Breadcrumbs.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import CodeBox from '#lib/ui/CodeBox.svelte';
	import CopyButton from '#lib/ui/CopyButton.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
	const suite = $derived(data.suite);
	const query = $derived(data.query);

	const scale = $derived(
		param.oneOf(
			page.url,
			'scale',
			scales.map((s) => s.key),
			defaultScale
		)
	);
	const machine = $derived(
		param.oneOf(
			page.url,
			'machine',
			machines.map((m) => m.key),
			defaultMachine
		)
	);
	const view = $derived(queryView(suite, query, scale, machine));
	const keep = $derived({
		scale: scale === defaultScale ? null : scale,
		machine: machine === defaultMachine ? null : machine
	});

	// --- query texts ---

	/** How many query texts show side by side. */
	const shownTexts = 2;
	/** Language toggles shown before "more". */
	const firstLanguages = 5;
	const defaultLangs = languageOrder.slice(0, shownTexts);

	const langs = $derived.by(() => {
		const picked = param.list(page.url, 'lang').filter((k) => languageOrder.includes(k));
		return picked.length > 0 ? picked.slice(-shownTexts) : defaultLangs;
	});

	let moreOpen = $state(false);
	const toggles = $derived(
		languageOrder.filter((k, i) => moreOpen || i < firstLanguages || langs.includes(k))
	);
	const hiddenCount = $derived(languageOrder.length - toggles.length);

	/** The URL with one language toggled: a third pick drops the oldest, the last one stays. */
	function langHref(key: string): string {
		let next = langs.includes(key) ? langs.filter((k) => k !== key) : [...langs, key];
		if (next.length === 0) next = langs;
		next = next.slice(-shownTexts);
		const isDefault =
			next.length === defaultLangs.length && next.every((k, i) => k === defaultLangs[i]);
		return withParams(page.url, { lang: isDefault ? null : next });
	}

	function languageLabel(key: string): string {
		const s = systemOf(key);
		return `${s.name} · ${s.queryLanguage}`;
	}

	// --- chart by release ---

	type Series = 'hot' | 'cold' | 'memory';
	const seriesOptions: { value: Series; label: string }[] = [
		{ value: 'hot', label: 'Hot' },
		{ value: 'cold', label: 'Cold' },
		{ value: 'memory', label: 'Memory' }
	];
	let series: Series = $state('hot');
	const GiB = 2 ** 30;
	const chart = $derived.by(() => {
		const h = view.history;
		const value = series;
		if (value === 'memory') {
			return {
				note: 'peak memory',
				points: h
					.filter((p) => p.memoryBytes !== null)
					.map((p) => ({ label: p.version, value: (p.memoryBytes as number) / GiB })),
				reference: null,
				format: (v: number) => formatBytes(v * GiB, 1),
				tick: (v: number) => `${v} GiB`
			};
		}
		const fastest = value === 'hot' ? view.fastestHot : view.fastestCold;
		return {
			note: value === 'hot' ? 'best hot run' : 'cold run',
			points: h.map((p) => ({ label: p.version, value: p[value] })),
			reference: fastest ? { label: fastest.name, value: fastest.value } : null,
			format: formatTimeShort,
			tick: (v: number) => `${v}s`
		};
	});

	// --- stages ---

	const stagePalette = ['#8ab4f8', '#c6dafc', '#a8dab5', '#fde293'];
	/** The last stage (sort and output) is the grey remainder. */
	function stageColor(i: number, n: number): string {
		return i === n - 1 ? '#dadce0' : stagePalette[i % stagePalette.length];
	}

	const insight = $derived(view.insight);
	const cores = $derived(machines.find((m) => m.key === machine)?.vcpus ?? 0);
	const rootLabel = $derived.by(() => {
		if (!insight) return '';
		const p = insight.profile;
		return `root · ${p.wallSec.toFixed(2)}s wall, ${(p.total / 1e9).toFixed(1)}s CPU 100%`;
	});
	const tree = $derived(
		insight ? buildTree(insight.profile.functions, insight.profile.root) : null
	);

	/**
	 * The zoomed frame as a zoom path: page state, since the route has no
	 * parameter for it. Another query zooms to the same frame where it has it.
	 */
	let zoomedPath = $state('');
	const zoom = $derived(tree ? resolveZoom(tree, zoomedPath) : 0);
	const previous = $derived(
		view.history.length > 1 ? view.history[view.history.length - 2].version : null
	);
</script>

<svelte:head><title>{suite.label} {query.label} · nsop</title></svelte:head>

<TitleRow
	kind="Query"
	subject="{suite.label} {query.label}"
	title="{query.title} · {scale} · {machine}"
>
	{#snippet actions()}
		<a class="btn" href={systemsUrl(suite.key, keep)}>All queries</a>
		<CopyButton>Copy link</CopyButton>
	{/snippet}
</TitleRow>
<Breadcrumbs
	items={[
		{ label: 'Systems', href: systemsUrl() },
		{ label: `${suite.label} ${scale}`, href: systemsUrl(suite.key, keep) },
		{ label: query.label }
	]}
/>
<Tabs
	label="Query"
	active={query.key}
	tabs={suite.queries.map((q) => ({
		key: q.key,
		label: q.label,
		href: queryUrl(suite.key, q.key, { ...keep, lang: page.url.searchParams.get('lang') })
	}))}
/>
<div style="height: 10px"></div>

<div class="langs" role="group" aria-label="Query languages shown">
	{#each toggles as key (key)}
		{@const on = langs.includes(key)}
		<a
			class="tg"
			class:on
			href={langHref(key)}
			aria-current={on ? 'true' : undefined}
			data-sveltekit-reset="false"
		>
			{languageLabel(key)}
		</a>
	{/each}
	{#if hiddenCount > 0 || moreOpen}
		<button
			type="button"
			class="tg"
			aria-expanded={moreOpen}
			onclick={() => (moreOpen = !moreOpen)}
		>
			{moreOpen ? 'fewer' : `${hiddenCount} more`}
		</button>
	{/if}
</div>
<div class="texts">
	{#each langs as key (key)}
		{@const s = systemOf(key)}
		{@const text = query.texts[key] ?? null}
		{@const source =
			key === 'lynxdb' ? view.lynxdb && lynxdbQuerySource(view.lynxdb) : s.querySource}
		<div class="text">
			<div class="texthead">
				<span>{s.name} · {s.queryLanguage}</span>
				{#if source}<a href={source}>source</a>{/if}
			</div>
			{#if text !== null}
				<CodeBox {text} variant="query" copy copyLabel="Copy the {s.name} query" />
			{:else}
				<div class="none">
					{s.name} has no {s.queryLanguage} form of this query; the suite skips it.
				</div>
			{/if}
		</div>
	{/each}
</div>

{#if view.rows.length === 0}
	<EmptyState title="No runs of {suite.label} {query.label} at {scale} on {machine} yet">
		Runs at this scale and machine will appear here; the query has results at
		<a href={queryUrl(suite.key, query.key)}>{defaultScale} on {defaultMachine}</a>.
	</EmptyState>
{:else}
	<SectionHeading
		title="Runs"
		note="Cold run after dropping the page cache, then three hot runs. Answers are checked against the reference result."
	/>
	<div class="scroll">
		<table class="t">
			<thead>
				<tr>
					<th class="l">System</th><th>Cold</th><th>Hot 1</th><th>Hot 2</th><th>Hot 3</th><th>
						Best
					</th><th>× fastest</th><th class="l">Cold (light) and best hot (dark), log scale</th><th
						class="l"
					>
						Answer
					</th>
				</tr>
			</thead>
			<tbody>
				{#each view.rows as r (r.system.key)}
					{@const lx = r.system.key === 'lynxdb'}
					<tr class:lx>
						<td class="l sans" style:font-weight={lx ? 500 : 400}>{r.system.name}</td>
						<td>{formatTime(r.cold)}</td>
						{#each r.hot as h, i (i)}<td>{formatTime(h)}</td>{/each}
						<td style="font-weight: 500">{formatTime(r.best)}</td>
						<td style:background={ratioColor(r.ratio)}>{formatRatio(r.ratio)}</td>
						<td class="l barcell">
							<div class="logbar">
								<div class="cold" style:width="{r.coldWidth}%"></div>
								<div class="hot" style:width="{r.bestWidth}%"></div>
							</div>
						</td>
						<td class="l sans">
							{#if r.answer.match}<Chip tone="good">match</Chip>{:else}<Chip tone="bad">
									differs
								</Chip>{/if}
							<span class="muted">{r.answer.rows} rows</span>
						</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	<div class="pair">
		<div class="half">
			<div class="head">
				<h2>LynxDB on {query.label} by release</h2>
				<span class="note">{chart.note}</span>
				<div class="spacer"></div>
				{#each seriesOptions as o (o.value)}
					<button
						type="button"
						class="tg"
						class:on={series === o.value}
						aria-pressed={series === o.value}
						onclick={() => (series = o.value)}
					>
						{o.label}
					</button>
				{/each}
			</div>
			{#if chart.points.length > 0}
				<ReleaseChart
					points={chart.points}
					reference={chart.reference}
					format={chart.format}
					tick={chart.tick}
					label="LynxDB {query.label} {chart.note} by release"
				/>
			{:else}
				<EmptyState title="No LynxDB release has run {query.label} yet" />
			{/if}
		</div>
		{#if insight}
			<div class="half">
				<div class="head">
					<h2>Where LynxDB spends the time</h2>
					<span class="note">{insight.version}, hot run</span>
					<div class="spacer"></div>
					<a href="#qprofile" class="small">CPU profile below</a>
				</div>
				<div class="stages">
					{#each insight.stages as st, i (st.label)}
						<div
							style:width="{st.pct}%"
							style:background={stageColor(i, insight.stages.length)}
							title="{st.label} {st.pct}%"
						>
							{st.label}
							{st.pct}%
						</div>
					{/each}
				</div>
				<pre class="m explain">{insight.explain}</pre>
				<div class="from">
					From <span class="m">explain analyze</span>, profile written by
					<span class="m">LYNXDB_BENCH_PROFILE</span>.
				</div>
			</div>
		{/if}
	</div>

	{#if insight}
		<SectionHeading
			id="qprofile"
			title="LynxDB CPU profile"
			note="{query.label}, {insight.version}, hot run, top-down · written by LYNXDB_BENCH_PROFILE"
		>
			{#snippet actions()}
				<span class="tg on">cpu</span>
				<button
					type="button"
					class="tg off"
					aria-disabled="true"
					title="The runner keeps only the CPU profile of systems queries"
				>
					alloc_space
				</button>
				{#if previous}
					<button
						type="button"
						class="tg off"
						aria-disabled="true"
						title="The CPU profile of {previous} on this query is not stored"
					>
						Diff vs {previous}
					</button>
				{/if}
				{#if zoom > 0}
					<button
						type="button"
						class="btn"
						title="Show the whole profile (Esc)"
						onclick={() => (zoomedPath = '')}
					>
						Reset zoom
					</button>
				{/if}
				<button
					type="button"
					class="btn off"
					aria-disabled="true"
					title="Profiles of systems runs are not published for download yet"
				>
					Download .pprof
				</button>
			{/snippet}
		</SectionHeading>
		{#if tree}
			<FlameGraph
				{tree}
				{zoom}
				unit="nanoseconds"
				{rootLabel}
				onzoom={(node) => (zoomedPath = zoomPath(tree, node))}
			/>
		{/if}
		<div class="foot">
			Width is CPU time across {cores} cores. Click a frame to zoom; Alt-click opens the source of a function
			that has a link, for LynxDB at {insight.version}. Open locally:
			<code class="m code">go tool pprof -http=: {insight.profile.file}</code>
		</div>
	{/if}
	<div style="height: 24px"></div>
{/if}

<style>
	.langs {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
		padding: 4px 16px 10px;
	}
	.texts {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(420px, 100%), 1fr));
		gap: 24px;
		padding: 0 16px 16px;
		border-bottom: 1px solid #dadce0;
	}
	.text {
		min-width: 0;
	}
	.texthead {
		display: flex;
		font-size: 12px;
		color: #5f6368;
		margin-bottom: 6px;
	}
	.texthead a {
		margin-left: auto;
	}
	.none {
		padding: 12px;
		background: #f8f9fa;
		border: 1px solid #dadce0;
		border-radius: 4px;
		font-size: 12px;
		color: #5f6368;
	}
	.scroll {
		overflow-x: auto;
		padding: 0 16px;
	}
	.sans {
		font-family: Geist, Arial, sans-serif;
	}
	tr.lx td {
		background: #e8f0fe;
	}
	.barcell {
		width: 30%;
		min-width: 160px;
	}
	.logbar {
		position: relative;
		height: 12px;
		background: #f8f9fa;
	}
	.logbar > div {
		position: absolute;
		left: 0;
	}
	.cold {
		top: 0;
		bottom: 0;
		background: #d2e3fc;
	}
	.hot {
		top: 3px;
		bottom: 3px;
		background: #1a4fa0;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(460px, 100%), 1fr));
		gap: 32px;
		padding: 16px;
	}
	.half {
		min-width: 0;
	}
	.head {
		display: flex;
		align-items: center;
		gap: 8px;
		margin-bottom: 6px;
		flex-wrap: wrap;
	}
	h2 {
		margin: 0;
		font-size: 14px;
		font-weight: 500;
	}
	.note {
		font-size: 12px;
		color: #5f6368;
	}
	.small {
		font-size: 12px;
	}
	.stages {
		display: flex;
		height: 22px;
		border-radius: 2px;
		overflow: hidden;
		margin-bottom: 10px;
	}
	.stages > div {
		font-size: 12px;
		padding: 0 4px;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		line-height: 22px;
	}
	.explain {
		margin: 0;
		padding: 12px;
		background: #f8f9fa;
		border: 1px solid #dadce0;
		border-radius: 4px;
		font-size: 12px;
		line-height: 17px;
		overflow-x: auto;
	}
	.from {
		font-size: 12px;
		color: #5f6368;
		margin-top: 6px;
	}
	/* As a disabled option of ToggleGroup and a disabled .btn: muted, without hover. */
	.tg.off,
	.tg.off:hover {
		color: #9aa0a6;
		border-color: #e8eaed;
		cursor: not-allowed;
	}
	.btn.off,
	.btn.off:hover {
		color: #9aa0a6;
		background: none;
		cursor: default;
	}
	.off:active {
		transform: none;
	}
	.foot {
		padding: 8px 16px;
	}
	.code {
		color: #202124;
	}
</style>
