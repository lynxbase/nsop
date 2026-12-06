<script lang="ts">
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { tick } from 'svelte';
	import {
		ApiError,
		benchstatUrl,
		compareCsvUrl,
		getCompare,
		getRun,
		getRuns
	} from '#lib/api/client.ts';
	import type { CompareResponse, RunRef, RunsResponse, SampleStat } from '#lib/api/types.ts';
	import {
		compareView,
		defaultPair,
		directionWords,
		displayName,
		hasResults,
		sampleCount,
		scaledPair,
		shows,
		splitOnly,
		type PackageView,
		type TopRow
	} from '#lib/compare/compare.ts';
	import GeomeanBars from '#lib/compare/GeomeanBars.svelte';
	import SampleStrip from '#lib/compare/SampleStrip.svelte';
	import { formatDelta, formatInterval, pkgLabel } from '#lib/format.ts';
	import { track } from '#lib/loading.svelte.ts';
	import { environmentName } from '#lib/release/machine.ts';
	import {
		benchmarkUrl,
		canonicalAddress,
		compareUrl,
		param,
		releasesUrl,
		setParams,
		withParams
	} from '#lib/url.ts';
	import Chevron from '#lib/ui/Chevron.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import CopyButton from '#lib/ui/CopyButton.svelte';
	import DeltaChip from '#lib/ui/DeltaChip.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import GroupRow from '#lib/ui/GroupRow.svelte';
	import RunPicker from '#lib/ui/RunPicker.svelte';
	import Select from '#lib/ui/Select.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';

	/** The repository of both runs; the server looks in every repository without it. */
	const repo = $derived(param.string(page.url, 'repo') || null);
	const several = $derived(page.data.repositories.length > 1);
	const baseParam = $derived(param.string(page.url, 'base'));
	const headParam = $derived(param.string(page.url, 'head'));
	const metric = $derived(param.string(page.url, 'metric', 'sec/op'));
	const show = $derived(param.oneOf(page.url, 'show', shows, 'changed'));

	// --- runs for the pickers and the default pair -------------------------------

	// The pickers offer the runs of the URL's repository. In a store of several
	// repositories without one, the list of every repository picks it (below).
	const runsRepo = $derived(several ? repo : null);
	let fetched = $state<{ repo: string | null; runs: RunsResponse } | null>(null);
	let runsError = $state<unknown>(null);
	const runs = $derived(fetched?.repo === runsRepo ? fetched.runs : null);

	$effect(() => {
		const r = runsRepo;
		const ac = new AbortController();
		getRuns({ repo: r ? [r] : [] }, { signal: ac.signal }).then(
			(runs) => (fetched = { repo: r, runs }),
			(e) => {
				if (!ac.signal.aborted) runsError = e;
			}
		);
		return () => ac.abort();
	});

	const pickerRuns = $derived(runs?.runs.filter(hasResults) ?? []);

	// Without base or head the URL is completed and replaced: head is the
	// newest release, base the run before head. A head without a run before
	// it keeps base empty.
	let defaultsError = $state<unknown>(null);
	let noRelease = $state(false);
	let oldest = $state<{ head: string; label: string } | null>(null);
	const oldestLabel = $derived(
		oldest && !baseParam && oldest.head === headParam ? oldest.label : null
	);

	$effect(() => {
		if ((baseParam && headParam) || !runs) return;
		const list = runs.runs;
		const pair = defaultPair(list, baseParam, headParam);
		let cancelled = false;
		(async () => {
			if (several && !repo) {
				// The repository of the run the URL names, else of the newest release with results.
				const named = headParam || baseParam;
				const slug = named
					? (await getRun({ ref: named })).run.repo
					: list.find((r) => r.kind === 'release' && hasResults(r))?.repo;
				if (cancelled) return;
				if (slug) await setParams({ repo: slug }, { replace: true });
				else noRelease = true;
				return;
			}
			if (!pair.head) {
				noRelease = true;
				return;
			}
			let base = pair.base;
			if (!base) {
				const detail = await getRun({ ref: pair.head, repo });
				if (cancelled) return;
				if (!detail.previous) {
					oldest = { head: pair.head, label: detail.run.label };
					if (headParam !== pair.head) {
						await goto(withParams(page.url, { head: pair.head }), { replace: true, reset: false });
					}
					return;
				}
				base = detail.previous.address;
			}
			await goto(withParams(page.url, { base, head: pair.head }), { replace: true, reset: false });
		})().catch((e) => {
			if (!cancelled) defaultsError = e;
		});
		return () => (cancelled = true);
	});

	// --- the comparison ----------------------------------------------------------

	const key = $derived(
		baseParam && headParam ? `${repo ?? ''}\n${baseParam}\n${headParam}\n${metric}` : null
	);
	let loaded = $state<{ key: string; data: CompareResponse } | null>(null);
	let failure = $state<{ key: string; error: unknown } | null>(null);
	let attempt = $state(0);
	// Try again skips the client's cache for the failed comparison only.
	let retryKey: string | null = null;

	$effect(() => {
		if (!key) return;
		const k = key;
		void attempt;
		const fresh = retryKey === k;
		retryKey = null;
		const ac = new AbortController();
		const m = metric;
		getCompare(
			{ repo, base: baseParam, head: headParam, metric: m },
			{ signal: ac.signal, fresh }
		).then(
			(data) => (loaded = { key: k, data }),
			(error) => {
				if (ac.signal.aborted) return;
				// A metric the runs do not have falls back to sec/op, as an unknown show does.
				if (
					m !== 'sec/op' &&
					error instanceof ApiError &&
					error.status === 400 &&
					error.message.includes('metric')
				) {
					void setParams({ metric: null }, { replace: true });
					return;
				}
				failure = { key: k, error };
			}
		);
		return () => ac.abort();
	});

	// The previous comparison stays on screen until the next one arrives.
	const data = $derived(loaded?.data ?? null);
	const current = $derived(loaded !== null && loaded.key === key);
	const error = $derived(
		failure !== null && failure.key === key && !current ? failure.error : null
	);

	const view = $derived(data ? compareView(data, show) : null);
	const words = $derived(
		data ? directionWords(data.metric, data.higherIsBetter) : { better: 'faster', worse: 'slower' }
	);
	const baseRef = $derived(current && data ? data.base.address : baseParam);
	const headRef = $derived(current && data ? data.head.address : headParam);
	const sameRun = $derived(data !== null && data.base.id === data.head.id);
	/**
	 * Base and head ran in two environments: their differences are the
	 * machines', so no change is coloured as better or worse.
	 */
	const twoMachines = $derived(
		data !== null && data.base.environmentId !== data.head.environmentId
	);
	/** A run's name in the title, with its machine when the two differ. */
	const named = (r: RunRef) =>
		twoMachines
			? `${r.label} on ${environmentName(page.data.repositories, r.environmentId)}`
			: r.label;

	// A link whose base or head lacks its run's environment gets it, and one
	// without repo in a store of several repositories the one of its runs.
	$effect(() => {
		if (!current || !data) return;
		const base = canonicalAddress(baseParam, data.base);
		const head = canonicalAddress(headParam, data.head);
		if (!base && !head && (repo || !several)) return;
		void setParams(
			{
				base: base ?? baseParam,
				head: head ?? headParam,
				repo: several && !repo ? data.head.repo : repo
			},
			{ replace: true }
		);
	});

	// --- metric tabs ---------------------------------------------------------------

	const standardMetrics = ['sec/op', 'B/op', 'allocs/op', 'B/s'];

	const metricTabs = $derived.by(() => {
		const metrics = data?.metrics ?? standardMetrics;
		const tabs: {
			key: string;
			label: string;
			count?: string | null;
			menu?: { key: string; label: string }[];
		}[] = standardMetrics.filter((m) => metrics.includes(m)).map((m) => ({ key: m, label: m }));
		const custom = metrics.filter((m) => !standardMetrics.includes(m));
		if (custom.length === 1) {
			tabs.push({ key: custom[0], label: 'Custom metrics', count: custom[0] });
		} else if (custom.length > 1) {
			tabs.push({
				key: 'custom',
				label: 'Custom metrics',
				count: custom.includes(metric) ? metric : null,
				menu: custom.map((m) => ({ key: m, label: m }))
			});
		}
		return tabs;
	});

	// --- pickers ---------------------------------------------------------------------

	// A picker error belongs to the attempt that made it: any navigation, Back
	// included, removes it, and an answer that arrives after one is dropped.
	let pickError = $state<{ side: 'base' | 'head'; message: string } | null>(null);
	let navigations = 0;
	afterNavigate(() => {
		navigations++;
		pickError = null;
	});

	async function pick(side: 'base' | 'head', ref: string, run: RunRef | null) {
		pickError = null;
		if (run) return setParams({ [side]: run.address });
		const at = navigations;
		const fail = (message: string) => {
			if (navigations === at) pickError = { side, message };
		};
		try {
			const detail = await getRun({ ref, repo });
			if (detail.run.benchmarks === 0 || !['ok', 'partial'].includes(detail.run.status)) {
				fail(`${detail.run.label} has no results (${detail.run.status})`);
				return;
			}
			await setParams({ [side]: detail.run.address });
		} catch (e) {
			fail(
				e instanceof ApiError && e.status === 404
					? `No run matches ${ref}`
					: e instanceof Error
						? e.message
						: String(e)
			);
		}
	}

	function partialNote(address: string): string | null {
		const r = pickerRuns.find((r) => r.address === address);
		return r && r.status === 'partial'
			? `partial: ${r.benchmarks} of ${r.benchmarksExpected}`
			: null;
	}

	// --- benchstat text ---------------------------------------------------------------

	const benchstatTexts = new Map<string, Promise<string>>();

	function benchstatText(): Promise<string> {
		const url = benchstatUrl({ repo, base: baseRef, head: headRef });
		let text = benchstatTexts.get(url);
		if (!text) {
			text = track(
				fetch(url).then((r) => {
					if (!r.ok) throw new Error(`benchstat text: HTTP ${r.status}`);
					return r.text();
				})
			);
			text.catch(() => benchstatTexts.delete(url));
			benchstatTexts.set(url, text);
		}
		return text;
	}

	// --- table groups ------------------------------------------------------------------

	// Groups the reader opened or closed, for this comparison and toggle only.
	let toggled = $state<{ tag: string; open: Record<string, boolean> }>({ tag: '', open: {} });
	const tag = $derived(`${key}\n${show}`);
	const openOverrides = $derived(toggled.tag === tag ? toggled.open : {});

	function isOpen(p: PackageView): boolean {
		return openOverrides[p.pkg] ?? p.shown.length > 0;
	}

	function setOpen(pkg: string, open: boolean) {
		toggled = { tag, open: { ...openOverrides, [pkg]: open } };
	}

	async function goToPackage(p: PackageView) {
		if (!isOpen(p)) setOpen(p.pkg, true);
		await tick();
		document.getElementById(groupId(p.pkg))?.scrollIntoView({ block: 'start' });
	}

	const groupId = (pkg: string) => 'pkg-' + pkg;

	function plural(n: number, one: string, many = one + 's'): string {
		return `${n} ${n === 1 ? one : many}`;
	}

	function groupSummary(p: PackageView): string {
		const geomean = 'geomean ' + (p.geomeanPct === null ? 'n/a' : formatDelta(p.geomeanPct));
		const changed = p.better + p.worse;
		const hidden = p.rows.length - p.shown.length;
		const parts: string[] = [];
		if (p.shown.length === 0) {
			const none = show === 'changed' ? 'changed' : show === 'faster' ? words.better : words.worse;
			parts.push(`${plural(p.rows.length, 'benchmark')}, none ${none}`);
		} else if (show === 'all') {
			parts.push(plural(p.rows.length, 'benchmark'), `${changed} changed`);
		} else {
			const n = show === 'changed' ? changed : show === 'faster' ? p.better : p.worse;
			const what = show === 'changed' ? 'changed' : show === 'faster' ? words.better : words.worse;
			parts.push(`${n} ${what}`);
			if (hidden > 0) parts.push(`${hidden} ${show === 'changed' ? 'unchanged ' : ''}hidden`);
		}
		parts.push(geomean);
		return '· ' + parts.join(' · ');
	}

	const capital = (s: string) => s[0].toUpperCase() + s.slice(1);

	function geomeanTone(pct: number, higherIsBetter: boolean): 'good' | 'bad' | 'neutral' {
		if (twoMachines || Math.abs(pct) < 0.05) return 'neutral';
		return pct > 0 === higherIsBetter ? 'good' : 'bad';
	}

	const listedCommits = $derived(data?.commits?.filter((c) => c.type !== 'other') ?? []);
	const otherCommits = $derived(data?.commits?.filter((c) => c.type === 'other') ?? []);
	let othersOpen = $state(false);
</script>

<svelte:head>
	<title>
		{baseRef && headRef ? `Compare ${baseRef} and ${headRef}` : 'Compare'} · nsop
	</title>
</svelte:head>

{#snippet ci(s: SampleStat)}
	{@const c = formatInterval(s.ciPct, s.values.length)}
	<td class="muted" title={c.title}>{c.text}</td>
{/snippet}

{#snippet topList(title: string, rows: TopRow[], d: CompareResponse)}
	<div>
		<div class="toph">{title}</div>
		{#each rows as t (t.pkg + ' ' + t.row.name)}
			{@const [b, h] = scaledPair(t.row.base.median, t.row.head.median, d.metric)}
			<div class="top">
				<a
					class="m tname"
					href={benchmarkUrl(d.head, t.pkg, t.row.name)}
					title="{pkgLabel(t.pkg)} {t.row.name}"
				>
					{t.row.name.replace(/^Benchmark/, '')}
				</a>
				<span class="m muted">{b} → {h}</span>
				<DeltaChip delta={t.row.delta} higherIsBetter={d.higherIsBetter} neutral={twoMachines} />
			</div>
		{:else}
			<div class="top muted">None</div>
		{/each}
	</div>
{/snippet}

<TitleRow
	kind="Compare"
	subject={current && data
		? `${named(data.base)} → ${named(data.head)}`
		: baseParam && headParam
			? `${baseParam} → ${headParam}`
			: undefined}
	title="Micro benchmarks, benchstat"
>
	{#snippet actions()}
		{#if baseRef && headRef}
			<a class="btn" href={withParams(page.url, { base: headRef, head: baseRef })}>Swap versions</a>
		{:else}
			<button type="button" class="btn" disabled title="Pick base and head first">
				Swap versions
			</button>
		{/if}
		<CopyButton>Copy link</CopyButton>
	{/snippet}
</TitleRow>
<Tabs label="Metric" param="metric" active={metric} tabs={metricTabs} />

<div class="toolbar">
	{#if several}
		<span class="lbl">Repository</span>
		<Select
			items={page.data.repositories}
			key={(r) => r.slug}
			value={repo}
			onselect={(r) => setParams({ repo: r.slug, base: null, head: null })}
			label="Repository"
			width={320}
		>
			{#snippet button()}<span class:m={repo}>{repo ?? 'Choose a repository'}</span>{/snippet}
			{#snippet row(r)}<span class="m">{r.slug}</span>{/snippet}
		</Select>
	{/if}
	<span class="lbl">Base</span>
	<RunPicker
		label="Base"
		runs={pickerRuns}
		value={baseRef}
		placeholder="Choose a run"
		other={headRef ? { address: headRef, label: 'head' } : null}
		anyCommit
		onselect={(ref, run) => pick('base', ref, run)}
	/>
	{#if partialNote(baseRef)}<Chip status="partial">{partialNote(baseRef)}</Chip>{/if}
	{#if pickError?.side === 'base'}<span class="pickerr" role="alert">{pickError.message}</span>{/if}
	<span aria-hidden="true" class="muted">→</span>
	<span class="lbl">Head</span>
	<RunPicker
		label="Head"
		runs={pickerRuns}
		value={headRef}
		placeholder="Choose a run"
		other={baseRef ? { address: baseRef, label: 'base' } : null}
		anyCommit
		onselect={(ref, run) => pick('head', ref, run)}
	/>
	{#if partialNote(headRef)}<Chip status="partial">{partialNote(headRef)}</Chip>{/if}
	{#if pickError?.side === 'head'}<span class="pickerr" role="alert">{pickError.message}</span>{/if}
	<!-- A run compared with itself keeps only the pickers: there is nothing to show, copy or download. -->
	{#if data && current && !sameRun}
		<span class="m range">
			{data.range}{#if data.commits !== null}{' · '}<a href="#commits">
					{plural(data.commits.length, 'commit')}
				</a>{/if}
		</span>
	{/if}
	{#if view && !oldestLabel && !sameRun}
		<span class="gap"></span>
		<ToggleGroup
			label="Show"
			param="show"
			defaultValue="changed"
			value={show}
			options={[
				{ value: 'all', label: 'All', count: view.counts.all },
				{ value: 'changed', label: 'Changed', count: view.counts.changed },
				{ value: 'faster', label: capital(words.better), count: view.counts.faster },
				{ value: 'slower', label: capital(words.worse), count: view.counts.slower }
			]}
		/>
	{/if}
	<div class="spacer"></div>
	{#if data && !oldestLabel && !sameRun}
		<span class="alpha">alpha {data.alpha} · Mann-Whitney U</span>
		<CopyButton text={benchstatText}>Copy benchstat text</CopyButton>
		<a
			class="btn"
			href={compareCsvUrl({ repo, base: baseRef, head: headRef, metric: data.metric })}
			download
		>
			Download CSV
		</a>
	{/if}
</div>

{#if error}
	<!-- An unknown run or one without results does not come back on Try again. -->
	{#if error instanceof ApiError && (error.status === 404 || error.status === 400)}
		<ErrorState {error} what="this comparison" />
		<p class="foot back">
			{#if pickerRuns.some((r) => r.address === headParam || r.ref === headParam || r.id === headParam)}
				<a href={withParams(page.url, { base: null })}>Compare with the previous run</a>
			{:else}
				<a href={compareUrl({ repo })}>Compare the newest release with the one before it</a>
			{/if}
		</p>
	{:else}
		<ErrorState
			{error}
			what="this comparison"
			onretry={() => {
				retryKey = key;
				failure = null;
				attempt++;
			}}
		/>
	{/if}
{:else if runsError && !key}
	<ErrorState error={runsError} what="the list of runs" />
{:else if defaultsError}
	<ErrorState error={defaultsError} what="the run to compare with" />
	<p class="foot back">
		<a href={releasesUrl({ repo: repo ? [repo] : undefined })}>
			Pick runs from the list of releases
		</a>
	</p>
{:else if noRelease && !key}
	<EmptyState title={repo ? `No release of ${repo} has results yet` : 'No release has results yet'}>
		Compare needs two runs with results.{#if several}{' '}Choose another repository above, or pick{:else}
			Pick{/if} any run from the
		<a href={releasesUrl({ repo: repo ? [repo] : undefined })}>list of runs</a>.
	</EmptyState>
{:else if oldestLabel}
	<EmptyState title="{oldestLabel} is the oldest run">Choose a base to compare it with.</EmptyState>
{:else if !data || !view}
	<div class="placeholder" aria-busy="true"></div>
{:else if sameRun}
	{@const before = runs?.runs.find((r) => r.id === data.head.id)?.previous ?? null}
	<EmptyState title="Comparing {data.head.label} with itself">
		Base and head are the same run. Pick another run as base or head{#if before}, or
			<a href={compareUrl({ repo: data.head.repo, base: before.address, head: data.head.address })}>
				compare {data.head.label} with the run before it
			</a>{/if}.
	</EmptyState>
{:else if data.summary.benchmarks === 0}
	<EmptyState title="No benchmark in common">
		{data.base.label} and {data.head.label} have no {data.metric} result for the same benchmark, so there
		is nothing to compare. The lists below show what each run has.
	</EmptyState>
{:else}
	{@const d = data}
	{#if twoMachines}
		<p class="foot">Two machines: no change is coloured as better or worse.</p>
	{/if}
	<div class="summary">
		<GeomeanBars
			metric={d.metric}
			higherIsBetter={d.higherIsBetter}
			{words}
			packages={view.packages.map((p) => ({
				pkg: p.pkg,
				geomeanPct: p.geomeanPct,
				changed: !twoMachines && p.better + p.worse > 0
			}))}
			onpick={(pkg) => goToPackage(view.packages.find((p) => p.pkg === pkg)!)}
		/>
		<div>
			{#if d.geomean}
				<div class="headline">
					<span class="m big {geomeanTone(d.geomean.pct, d.higherIsBetter)}">
						{formatDelta(d.geomean.pct, '−')}
					</span>
					<span class="muted">
						geomean {d.metric} over {plural(view.counts.all, 'benchmark')} · {view.counts.faster}
						{words.better} · {view.counts.slower}
						{words.worse} · {view.counts.all - view.counts.changed} within noise
					</span>
				</div>
			{/if}
			<div class="tops">
				{@render topList(`${capital(words.worse)}: ${view.counts.slower}`, view.worst, d)}
				{@render topList(`${capital(words.better)}: ${view.counts.faster}`, view.best, d)}
			</div>
		</div>
	</div>

	<div class="tbox">
		<table class="t">
			<thead>
				<tr>
					<th class="l" style="width: 30%">Benchmark</th>
					<th>{named(d.base)}<br /><span class="unit">{d.metric}</span></th>
					<th>±</th>
					<th>{named(d.head)}<br /><span class="unit">{d.metric}</span></th>
					<th>±</th>
					<th>vs base</th>
					<th>p</th>
					<th>n</th>
					<th class="l">Samples <span class="unit">(○ base · ● head)</span></th>
					<th class="l">Links</th>
				</tr>
			</thead>
			<tbody>
				{#each view.packages as p (p.pkg)}
					{@const open = isOpen(p)}
					{@const label = pkgLabel(p.pkg)}
					<GroupRow colspan={10} {open} name={label} ontoggle={() => setOpen(p.pkg, !open)}>
						<span id={groupId(p.pkg)} class="gname">
							{#if open && d.repo.url}
								<a
									class="m pkg"
									href="{d.repo.url}/tree/{d.head.commit}{p.pkg === '.' ? '' : '/' + p.pkg}"
								>
									{label}
								</a>
							{:else}
								<span class="m pkg">{label}</span>
							{/if}
							<span class="muted">{groupSummary(p)}</span>
						</span>
					</GroupRow>
					{#if open}
						{#each p.shown.length > 0 ? p.shown : p.rows as r (r.row.name)}
							{@const row = r.row}
							{@const name = displayName(row.name)}
							{@const [b, h] = scaledPair(row.base.median, row.head.median, d.metric)}
							<tr>
								<td class="l">
									<a href={benchmarkUrl(d.head, p.pkg, row.name)}>
										{name.parent}<span class="muted">{name.sub}</span>
									</a>
								</td>
								<td>{b}</td>
								{@render ci(row.base)}
								<td
									class:better={!twoMachines && r.verdict === 'better'}
									class:worse={!twoMachines && r.verdict === 'worse'}
								>
									{h}
								</td>
								{@render ci(row.head)}
								<td>
									<DeltaChip
										delta={row.delta}
										higherIsBetter={d.higherIsBetter}
										neutral={twoMachines}
									/>
								</td>
								<td class="muted">{row.p.toFixed(3)}</td>
								<td class="muted">{sampleCount(row)}</td>
								<td class="l"><SampleStrip base={row.base.values} head={row.head.values} /></td>
								<td class="l links">
									{#if row.test?.url}<a href={row.test.url}>
											test
										</a>{/if}{#if row.test?.url && row.profiles.length > 0}{' · '}{/if}{#if row.profiles.length > 0}<a
											href={benchmarkUrl(d.head, p.pkg, row.name, {
												tab: 'profile',
												view: 'diff',
												base: d.base.address
											})}
										>
											profile diff
										</a>{/if}
								</td>
							</tr>
						{/each}
					{/if}
				{/each}
				{#if d.geomean}
					{@const [b, h] = scaledPair(d.geomean.base, d.geomean.head, d.metric)}
					<tr class="g">
						<td class="l total">geomean, all {d.summary.benchmarks}</td>
						<td class="m">{b}</td>
						<td></td>
						<td class="m">{h}</td>
						<td></td>
						<td>
							<Chip tone={geomeanTone(d.geomean.pct, d.higherIsBetter)}>
								{formatDelta(d.geomean.pct)}
							</Chip>
						</td>
						<td colspan="4"></td>
					</tr>
				{/if}
			</tbody>
		</table>
	</div>
	<div class="foot">
		{#if twoMachines}
			~ means no significant difference at p &lt; {d.alpha}.
		{:else}
			~ means no significant difference at p &lt; {d.alpha}. Highlighted cells: red, {words.worse} than
			base; green, {words.better} than base.
		{/if}
	</div>
{/if}

{#if data && current && !error && !sameRun}
	{@const d = data}
	{#each [{ refs: d.onlyBase, run: d.base }, { refs: d.onlyHead, run: d.head }] as only, i (i)}
		{#if only.refs.length > 0}
			<details class="only">
				<summary>
					Only in {only.run.label}: {plural(only.refs.length, 'benchmark')}
				</summary>
				<ul>
					{#each only.refs as entry (entry)}
						{@const b = splitOnly(entry)}
						<li>
							<a class="m" href={benchmarkUrl(only.run, b.pkg, b.name)}>
								<span class="muted">{pkgLabel(b.pkg)}</span>
								{b.name.replace(/^Benchmark/, '')}
							</a>
						</li>
					{/each}
				</ul>
			</details>
		{/if}
	{/each}

	<div id="commits" class="chead">
		<h2>
			Commits in {d.base.version ?? d.base.shortCommit}..{d.head.version ?? d.head.shortCommit}
		</h2>
		{#if d.rangeUrl}<a href={d.rangeUrl}>Compare on GitHub</a>{/if}
	</div>
	{#if d.commits === null}
		<div class="foot nocommits">
			The commits between these runs are not known from stored history: {d.head.label} does not descend
			from {d.base.label} in the runs on record.{#if d.rangeUrl}{' '}<a href={d.rangeUrl}>
					See the range on GitHub
				</a>.{/if}
		</div>
	{:else if d.commits.length === 0}
		<div class="foot nocommits">No commits between these runs.</div>
	{:else}
		<div class="commits">
			{#each listedCommits as c, i (i)}
				<div class="commit">
					{#if c.url}<a class="m sha" href={c.url}>{c.short}</a>{:else}<span class="m sha">
							{c.short}
						</span>{/if}
					<span class="subject">{c.subject}</span>
					<Chip tone="neutral" sans>{c.label}</Chip>
				</div>
			{/each}
			{#if otherCommits.length > 0}
				<div class="commit">
					<button
						type="button"
						class="btn others"
						aria-expanded={othersOpen}
						onclick={() => (othersOpen = !othersOpen)}
					>
						<Chevron dir={othersOpen ? 'down' : 'right'} />
						{listedCommits.length > 0 ? 'and ' : ''}{plural(otherCommits.length, 'other commit')}
					</button>
				</div>
				{#if othersOpen}
					{#each otherCommits as c, i (i)}
						<div class="commit">
							{#if c.url}<a class="m sha" href={c.url}>{c.short}</a>{:else}<span class="m sha">
									{c.short}
								</span>{/if}
							<span class="subject">{c.subject}</span>
						</div>
					{/each}
				{/if}
			{/if}
		</div>
	{/if}
	<div class="end"></div>
{/if}

<style>
	button.btn:disabled {
		color: #9aa0a6;
		cursor: default;
		background: none;
		transform: none;
	}
	.lbl {
		color: #5f6368;
		font-size: 12px;
	}
	.pickerr {
		font-size: 12px;
		color: #b3261e;
	}
	.range {
		font-size: 12px;
		color: #5f6368;
	}
	.gap {
		width: 12px;
	}
	.alpha {
		font-size: 12px;
		color: #5f6368;
	}
	.placeholder {
		min-height: 70vh;
	}
	.back {
		margin: 0;
		padding-top: 0;
	}
	.summary {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(420px, 100%), 1fr));
		gap: 32px;
		padding: 16px;
		border-bottom: 1px solid #dadce0;
	}
	.summary > * {
		min-width: 0;
	}
	.headline {
		display: flex;
		align-items: baseline;
		flex-wrap: wrap;
		gap: 10px;
		margin-bottom: 8px;
	}
	.headline .muted {
		font-size: 12px;
	}
	.big {
		font-size: 22px;
		color: #5f6368;
	}
	.big.good {
		color: #137333;
	}
	.big.bad {
		color: #b3261e;
	}
	.tops {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr));
		gap: 24px;
	}
	.toph {
		font-size: 12px;
		color: #5f6368;
		margin-bottom: 4px;
	}
	.top {
		display: flex;
		gap: 8px;
		align-items: center;
		padding: 4px 0;
		border-bottom: 1px solid #f1f3f4;
	}
	.top.muted {
		font-size: 12px;
	}
	.top .m {
		font-size: 12px;
		white-space: nowrap;
	}
	.tname {
		color: #202124;
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.unit {
		font-weight: 400;
	}
	.gname {
		display: inline-flex;
		align-items: baseline;
		gap: 4px;
		flex-wrap: wrap;
		white-space: normal;
		scroll-margin-top: 8px;
	}
	.pkg {
		font-weight: 500;
	}
	.t td.better {
		background: #d8fed8;
	}
	.t td.worse {
		background: #ffd8d8;
	}
	.links {
		font-family: Geist, Arial, sans-serif;
	}
	.total {
		font-weight: 500;
	}
	.only {
		padding: 0 16px 10px;
		font-size: 12px;
	}
	.only summary {
		cursor: pointer;
		color: #5f6368;
		width: max-content;
		max-width: 100%;
	}
	.only ul {
		margin: 6px 0 0;
		padding: 0 0 0 16px;
		columns: 3 360px;
		column-gap: 24px;
	}
	.only li {
		list-style: none;
		padding: 2px 0;
		overflow-wrap: anywhere;
	}
	.chead {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 12px;
		padding: 14px 16px 8px;
	}
	.chead h2 {
		margin: 0;
		font-size: 14px;
		font-weight: 500;
	}
	.chead a {
		font-size: 12px;
	}
	.nocommits {
		border-top: 1px solid #dadce0;
	}
	.commits {
		border-top: 1px solid #dadce0;
	}
	.commit {
		display: flex;
		gap: 12px;
		padding: 8px 16px;
		border-bottom: 1px solid #f1f3f4;
		font-size: 12px;
		align-items: center;
	}
	.sha {
		width: 64px;
		flex: none;
	}
	.subject {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.others {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		margin-left: -6px;
	}
	.end {
		height: 32px;
	}
</style>
