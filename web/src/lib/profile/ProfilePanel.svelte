<!--
	The profile section of a benchmark: sample type and view toggles, function
	search, flame graph, top table, source view and diff against the previous
	run. View state lives in the URL parameters type, view, fn, zoom and src.
-->
<script lang="ts">
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { ApiError, getProfile, pprofUrl } from '#lib/api/client.ts';
	import type { ProfileFunction, ProfileResponse, ProfileType, RunRef } from '#lib/api/types.ts';
	import { formatPct, formatProfileValue } from '#lib/format.ts';
	import { param, setParams, withParams, type ParamUpdates } from '#lib/url.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import FilterInput from '#lib/ui/FilterInput.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';
	import {
		buildTree,
		matchedValue,
		matchFunctions,
		matchingNodes,
		parseSearch,
		resolveZoom,
		zoomPath,
		type FlameTree
	} from './flame.ts';
	import FlameGraph from './FlameGraph.svelte';
	import SourceView from './SourceView.svelte';
	import TopTable from './TopTable.svelte';

	interface Props {
		run: RunRef;
		/**
		 * The run the diff view compares with; null when there is none,
		 * undefined while it is not known yet.
		 */
		previous: RunRef | null | undefined;
		pkg: string;
		/** Benchmark name without the -procs suffix. */
		name: string;
		/** Sample types the benchmark has a profile for. */
		types: ProfileType[];
		/** go test -count of the run. */
		count: number;
	}

	let { run, previous, pkg, name, types, count }: Props = $props();

	const views = ['flame', 'top', 'source', 'diff'] as const;

	// --- URL state -------------------------------------------------------------------

	const defaultType = $derived<ProfileType>(types.includes('cpu') ? 'cpu' : (types[0] ?? 'cpu'));
	const type = $derived(param.oneOf(page.url, 'type', types, defaultType));
	const viewParam = $derived(param.oneOf(page.url, 'view', views, 'flame'));
	const fnParam = $derived(param.string(page.url, 'fn'));
	const zoomParam = $derived(param.string(page.url, 'zoom'));
	const srcParam = $derived(param.string(page.url, 'src'));

	// --- data ----------------------------------------------------------------------

	type Load =
		| { state: 'loading'; data: ProfileResponse | null }
		| { state: 'ok'; data: ProfileResponse }
		| { state: 'error'; error: unknown; data: null };

	let main = $state.raw<Load>({ state: 'loading', data: null });
	/** The diff and the base and type it is of. */
	let diffLoad = $state.raw<(Load & { key: string }) | null>(null);
	let retries = $state(0);

	$effect(() => {
		if (types.length === 0) return;
		const ac = new AbortController();
		const q = { pkg, name, type };
		const fresh = retries > 0;
		// The profile on screen stays, dimmed, until the next one arrives.
		main = { state: 'loading', data: untrack(() => main.data) };
		getProfile(run.ref, q, { signal: ac.signal, fresh }).then(
			(data) => (main = { state: 'ok', data }),
			(error) => {
				if (!ac.signal.aborted) main = { state: 'error', error, data: null };
			}
		);
		return () => ac.abort();
	});

	const diffKey = $derived(previous ? `${previous.ref}\n${type}` : '');

	// The diff loads only in the diff view: the base may lack the benchmark.
	$effect(() => {
		if (!previous || types.length === 0 || viewParam !== 'diff') return;
		const ac = new AbortController();
		const key = diffKey;
		const q = { pkg, name, type, base: previous.ref };
		diffLoad = { key, state: 'loading', data: untrack(() => diffLoad?.data ?? null) };
		getProfile(run.ref, q, { signal: ac.signal }).then(
			(data) => (diffLoad = { key, state: 'ok', data }),
			(error) => {
				if (!ac.signal.aborted) diffLoad = { key, state: 'error', error, data: null };
			}
		);
		return () => ac.abort();
	});

	const profile = $derived(main.data);
	const tree = $derived(profile ? buildTree(profile.functions, profile.root) : null);
	const diffProfile = $derived(diffLoad?.data ?? null);
	const diffTree = $derived(
		diffProfile ? buildTree(diffProfile.functions, diffProfile.root) : null
	);
	const diffError = $derived(
		diffLoad?.key === diffKey && diffLoad.state === 'error' ? diffLoad.error : null
	);
	/** The base has no such profile: the diff view falls back to the flame graph. */
	const diffMissing = $derived(diffError instanceof ApiError && diffError.status === 404);
	/** The diff cannot be shown: there is no base, or the base lacks the profile. */
	const noDiff = $derived(previous === null || diffMissing);
	const view = $derived(viewParam === 'diff' && noDiff ? 'flame' : viewParam);

	const diffDisabled = $derived.by(() => {
		if (previous === null) return 'There is no earlier run of this benchmark to compare with.';
		if (previous && diffMissing) {
			return `${previous.label} has no ${type === 'cpu' ? '' : type + ' '}profile of this benchmark.`;
		}
		if (diffError) {
			return `Could not load the diff: ${diffError instanceof Error ? diffError.message : String(diffError)}`;
		}
		return undefined;
	});

	$effect(() => {
		if (viewParam === 'diff' && noDiff) {
			setParams({ view: null }, { replace: true });
		}
	});

	/** What the flame graph and the search work on: the diff tree in the diff view. */
	const shown = $derived(view === 'diff' ? diffProfile : profile);
	const shownTree = $derived(view === 'diff' ? diffTree : tree);
	const zoom = $derived(shownTree ? resolveZoom(shownTree, zoomParam) : 0);

	// --- search --------------------------------------------------------------------

	let query = $state(untrack(() => fnParam));
	let typing = false;
	$effect(() => {
		// Back and Forward change fn; the field follows unless it is being typed in.
		const v = fnParam;
		if (!typing) query = v;
	});

	const search = $derived(parseSearch(query));
	const searchError = $derived(search && 'error' in search ? search.error : null);
	const matchOf = (t: FlameTree | null) =>
		t && search && 'test' in search ? matchFunctions(t.functions, search.test) : null;
	const match = $derived(matchOf(tree));
	const shownMatch = $derived(view === 'diff' ? matchOf(diffTree) : match);
	const matched = $derived(
		shownTree && shownMatch && shownTree.total > 0
			? formatPct((matchedValue(shownTree, shownMatch) / shownTree.total) * 100)
			: null
	);

	/** Nodes Enter has zoomed to since the search last changed. */
	let visited = new Set<number>();
	let visitedFor = '';

	function nextMatch(e: SubmitEvent) {
		e.preventDefault();
		if (!shownTree || !shownMatch) return;
		const key = `${view} ${query}`;
		if (visitedFor !== key) {
			visited = new Set();
			visitedFor = key;
		}
		const nodes = matchingNodes(shownTree, shownMatch);
		if (nodes.length === 0) return;
		let next = nodes.find((n) => !visited.has(n));
		if (next === undefined) {
			visited.clear();
			next = nodes[0];
		}
		visited.add(next);
		zoomTo(shownTree, next, true);
	}

	// --- selection -----------------------------------------------------------------

	const indexOf = (t: FlameTree | null, fnName: string) =>
		t && fnName ? t.functions.findIndex((f) => f.name === fnName) : -1;
	const selected = $derived(indexOf(shownTree, srcParam));

	/** The function of the source view: the selected one, else the repo function with the most flat time. */
	const sourceFn = $derived.by((): ProfileFunction | null => {
		if (!profile) return null;
		const fs = profile.functions;
		const picked = srcParam ? fs.find((f) => f.name === srcParam) : undefined;
		if (picked) return picked;
		const heaviest = (list: ProfileFunction[]) =>
			list.reduce<ProfileFunction | null>((b, f) => (!b || f.flat > b.flat ? f : b), null);
		return heaviest(fs.filter((f) => f.origin === 'repo')) ?? heaviest(fs);
	});

	let flame: FlameGraph | undefined = $state();

	function zoomTo(t: FlameTree, node: number, select: boolean) {
		const updates: ParamUpdates = { zoom: zoomPath(t, node) || null };
		if (select && node > 0) updates.src = t.functions[t.fn[node]].name;
		setParams(updates);
	}

	function selectFunction(f: ProfileFunction) {
		setParams({ src: f.name });
		const i = indexOf(shownTree, f.name);
		if (i >= 0) flame?.reveal(i);
	}

	// --- text ----------------------------------------------------------------------

	const heading = $derived(
		type === 'cpu' ? 'CPU profile' : type === 'mutex' ? 'Mutex profile' : `Heap profile: ${type}`
	);
	const note = $derived(
		view === 'diff' && previous
			? `${name}, ${run.label} against ${previous.label}, top-down`
			: `${name}, ${run.label}, top-down`
	);

	const fileKind = $derived(type === 'cpu' ? 'cpu' : type === 'mutex' ? 'mutex' : 'mem');

	const summary = $derived.by(() => {
		const p = profile;
		if (!p) return '';
		const fmt = (v: number) => formatProfileValue(v, p.unit);
		const parts = [p.file];
		if (type === 'cpu') {
			const share = p.durationNs ? formatPct((p.total / p.durationNs) * 100) : '';
			// More samples than wall time: the benchmark ran on several cores at once.
			parts.push(
				!p.durationNs
					? `${fmt(p.total)} sampled`
					: p.total > p.durationNs
						? `${fmt(p.total)} sampled in ${fmt(p.durationNs)} (${share}, several cores)`
						: `${fmt(p.total)} of ${fmt(p.durationNs)} sampled (${share})`
			);
		} else if (type === 'alloc_space') {
			parts.push(`${fmt(p.total)} allocated`);
		} else if (type === 'alloc_objects') {
			parts.push(`${fmt(p.total)} objects allocated`);
		} else if (type === 'inuse_space') {
			parts.push(`${fmt(p.total)} in use`);
		} else {
			parts.push(`${fmt(p.total)} of contention`);
		}
		if (view === 'diff' && diffProfile?.baseTotal != null) {
			parts.push(`base ${formatProfileValue(diffProfile.baseTotal, p.unit)}`);
		}
		parts.push(`${p.runs || count} runs`);
		if (p.sampleHz) parts.push(`${p.sampleHz} Hz`);
		return parts.join(' · ');
	});

	const widthNote = $derived(
		{
			cpu: 'CPU time',
			alloc_space: 'allocated bytes',
			alloc_objects: 'allocated objects',
			inuse_space: 'bytes in use',
			mutex: 'contention time'
		}[type]
	);
	/** The server scales the base side to the iterations of head; said when it is not about 1. */
	const scaleNote = $derived.by(() => {
		const s = diffProfile?.baseScale;
		return s != null && Math.abs(s - 1) > 0.01
			? ` Per operation: base scaled ×${s.toFixed(2)} to the iterations of head.`
			: '';
	});
	const legendNote = $derived(
		view === 'diff' && previous
			? `Width is ${widthNote} in ${run.label}; colour is the change against ${previous.label}.` +
					scaleNote
			: `Width is ${widthNote}. Click a frame to zoom; the outlined frame matches the search.`
	);

	const rootLabel = (p: ProfileResponse) => `root · ${formatProfileValue(p.total, p.unit)} (100%)`;
	const sampleNs = (p: ProfileResponse) =>
		p.type === 'cpu' && p.sampleHz ? 1e9 / p.sampleHz : null;

	/** The sample types with a toggle; inuse_space has one only while the URL selects it. */
	const toggleTypes = $derived<ProfileType[]>(
		type === 'inuse_space'
			? ['cpu', 'alloc_space', 'alloc_objects', 'inuse_space', 'mutex']
			: ['cpu', 'alloc_space', 'alloc_objects', 'mutex']
	);
	const typeOptions = $derived(
		toggleTypes.map((t) => ({
			value: t,
			label: t,
			href: withParams(page.url, { type: t === defaultType ? null : t, zoom: null, src: null }),
			keep: true,
			disabled: types.includes(t) ? undefined : `This benchmark has no ${t} profile.`
		}))
	);
	const viewOptions = $derived([
		{ value: 'flame', label: 'Flame graph' },
		{ value: 'top', label: 'Top' },
		{ value: 'source', label: 'Source' },
		{
			value: 'diff',
			label: previous ? `Diff vs ${previous.label}` : 'Diff',
			disabled: diffDisabled
		}
	]);
</script>

<SectionHeading id="profile" title={heading} {note} />

{#if types.length === 0}
	<EmptyState title="No profile">This benchmark has no profile in {run.label}.</EmptyState>
{:else}
	<div class="controls">
		<ToggleGroup label="Sample type" value={type} options={typeOptions} />
		<span class="views">
			<ToggleGroup label="View" param="view" value={view} options={viewOptions} />
		</span>
		{#if view !== 'source'}
			<form
				class="search"
				role="search"
				onsubmit={nextMatch}
				onfocusin={() => (typing = true)}
				onfocusout={() => (typing = false)}
			>
				<FilterInput
					bind:value={query}
					label="Search functions"
					placeholder="Function or /regexp/"
					width={180}
					invalid={searchError !== null}
					oninput={(v) => setParams({ fn: v }, { replace: true })}
				/>
			</form>
			{#if searchError}
				<span class="small bad" title={searchError}>not a regexp</span>
			{:else if matched !== null}
				<span
					class="small muted"
					title="Share of the samples with a matching function on the stack"
				>
					matches {matched}
				</span>
			{/if}
		{/if}
		<div class="spacer"></div>
		<span class="small muted">{summary}</span>
		{#if view === 'flame' || view === 'diff'}
			<button
				type="button"
				class="btn"
				disabled={zoom === 0}
				title={zoom === 0 ? 'The graph shows the whole profile.' : 'Show the whole profile (Esc)'}
				onclick={() => setParams({ zoom: null })}
			>
				Reset zoom
			</button>
		{/if}
		<a class="btn" href={pprofUrl(run.ref, pkg, name, fileKind)} download>Download .pprof</a>
	</div>

	{#if main.state === 'error'}
		<ErrorState error={main.error} what="this profile" onretry={() => retries++} />
	{:else if view === 'diff' && diffLoad?.state === 'error'}
		<ErrorState error={diffLoad.error} what="the diff against {previous?.label}" />
	{:else if !shown || !shownTree}
		<div class="placeholder" aria-busy="true"></div>
	{:else if shown.total === 0}
		<EmptyState title="No samples">The {type} profile of this benchmark is empty.</EmptyState>
	{:else}
		<div class:stale={main.state === 'loading' || diffLoad?.state === 'loading'}>
			{#if view === 'flame' || view === 'diff'}
				<FlameGraph
					bind:this={flame}
					tree={shownTree}
					{zoom}
					unit={shown.unit}
					rootLabel={rootLabel(shown)}
					match={shownMatch}
					{selected}
					diff={view === 'diff' && previous
						? { head: run.label, base: previous.label, sampleNs: sampleNs(shown) }
						: null}
					note={legendNote}
					onzoom={(node, select) => zoomTo(shownTree, node, select)}
				/>
			{/if}

			{#if view === 'flame' && profile}
				<div class="pair">
					<div class="col">
						<div class="label">Top by flat time</div>
						<TopTable
							functions={profile.functions}
							unit={profile.unit}
							total={profile.total}
							limit={13}
							selected={srcParam}
							onselect={selectFunction}
						/>
					</div>
					<div class="col">
						{#if sourceFn}
							<SourceView
								run={run.ref}
								{pkg}
								{name}
								type={profile.type}
								fn={sourceFn}
								unit={profile.unit}
								total={profile.total}
							/>
						{/if}
					</div>
				</div>
			{:else if view === 'top' && profile}
				<div class="full">
					<TopTable
						functions={profile.functions}
						unit={profile.unit}
						total={profile.total}
						limit={100}
						filter={match}
						selected={srcParam}
						onselect={selectFunction}
					/>
				</div>
			{:else if view === 'source' && profile && sourceFn}
				<div class="full">
					<SourceView
						run={run.ref}
						{pkg}
						{name}
						type={profile.type}
						fn={sourceFn}
						unit={profile.unit}
						total={profile.total}
						height={760}
					/>
				</div>
			{:else if view === 'diff'}
				<div class="full">
					<div class="label">Top by change of flat time</div>
					<TopTable
						functions={shown.functions}
						unit={shown.unit}
						total={shown.total}
						limit={13}
						selected={srcParam}
						diff={{ sampleNs: sampleNs(shown) }}
						onselect={selectFunction}
					/>
				</div>
			{/if}
		</div>
	{/if}
{/if}

<style>
	.controls {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 0 16px 10px;
		flex-wrap: wrap;
	}
	.views,
	.search {
		margin-left: 8px;
		display: inline-flex;
	}
	.small {
		font-size: 12px;
	}
	.btn:disabled {
		color: #9aa0a6;
		cursor: default;
		background: none;
	}
	.placeholder {
		height: 180px;
		margin: 0 16px;
		background: #f8f9fa;
	}
	.stale {
		opacity: 0.6;
		transition: opacity 0.12s;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(520px, 100%), 1fr));
		gap: 24px;
		padding: 16px;
	}
	.col {
		min-width: 0;
	}
	.full {
		padding: 16px;
	}
	/*
	 * The tables below the graph change their rows with the sample type and
	 * view; the browser would scroll the page to keep one of their rows in
	 * place, by hundreds of pixels. The page stays where it is instead.
	 */
	.pair,
	.full {
		overflow-anchor: none;
	}
	.label {
		font-size: 12px;
		color: #5f6368;
		margin-bottom: 6px;
	}
</style>
