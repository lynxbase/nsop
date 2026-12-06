<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		ApiError,
		csvUrl,
		getRun,
		getRuns,
		logUrl,
		profilesZipUrl,
		rawUrl
	} from '#lib/api/client.ts';
	import type { RunDetail, RunSummary } from '#lib/api/types.ts';
	import type { Attachment } from 'svelte/attachments';
	import BenchTable from '#lib/release/BenchTable.svelte';
	import ColumnsMenu from '#lib/release/ColumnsMenu.svelte';
	import RunLog from '#lib/release/RunLog.svelte';
	import RunMeta from '#lib/release/RunMeta.svelte';
	import { hasResults, shortCommand, splitFlags } from '#lib/release/runs.ts';
	import {
		nameFilter,
		nextSort,
		optionalColumns,
		parseSort,
		shownPackages,
		sortParam,
		tabCounts,
		tabKeys,
		type ColumnKey,
		type SortKey
	} from '#lib/release/table.ts';
	import { pkgLabel } from '#lib/format.ts';
	import { compareUrl, param, releasesUrl, releaseUrl, setParams, withParams } from '#lib/url.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import FilterInput from '#lib/ui/FilterInput.svelte';
	import RunPicker from '#lib/ui/RunPicker.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import Select from '#lib/ui/Select.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';

	/** Log entries shown under the table; the Run log tab shows all. */
	const logTail = 5;

	const ref = $derived(page.params.ref ?? '');
	/** The machine the URL names; without it the ref names a run on the default machine first. */
	const onMachine = $derived(param.string(page.url, 'machine') || null);
	const key = $derived(`${ref} ${onMachine ?? ''}`);
	/** The repository the URL names; without it the server looks in every repository. */
	const repo = $derived(param.string(page.url, 'repo') || null);
	const several = $derived(page.data.repositories.length > 1);

	let loaded = $state<{ key: string; detail: RunDetail } | null>(null);
	let failed = $state<{ key: string; error: unknown } | null>(null);
	let runs = $state<RunSummary[]>([]);
	let attempt = $state(0);

	$effect(() => {
		const k = key;
		const at = { ref, repo, onMachine };
		void attempt;
		const ac = new AbortController();
		getRun(at, { signal: ac.signal }).then(
			(detail) => {
				loaded = { key: k, detail };
				failed = null;
			},
			(error) => {
				if (!ac.signal.aborted) failed = { key: k, error };
			}
		);
		return () => ac.abort();
	});

	const detail = $derived(loaded?.key === key ? loaded.detail : null);

	// The picker offers the runs of the page's repository.
	const pickerRepo = $derived(several ? (repo ?? detail?.run.repo ?? null) : null);
	$effect(() => {
		if (several && !pickerRepo) return;
		const ac = new AbortController();
		getRuns({ repo: pickerRepo ? [pickerRepo] : [] }, { signal: ac.signal }).then(
			(r) => (runs = r.runs),
			() => {}
		);
		return () => ac.abort();
	});

	// A link without repo in a store of several repositories gets the one the
	// run belongs to, so that the header, search and links name it.
	$effect(() => {
		if (several && !repo && detail) {
			setParams({ repo: detail.run.repo }, { replace: true });
		}
	});

	const error = $derived(failed?.key === key ? failed.error : null);
	const run = $derived(detail?.run ?? null);
	/** The picker offers the runs of the run's machine, which it is compared with. */
	const pickerRuns = $derived(run ? runs.filter((r) => r.machineKey === run.machineKey) : runs);
	/** The revision's run on each machine, shown when the repository's runs are on several. */
	const machineOptions = $derived(
		detail && run && detail.repo.machines.length > 1
			? detail.machines.map((m) => ({
					value: m.machine.key,
					label: m.machine.label,
					href: releaseUrl(
						{ ref: run.version ?? run.shortCommit, repo: run.repo },
						{ machine: m.machine.key }
					)
				}))
			: []
	);
	const otherMachine = $derived(
		detail?.machines.find((m) => m.machine.key !== run?.machineKey) ?? null
	);
	const kind = $derived(run?.kind ?? runs.find((r) => r.ref === ref)?.kind ?? 'release');
	const kindLabel = $derived({ release: 'Release', nightly: 'Nightly', commit: 'Commit' }[kind]);
	const withResults = $derived(run !== null && hasResults(run));

	// --- view state from the URL ------------------------------------------------

	const tab = $derived(param.oneOf(page.url, 'tab', tabKeys, 'all'));
	const pkg = $derived(param.string(page.url, 'pkg'));
	const hidden = $derived(param.list(page.url, 'cols'));
	const closed = $derived(new Set(param.list(page.url, 'closed')));
	const sort = $derived(parseSort(param.string(page.url, 'sort')));

	// The field is the source of the filter while typing; the URL follows with
	// replace-state and is read back only when the page is reached another way.
	let q = $state(param.string(page.url, 'q'));
	afterNavigate(({ type }) => {
		if (type !== 'goto') q = param.string(page.url, 'q');
	});
	const filter = $derived(nameFilter(q));

	// --- table ---------------------------------------------------------------------

	const packages = $derived(detail?.packages ?? []);
	const columns = $derived(
		optionalColumns.filter((c) => c.key !== 'custom' || (detail?.customUnits.length ?? 0) > 0)
	);
	const visible = $derived(
		new Set<ColumnKey>(columns.filter((c) => !hidden.includes(c.key)).map((c) => c.key))
	);
	const counts = $derived(tabCounts(packages, pkg, filter.re));
	const shown = $derived(
		shownPackages(packages, { tab: tab === 'log' ? 'all' : tab, pkg, re: filter.re, sort })
	);
	const openShown = $derived(shown.filter((p) => !closed.has(p.group.pkg)));
	const totalBenchmarks = $derived(packages.reduce((n, p) => n + p.benchmarks.length, 0));
	const shownBenchmarks = $derived(openShown.reduce((n, p) => n + p.rows.length, 0));

	const previous = $derived(detail?.previous ?? null);
	const compareHref = $derived(
		compareUrl({ repo: run?.repo ?? repo, base: previous?.ref, head: run?.ref ?? ref })
	);
	const releasesHref = $derived(
		releasesUrl({
			repo: several && run ? [run.repo] : undefined,
			machine: detail && detail.repo.machines.length > 1 ? detail.run.machineKey : undefined
		})
	);

	function toggle(p: string) {
		const next = new Set(closed);
		if (next.has(p)) next.delete(p);
		else next.add(p);
		setParams({ closed: [...next] }, { replace: true });
	}

	function sortBy(key: SortKey) {
		setParams({ sort: sortParam(nextSort(sort, key)) });
	}

	function pickRun(r: string) {
		goto(releaseUrl({ ref: r }) + page.url.search);
	}

	/** Ties the filter field inside the wrapper to the element with the given id. */
	function describeFilter(id: string | null): Attachment<HTMLElement> {
		return (wrapper) => {
			const input = wrapper.querySelector('input');
			if (id) input?.setAttribute('aria-describedby', id);
			else input?.removeAttribute('aria-describedby');
		};
	}

	const pkgItems = $derived(['', ...packages.map((p) => p.pkg)]);
	const log = $derived(detail?.log ?? []);
</script>

<svelte:head><title>{run?.label ?? ref} · nsop</title></svelte:head>

{#snippet logSection(full: boolean)}
	<SectionHeading title="Run log" id="runlog">
		{#snippet actions()}
			{#if !full && log.length > logTail}
				<a class="btn" href={withParams(page.url, { tab: 'log' })}>
					Full log ({log.length} entries)
				</a>
			{/if}
			{#if log.length > 0}<a class="btn" href={logUrl(run ?? { ref, repo })} download>
					Download log
				</a>{/if}
		{/snippet}
	</SectionHeading>
	{#if log.length === 0}
		<div class="foot">
			{run?.status === 'queued' ? 'The run has not started yet.' : 'The run has written no log.'}
		</div>
	{:else}
		<RunLog entries={full ? log : log.slice(-logTail)} />
	{/if}
{/snippet}

<TitleRow
	kind={kindLabel}
	title="Micro benchmarks"
	suffix={run ? splitFlags(shortCommand(run.command)) : undefined}
	suffixMono
	suffixTitle={run?.command}
>
	{#snippet picker()}
		<RunPicker
			size="title"
			runs={pickerRuns}
			value={run?.ref ?? ref}
			onselect={(r) => pickRun(r)}
		/>
	{/snippet}
	{#snippet actions()}
		<a class="btn" href={releasesHref}>All releases</a>
		{#if error}
			<button type="button" class="btn" disabled title="There is no run to compare">
				Compare versions
			</button>
		{:else}
			<a class="btn" href={compareHref}>Compare versions</a>
		{/if}
		{#if run && run.status !== 'queued' && run.status !== 'running'}
			<a class="btn" href={rawUrl(run)} download>Download raw output</a>
		{:else}
			<button type="button" class="btn" disabled title="The run has no output yet">
				Download raw output
			</button>
		{/if}
		{#if run && withResults}
			<a class="btn" href={profilesZipUrl(run)} download>Download profiles</a>
		{:else}
			<button type="button" class="btn" disabled title="The run has no profiles">
				Download profiles
			</button>
		{/if}
	{/snippet}
</TitleRow>

{#if error}
	<ErrorState
		{error}
		what="the run {ref}"
		onretry={error instanceof ApiError && error.status === 404 ? undefined : () => attempt++}
	/>
	<div class="foot">
		Pick another run above or go back to <a href={releasesHref}>all releases</a>.
	</div>
{:else if !detail || !run}
	<div class="blocks pending"></div>
{:else}
	{#if machineOptions.length > 0}
		<div class="toolbar">
			<span class="lbl">Machine</span>
			<ToggleGroup wrap label="Machine" value={run.machineKey} options={machineOptions} />
			<span class="note">
				{#if otherMachine}
					{run.label} ran on {detail.machines.length} machines; each is compared only with runs on its
					own.
					<a
						href={compareUrl({
							repo: run.repo,
							base: otherMachine.run.ref,
							head: run.ref
						})}
					>
						Compare with {otherMachine.machine.label}
					</a>
				{:else}
					{run.label} ran only on this machine of the {detail.repo.machines.length} with runs.
				{/if}
			</span>
		</div>
	{/if}
	<RunMeta {detail} />
	{#if !withResults}
		{@render logSection(true)}
	{:else}
		<Tabs
			active={tab}
			tabs={[
				{ key: 'all', label: 'All benchmarks', count: counts.all },
				{ key: 'changed', label: 'Changed', count: counts.changed },
				{ key: 'faster', label: 'Faster', count: counts.faster },
				{ key: 'slower', label: 'Slower', count: counts.slower },
				{ key: 'log', label: 'Run log' }
			]}
		/>
		{#if tab === 'log'}
			{@render logSection(true)}
		{:else}
			<div class="toolbar">
				<Select
					items={pkgItems}
					key={(p) => p}
					value={pkg}
					onselect={(p) => setParams({ pkg: p })}
					label="Package"
					width={320}
				>
					{#snippet button()}{pkg ? pkgLabel(pkg) : 'All packages'}{/snippet}
					{#snippet row(p)}<span class:m={p !== ''}>
							{p ? pkgLabel(p) : 'All packages'}
						</span>{/snippet}
				</Select>
				<span class="field" {@attach describeFilter(filter.error ? 'filter-error' : null)}>
					<FilterInput
						value={q}
						placeholder="Filter this table (regexp)"
						label="Filter benchmarks on this page"
						invalid={filter.error !== null}
						oninput={(v) => {
							q = v;
							setParams({ q: v }, { replace: true });
						}}
					/>
				</span>
				<!-- The error takes the note's place, so the toolbar does not grow a line while typing. -->
				{#if filter.error}
					<span class="note err" id="filter-error">Not a valid regexp: {filter.error}</span>
				{:else}
					<span class="note">
						{#if previous}
							Δ column: against the previous {previous.kind === 'release' ? 'release' : 'run'},
							{previous.label}.
						{:else}
							Δ column: there is no previous run to compare with.
						{/if}
						Any two versions: <a href={compareHref}>Compare</a>.
					</span>
				{/if}
				<div class="spacer"></div>
				<ColumnsMenu
					{columns}
					{hidden}
					onchange={(h) => setParams({ cols: h }, { replace: true })}
				/>
				<!-- The file is the run's table: the tab, package and name filters do not apply. -->
				<a
					class="btn"
					href={csvUrl(run)}
					download
					title="All {totalBenchmarks} benchmarks of this run, without the filters"
				>
					Download CSV
				</a>
				<button
					type="button"
					class="btn"
					onclick={() => setParams({ closed: null }, { replace: true })}
				>
					Expand all
				</button>
				<button
					type="button"
					class="btn"
					onclick={() => setParams({ closed: packages.map((p) => p.pkg) }, { replace: true })}
				>
					Collapse all
				</button>
			</div>
			{#if shown.length === 0}
				<EmptyState
					title={pkg || q
						? 'No benchmarks match'
						: `No ${tab === 'all' ? '' : tab + ' '}benchmarks`}
				>
					{#if pkg && !packages.some((p) => p.pkg === pkg)}
						This run has no package {pkgLabel(pkg)}.
					{:else if pkg || q}
						Nothing on this tab matches the package and name filters.
					{:else if tab === 'all'}
						This run has no benchmark results.
					{:else if !previous}
						There is no previous run to compare with.
					{:else if tab === 'changed'}
						No benchmark changed against {previous.label}.
					{:else}
						No benchmark is {tab} than in {previous.label}.
					{/if}
					<a href={withParams(page.url, { pkg: null, q: null, tab: null })}>Show all benchmarks</a>.
				</EmptyState>
			{:else}
				<BenchTable
					{run}
					samples={detail.run.count}
					packages={shown}
					historyRuns={detail.historyRuns}
					previousLabel={previous?.label ?? null}
					{visible}
					{closed}
					{sort}
					onsort={sortBy}
					ontoggle={toggle}
					pkgHref={(p) => withParams(page.url, { pkg: p })}
				/>
			{/if}
			<div class="foot">
				Showing {shownBenchmarks} of {totalBenchmarks} benchmarks in {openShown.length} of
				{packages.length} packages. Values are the median of {run.count === 1
					? '1 run'
					: `${run.count} runs`}; ± is the 95% confidence interval. Click a benchmark for its
				history and CPU profile.
			</div>
			{@render logSection(false)}
		{/if}
	{/if}
{/if}
<div style="height: 32px"></div>

<style>
	.lbl {
		font-size: 12px;
		color: #5f6368;
	}
	.note {
		font-size: 12px;
		color: #5f6368;
	}
	.note.err {
		color: #b3261e;
	}
	/* FilterInput has no aria-describedby of its own; the wrapper sets it on
	   the input and stays out of the toolbar's layout. */
	.field {
		display: contents;
	}
	.pending {
		min-height: 104px;
	}
	button.btn:disabled {
		color: #9aa0a6;
		cursor: default;
		background: none;
		transform: none;
	}
</style>
