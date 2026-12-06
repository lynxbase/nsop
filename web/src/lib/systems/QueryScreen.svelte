<!--
	The Query screen: one query of a suite at one scale and machine, as the
	server answers it: each system's text, each result's attempts and answer,
	the own system by revision, and, when the harness wrote them, the stages,
	the explain output and the profile of the own result shown.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { ApiError, getQueryProfile, getSuiteQuery, getText } from '#lib/api/client.ts';
	import type {
		QueryInfo,
		QueryProfile,
		QueryView,
		SuiteInfo,
		SuiteRepository
	} from '#lib/api/types.ts';
	import { formatBytes, formatProfileValue, formatRatio } from '#lib/format.ts';
	import { buildTree, resolveZoom, zoomPath } from '#lib/profile/flame.ts';
	import FlameGraph from '#lib/profile/FlameGraph.svelte';
	import TopTable from '#lib/profile/TopTable.svelte';
	import ReleaseChart from '#lib/systems/ReleaseChart.svelte';
	import {
		formatTime,
		formatTimeShort,
		profileTypeOf,
		profileWords,
		ratioColor,
		sentence
	} from '#lib/systems/view.ts';
	import { param, queryUrl, systemsUrl, withParams } from '#lib/url.ts';
	import Breadcrumbs from '#lib/ui/Breadcrumbs.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import CodeBox from '#lib/ui/CodeBox.svelte';
	import CopyButton from '#lib/ui/CopyButton.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';

	interface Props {
		repos: SuiteRepository[];
		repo: SuiteRepository;
		suite: SuiteInfo;
		query: QueryInfo;
	}

	let { repo, suite, query }: Props = $props();

	const scaleParam = $derived(param.string(page.url, 'scale') || null);
	const machineParam = $derived(param.string(page.url, 'machine') || null);
	/** The own system's version shown; null for its newest result. */
	const versionParam = $derived(param.string(page.url, 'version') || null);
	const keep = $derived({
		repo: repo.repo,
		scale: scaleParam,
		machine: machineParam,
		version: versionParam
	});

	// --- data ------------------------------------------------------------------------

	type Load =
		| { state: 'loading'; view: QueryView | null }
		| { state: 'ok'; view: QueryView }
		| { state: 'error'; error: unknown; view: null };

	let load = $state.raw<Load>({ state: 'loading', view: null });
	let retries = $state(0);

	$effect(() => {
		const ac = new AbortController();
		const q = { repo: repo.repo, scale: scaleParam, machine: machineParam, version: versionParam };
		const fresh = retries > 0;
		load = { state: 'loading', view: untrack(() => load.view) };
		getSuiteQuery(suite.key, query.key, q, { signal: ac.signal, fresh }).then(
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
	const scaleKey = $derived(view?.scale.key ?? scaleParam ?? suite.defaultScale);
	const machineLabel = $derived(
		view?.machine.label ??
			suite.machines.find((m) => m.key === machineParam)?.label ??
			machineParam ??
			''
	);
	const nameOf = (key: string) => view?.systems.find((s) => s.key === key)?.name ?? key;
	const ownName = $derived(repo.system?.name ?? 'The project');
	const isOwn = (key: string) => key === repo.system?.key;
	const queryName = $derived(query.title ?? query.label);

	// --- query texts ---

	/** How many query texts show side by side. */
	const shownTexts = 2;
	/** Language toggles shown before "more". */
	const firstLanguages = 5;

	const order = $derived(view?.texts.map((t) => t.system) ?? []);
	const defaultLangs = $derived(order.slice(0, shownTexts));
	const langs = $derived.by(() => {
		const picked = param.list(page.url, 'lang').filter((k) => order.includes(k));
		return picked.length > 0 ? picked.slice(-shownTexts) : defaultLangs;
	});

	let moreOpen = $state(false);
	const toggles = $derived(
		order.filter((k, i) => moreOpen || i < firstLanguages || langs.includes(k))
	);
	const hiddenCount = $derived(order.length - toggles.length);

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
		const t = view?.texts.find((t) => t.system === key);
		return t?.language ? `${nameOf(key)} · ${t.language}` : nameOf(key);
	}

	// --- runs ---

	/** The best cold attempt; null when none succeeded. */
	const coldOf = (cold: (number | null)[]) => {
		const ok = cold.filter((v): v is number => v !== null);
		return ok.length > 0 ? Math.min(...ok) : null;
	};
	const hotColumns = $derived(Math.max(0, ...(view?.rows.map((r) => r.hot.length) ?? [])));

	/** Bars below this width in percent are drawn at it, so the fastest system keeps a mark. */
	const minBarPct = 0.5;
	/** Log-scale widths in percent between the fastest best hot attempt and the slowest cold one. */
	const logWidth = $derived.by(() => {
		const rows = view?.rows ?? [];
		const lo = Math.min(...rows.map((r) => r.best ?? Infinity));
		const hi = Math.max(...rows.map((r) => coldOf(r.cold) ?? r.best ?? 0));
		return (v: number | null) => {
			if (v === null) return 0;
			if (!(hi > lo)) return 100;
			return Math.max(minBarPct, (Math.log(v / lo) / Math.log(hi / lo)) * 100);
		};
	});

	// --- chart by revision ---

	let series = $state('hot');
	const seriesOptions = $derived([
		{ value: 'hot', label: 'Hot' },
		{ value: 'cold', label: 'Cold' },
		...(view?.measures.map((m) => ({ value: m.key, label: m.title })) ?? [])
	]);
	const GiB = 2 ** 30;
	const chart = $derived.by(() => {
		const h = view?.history ?? [];
		const label = (p: (typeof h)[number]) => p.revision.ref;
		if (series === 'hot' || series === 'cold') {
			const fastest = series === 'hot' ? view?.fastestHot : view?.fastestCold;
			return {
				note: series === 'hot' ? 'best hot attempt' : 'cold run',
				points: h
					.filter((p) => p[series as 'hot' | 'cold'] !== null)
					.map((p) => ({ label: label(p), value: p[series as 'hot' | 'cold'] as number })),
				reference: fastest ? { label: nameOf(fastest.system), value: fastest.value } : null,
				format: formatTimeShort,
				tick: (v: number) => `${v}s`
			};
		}
		const m = view?.measures.find((m) => m.key === series);
		const bytes = m?.unit === 'bytes';
		return {
			note: m?.title.toLowerCase() ?? series,
			points: h
				.filter((p) => p.values[series] !== undefined)
				.map((p) => ({
					label: label(p),
					value: bytes ? p.values[series] / GiB : p.values[series]
				})),
			reference: null,
			format: bytes ? (v: number) => formatBytes(v * GiB, 1) : (v: number) => `${v}`,
			tick: bytes ? (v: number) => `${v} GiB` : (v: number) => `${v}`
		};
	});

	// --- stages, explain and profile ---

	const stagePalette = ['#8ab4f8', '#c6dafc', '#a8dab5', '#fde293'];
	/** The last stage (sort and output) is the grey remainder. */
	function stageColor(i: number, n: number): string {
		return i === n - 1 ? '#dadce0' : stagePalette[i % stagePalette.length];
	}

	const insight = $derived(view?.insight ?? null);
	/** The own row the insight belongs to: its version and best hot attempt. */
	const insightRow = $derived(view?.rows.find((r) => r.result.id === insight?.result) ?? null);
	const insightVersion = $derived(insightRow?.result.version ?? '');
	/** Each stage's share of the best hot attempt. */
	const stages = $derived.by(() => {
		const best = insightRow?.best ?? null;
		return (insight?.stages ?? []).map((s) => ({
			label: s.label,
			pct: best ? Math.round((s.seconds / best) * 100) : 0
		}));
	});

	let explain = $state.raw<{ path: string; text: string | null; error: unknown }>({
		path: '',
		text: null,
		error: null
	});
	$effect(() => {
		const path = insight?.explain;
		if (!path) return;
		const ac = new AbortController();
		explain = { path, text: null, error: null };
		getText(path, { signal: ac.signal }).then(
			(text) => (explain = { path, text, error: null }),
			(error) => {
				if (!ac.signal.aborted) explain = { path, text: null, error };
			}
		);
		return () => ac.abort();
	});

	const profileTypes = $derived(insight?.profileTypes ?? []);
	const profileType = $derived(profileTypeOf(profileTypes, param.string(page.url, 'type')));
	const words = $derived(profileWords(profileType));
	const typeOptions = $derived(
		profileTypes.map((t) => ({
			value: t,
			label: t,
			href: withParams(page.url, { type: t === profileTypes[0] ? null : t }),
			keep: true
		}))
	);

	/** The profile shown, keyed by the path and type it answers. */
	let profile = $state.raw<{ key: string; data: QueryProfile | null; error: unknown }>({
		key: '',
		data: null,
		error: null
	});
	const profileKey = $derived(insight?.profile ? `${insight.profile} ${profileType}` : '');
	$effect(() => {
		const path = insight?.profile;
		const type = profileType;
		if (!path) return;
		const key = `${path} ${type}`;
		const ac = new AbortController();
		profile = { key, data: null, error: null };
		getQueryProfile(path, type, { signal: ac.signal }).then(
			(data) => (profile = { key, data, error: null }),
			(error) => {
				if (!ac.signal.aborted) profile = { key, data: null, error };
			}
		);
		return () => ac.abort();
	});

	const shownProfile = $derived(profile.key === profileKey ? profile.data : null);
	const tree = $derived(shownProfile ? buildTree(shownProfile.functions, shownProfile.root) : null);
	const rootLabel = $derived.by(() => {
		const p = shownProfile;
		if (!p) return '';
		const total = formatProfileValue(p.total, p.unit);
		return p.durationNs && p.type === 'cpu'
			? `root · ${formatTime(p.durationNs / 1e9)} wall, ${total} cpu 100%`
			: `root · ${total} (100%)`;
	});
	let profileView = $state<'flame' | 'top'>('flame');
	let selectedFn = $state('');

	/**
	 * The zoomed frame as a zoom path: page state, since the route has no
	 * parameter for it. Another query zooms to the same frame where it has it.
	 */
	let zoomedPath = $state('');
	const zoom = $derived(tree ? resolveZoom(tree, zoomedPath) : 0);
</script>

<svelte:head><title>{suite.title} {query.label} · nsop</title></svelte:head>

<TitleRow
	kind="Query"
	subject="{suite.title} {query.label}"
	title={[queryName, scaleKey, machineLabel, versionParam && `${ownName} ${versionParam}`]
		.filter((p) => p)
		.join(' · ')}
>
	{#snippet actions()}
		<a class="btn" href={systemsUrl(suite.key, keep)}>All queries</a>
		<CopyButton>Copy link</CopyButton>
	{/snippet}
</TitleRow>
<Breadcrumbs
	items={[
		{ label: 'Systems', href: systemsUrl(undefined, { repo: repo.repo }) },
		{ label: `${suite.title} ${scaleKey}`, href: systemsUrl(suite.key, keep) },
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

{#if load.state === 'error' && notFound}
	<EmptyState
		title="No results of {suite.title} {query.label} at {scaleKey}{machineParam
			? ` on ${machineLabel}`
			: ''}"
	>
		{load.error instanceof Error ? sentence(load.error.message) : ''}
		{#if versionParam}
			<a href={queryUrl(suite.key, query.key, { ...keep, version: null })}>
				Show the newest {ownName} result
			</a>, or
		{/if}
		<a href={queryUrl(suite.key, query.key, { repo: repo.repo })}>
			the query at the suite's default scale
		</a>.
	</EmptyState>
{:else if load.state === 'error'}
	<ErrorState error={load.error} what="{suite.title} {query.label}" onretry={() => retries++} />
{:else if !view}
	<div class="pending"></div>
{:else}
	{#if view.texts.length > 0}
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
				{@const t = view.texts.find((t) => t.system === key)}
				{#if t}
					<div class="text">
						<div class="texthead">
							<span>{languageLabel(key)}</span>
							{#if t.source}<a href={t.source}>source</a>{/if}
						</div>
						<CodeBox text={t.text} variant="query" copy copyLabel="Copy the {nameOf(key)} query" />
					</div>
				{/if}
			{/each}
		</div>
	{/if}

	{#if view.rows.length === 0}
		<EmptyState title="No results of {suite.title} {query.label} at {scaleKey} on {machineLabel}" />
	{:else}
		<SectionHeading
			title="Runs"
			note="Cold run after dropping the page cache, then the hot attempts. Answers are checked against the reference result where the suite has one."
		/>
		<div class="scroll" class:stale={load.state === 'loading'}>
			<table class="t">
				<thead>
					<tr>
						<th class="l">System</th><th>Cold</th>
						{#each { length: hotColumns } as _, i (i)}<th>Hot {i + 1}</th>{/each}
						<th>Best</th><th>× fastest</th><th class="l">
							Cold (light) and best hot (dark), log scale
						</th><th class="l">Answer</th>
					</tr>
				</thead>
				<tbody>
					{#each view.rows as r (r.result.id)}
						{@const lx = isOwn(r.result.system)}
						{@const cold = coldOf(r.cold)}
						<tr class:lx>
							<td class="l sans" style:font-weight={lx ? 500 : 400}>
								{nameOf(r.result.system)}
								{#if r.result.status === 'partial'}
									<span title={r.result.failure ?? undefined}><Chip status="partial" /></span>
								{/if}
							</td>
							<td>{cold === null ? '' : formatTime(cold)}</td>
							{#each { length: hotColumns } as _, i (i)}
								{@const h = r.hot[i] ?? null}
								<td>{h === null ? '' : formatTime(h)}</td>
							{/each}
							<td style="font-weight: 500">{r.best === null ? '' : formatTime(r.best)}</td>
							<td style:background={r.ratio === null ? null : ratioColor(r.ratio)}>
								{r.ratio === null ? '' : formatRatio(r.ratio)}
							</td>
							<td class="l barcell">
								{#if r.error}
									<span class="err" title={r.error}>{r.error}</span>
								{:else}
									<div class="logbar">
										<div class="cold" style:width="{logWidth(cold)}%"></div>
										<div class="hot" style:width="{logWidth(r.best)}%"></div>
									</div>
								{/if}
							</td>
							<td class="l sans">
								{#if r.answer.check === 'match'}<Chip tone="good">
										match
									</Chip>{:else if r.answer.check === 'mismatch'}<Chip tone="bad">
										differs
									</Chip>{/if}
								{#if r.answer.rows !== null}<span class="muted">{r.answer.rows} rows</span>{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>

		<div class="pair">
			<div class="half">
				<div class="head">
					<h2>{ownName} on {query.label} by version</h2>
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
						label="{ownName} {query.label} {chart.note} by version"
					/>
				{:else}
					<EmptyState title="No version of {ownName} has a result of {query.label} here yet" />
				{/if}
			</div>
			{#if insight && (stages.length > 0 || insight.explain)}
				<div class="half">
					<div class="head">
						<h2>Where {ownName} spends the time</h2>
						<span class="note">{insightVersion}, best hot attempt</span>
						<div class="spacer"></div>
						{#if insight.profile}<a href="#qprofile" class="small">{words.title} below</a>{/if}
					</div>
					{#if stages.length > 0}
						<div class="stages">
							{#each stages as st, i (st.label)}
								<div
									style:width="{st.pct}%"
									style:background={stageColor(i, stages.length)}
									title="{st.label} {st.pct}%"
								>
									{st.label}
									{st.pct}%
								</div>
							{/each}
						</div>
					{/if}
					{#if insight.explain}
						{#if explain.path === insight.explain && explain.error}
							<ErrorState error={explain.error} what="the explain output" />
						{:else}
							<pre class="m explain">{explain.path === insight.explain
									? (explain.text ?? '')
									: ''}</pre>
						{/if}
						<div class="from">The explain output the harness wrote for this result.</div>
					{/if}
				</div>
			{/if}
		</div>

		{#if insight?.profile}
			<SectionHeading
				id="qprofile"
				title="{ownName} {words.title}"
				note="{query.label}, {insightVersion}, top-down"
			>
				{#snippet actions()}
					{#if profileTypes.length > 1}
						<ToggleGroup label="Sample type" value={profileType} options={typeOptions} />
					{/if}
					<button
						type="button"
						class="tg"
						class:on={profileView === 'flame'}
						aria-pressed={profileView === 'flame'}
						onclick={() => (profileView = 'flame')}
					>
						Flame graph
					</button>
					<button
						type="button"
						class="tg"
						class:on={profileView === 'top'}
						aria-pressed={profileView === 'top'}
						onclick={() => (profileView = 'top')}
					>
						Top
					</button>
					{#if zoom > 0 && profileView === 'flame'}
						<button
							type="button"
							class="btn"
							title="Show the whole profile (Esc)"
							onclick={() => (zoomedPath = '')}
						>
							Reset zoom
						</button>
					{/if}
					{#if insight.pprof}<a class="btn" href={insight.pprof} download>Download .pprof</a>{/if}
				{/snippet}
			</SectionHeading>
			{#if profile.key === profileKey && profile.error}
				<ErrorState error={profile.error} what="the {words.title}" />
			{:else if tree && shownProfile && profileView === 'flame'}
				<FlameGraph
					{tree}
					{zoom}
					unit={shownProfile.unit}
					{rootLabel}
					onzoom={(node) => (zoomedPath = zoomPath(tree, node))}
				/>
			{:else if shownProfile && profileView === 'top'}
				<div class="top">
					<TopTable
						functions={shownProfile.functions}
						unit={shownProfile.unit}
						total={shownProfile.total}
						limit={20}
						selected={selectedFn}
						onselect={(f) => (selectedFn = f.name)}
					/>
				</div>
			{:else}
				<div class="pending small-pending"></div>
			{/if}
			{#if shownProfile}
				<div class="foot">
					Width is {words.width}. Click a frame to zoom; Alt-click opens the source of a function
					that has a link. Open locally:
					<code class="m code">go tool pprof -http=: {shownProfile.file.split('/').pop()}</code>
				</div>
			{/if}
		{/if}
		<div style="height: 24px"></div>
	{/if}
{/if}

<style>
	.pending {
		height: 240px;
	}
	.small-pending {
		height: 120px;
	}
	.stale {
		opacity: 0.6;
	}
	.err {
		font-size: 12px;
		color: #c5221f;
	}
	.top {
		padding: 0 16px;
	}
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
	/* auto-fill keeps a lone chart in its half: stretched, its text would grow with it. */
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(460px, 100%), 1fr));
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
	.foot {
		padding: 8px 16px;
	}
	.code {
		color: #202124;
	}
</style>
