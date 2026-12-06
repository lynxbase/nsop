<script lang="ts">
	import { tick } from 'svelte';
	import { afterNavigate, goto, snapshot } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, getBenchmark, getRun, getRuns, type RunAt } from '#lib/api/client.ts';
	import type { BenchmarkDetail, RunRef, RunSummary } from '#lib/api/types.ts';
	import History from '#lib/benchmark/History.svelte';
	import OutputSource from '#lib/benchmark/OutputSource.svelte';
	import Overview from '#lib/benchmark/Overview.svelte';
	import SiblingTable from '#lib/benchmark/SiblingTable.svelte';
	import ProfilePanel from '#lib/profile/ProfilePanel.svelte';
	import { pkgLabel } from '#lib/format.ts';
	import { environmentName } from '#lib/release/machine.ts';
	import {
		benchmarkUrl,
		canonicalRunPath,
		compareUrl,
		param,
		releasesUrl,
		releaseUrl
	} from '#lib/url.ts';
	import Breadcrumbs from '#lib/ui/Breadcrumbs.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import RunPicker from '#lib/ui/RunPicker.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	type Tab = 'overview' | 'profile' | 'output';
	const tabKeys = ['overview', 'profile', 'output'] as const;
	const tab = $derived(param.oneOf(page.url, 'tab', tabKeys, 'overview'));
	const unit = $derived(param.string(page.url, 'metric', 'sec/op'));

	// --- data ---

	/** The repository the URL names; without it the server looks in every repository. */
	const repo = $derived(param.string(page.url, 'repo') || null);
	const several = $derived(page.data.repositories.length > 1);

	const keyOf = (repo: string, ref: string, pkg: string, name: string) =>
		`${repo}\n${ref}\n${pkg}\n${name}`;
	const key = $derived(keyOf(repo ?? '', data.ref, data.pkg, data.name));

	interface Loaded {
		key: string;
		detail: BenchmarkDetail | null;
		error: unknown;
	}

	/** The last answer; it stays on screen while the next benchmark loads. */
	let loaded = $state<Loaded | null>(null);
	let attempt = $state(0);

	$effect(() => {
		const k = key;
		const fresh = attempt > 0;
		const [slug, ref, pkg, name] = k.split('\n');
		const at = { ref, repo: slug || null };
		const controller = new AbortController();
		getBenchmark(at, pkg, name, { signal: controller.signal, fresh }).then(
			(detail) => (loaded = { key: k, detail, error: null }),
			async (error) => {
				const sub =
					error instanceof ApiError && error.status === 404
						? await firstSub(at, pkg, name, controller.signal)
						: null;
				if (controller.signal.aborted) return;
				if (sub) goto(benchmarkUrl({ ref }, pkg, sub) + page.url.search, { replaceState: true });
				else loaded = { key: k, detail: null, error };
			}
		);
		return () => controller.abort();
	});

	/**
	 * The first sub-benchmark of name in the run, for a URL that names a
	 * parent benchmark, which has no results of its own; null when there is none.
	 */
	async function firstSub(
		at: RunAt,
		pkg: string,
		name: string,
		signal: AbortSignal
	): Promise<string | null> {
		try {
			const run = await getRun(at, { signal });
			const group = run.packages.find((g) => g.pkg === pkg);
			return group?.benchmarks.find((b) => b.name.startsWith(name + '/'))?.name ?? null;
		} catch {
			return null;
		}
	}

	const detail = $derived(loaded?.detail ?? null);

	// The picker and the base parameter take the runs of the page's repository.
	const runsRepo = $derived(several ? (repo ?? detail?.run.repo ?? null) : null);
	let runs: RunSummary[] = $state([]);
	/** The runs list has answered, or failed to. */
	let runsKnown = $state(false);
	$effect(() => {
		if (several && !runsRepo) return;
		const controller = new AbortController();
		getRuns({ repo: runsRepo ? [runsRepo] : [] }, { signal: controller.signal }).then(
			(r) => {
				runs = r.runs;
				runsKnown = true;
			},
			() => {
				if (!controller.signal.aborted) runsKnown = true;
			}
		);
		return () => controller.abort();
	});

	/** The server's message as a sentence: "Run 26.11.1.896 has no benchmark ...". */
	function sentence(message: string): string {
		const s = message.charAt(0).toUpperCase() + message.slice(1);
		return /[.!?]$/.test(s) ? s : s + '.';
	}

	// A link without the run's environment gets it, and one without repo in
	// a store of several repositories the one the run belongs to, so that
	// the address bar, the header, search and links name the run. The
	// benchmark on screen stays while the same one loads under its address.
	$effect(() => {
		if (!detail) return;
		const url = new URL(canonicalRunPath(page.url, detail.run) ?? page.url.href, page.url.href);
		if (several && !repo) url.searchParams.set('repo', detail.run.repo);
		if (url.href !== page.url.href) {
			goto(url.pathname + url.search + url.hash, { replace: true, reset: false });
		}
	});

	const failure = $derived(loaded && loaded.key === key && !loaded.detail ? loaded.error : null);
	const notFound = $derived(failure instanceof ApiError && failure.status === 404);

	/** The run a ref names in the runs list: its ref, version, commit or id. */
	function findRun(ref: string): RunSummary | null {
		return (
			runs.find(
				(r) =>
					r.address === ref ||
					r.ref === ref ||
					r.id === ref ||
					r.version === ref ||
					r.shortCommit === ref ||
					r.commit === ref
			) ?? null
		);
	}

	/** The run of the URL, when the runs list knows it. */
	const runOfUrl = $derived(findRun(data.ref));
	const runSummary = $derived(
		detail ? (runs.find((r) => r.id === detail.run.id) ?? null) : runOfUrl
	);

	/**
	 * The run the profile diff compares with: the run of the base parameter
	 * when it is another run with results, otherwise the previous run when it
	 * has this benchmark, otherwise the newest earlier release of the history
	 * that measured it; a base without the profile type answers 404, which
	 * the panel reports. The rest of the page compares with the previous run.
	 * undefined while the base parameter waits for the runs list.
	 */
	const profileBase = $derived.by((): RunRef | null | undefined => {
		if (!detail) return null;
		const ref = page.url.searchParams.get('base');
		if (ref && !runsKnown) return undefined;
		const base = ref ? findRun(ref) : null;
		if (base && base.id !== detail.run.id && base.benchmarks > 0) return base;
		if (detail.vsPrevious) return detail.previous;
		const id = detail.run.id;
		return (
			detail.history.findLast((h) => h.run.id !== id && h.metrics['sec/op'] !== undefined)?.run ??
			null
		);
	});

	// --- links ---

	/** A benchmark's page, of the run with this address, with the tab, metric, base and profile parameters of this one. */
	function benchHref(address: string, name: string): string {
		return benchmarkUrl({ ref: address }, data.pkg, name) + page.url.search;
	}

	function pickRun(address: string) {
		goto(benchHref(address, data.name), { reset: false });
	}

	/**
	 * Releases › version › package › parent › sub-benchmark. The parent opens
	 * its first sub-benchmark. Before the benchmark loads, the URL gives them.
	 */
	const crumbs = $derived.by(() => {
		const run = detail?.run ?? { ref: data.ref, repo };
		const address = detail?.run.address ?? data.ref;
		const pkg = detail?.pkg ?? data.pkg;
		const name = detail?.name ?? data.name;
		const cut = name.indexOf('/');
		const parent = detail?.parent ?? (cut < 0 ? name : name.slice(0, cut));
		const sub = detail ? detail.sub : cut < 0 ? null : name.slice(cut + 1);
		const first = detail?.siblings[0]?.name ?? name;
		return [
			{ label: 'Releases', href: releasesUrl({ repo: run.repo ? [run.repo] : undefined }) },
			{ label: detail?.run.label ?? data.ref, href: releaseUrl(run) },
			{ label: pkgLabel(pkg), href: releaseUrl(run, { pkg }), mono: true },
			{ label: parent, href: sub ? benchHref(address, first) : undefined, mono: true },
			...(sub ? [{ label: sub, mono: true }] : [])
		];
	});

	const tabs = [
		{ key: 'overview', label: 'Overview' },
		{ key: 'profile', label: 'CPU profile' },
		{ key: 'output', label: 'Output and source' }
	];

	// --- tabs and sections ---

	let tabBar: HTMLElement | undefined = $state();
	const sections: Partial<Record<Tab, HTMLElement>> = $state({});
	/** The section in view after the reader scrolls; null until then. */
	let inView: Tab | null = $state(null);
	const activeTab = $derived(inView ?? tab);

	function scrollToSection(t: Tab, behavior: ScrollBehavior) {
		const reduce = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
		const how = reduce ? 'instant' : behavior;
		if (t === 'overview') window.scrollTo({ top: 0, behavior: how });
		else sections[t]?.scrollIntoView({ block: 'start', behavior: how });
	}

	let frame = 0;
	function onScroll() {
		if (frame) return;
		frame = requestAnimationFrame(() => {
			frame = 0;
			inView = sectionInView();
		});
	}

	function sectionInView(): Tab {
		const line = (tabBar?.getBoundingClientRect().bottom ?? 0) + 48;
		const atEnd = window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4;
		if (atEnd) {
			// The last sections cannot reach the top: the tab of the URL wins
			// while its section is on screen.
			const own = sections[tab]?.getBoundingClientRect().top;
			return tab !== 'overview' && own !== undefined && own < window.innerHeight ? tab : 'output';
		}
		let current: Tab = 'overview';
		for (const t of ['profile', 'output'] as const) {
			const top = sections[t]?.getBoundingClientRect().top;
			if (top !== undefined && top <= line) current = t;
		}
		return current;
	}

	/**
	 * The section to scroll to once the URL and the benchmark are there: the
	 * tab of a click on the tab bar, or the tab the page opened with. Back,
	 * Forward and other parameters never set it.
	 */
	let landOn: { tab: Tab; behavior: ScrollBehavior } | null = null;

	afterNavigate((nav) => {
		if (nav.type !== 'enter' && nav.type !== 'link' && nav.type !== 'goto') return;
		// Only the navigation that mounts the page; later ones keep the scroll.
		if (nav.from?.route.id === nav.to?.route.id) return;
		if (tab !== 'overview') landOn = { tab, behavior: 'instant' };
	});

	function onTabClick(e: MouseEvent) {
		const a = (e.target as Element).closest('a');
		if (!a) return;
		const t = param.oneOf(new URL(a.href), 'tab', tabKeys, 'overview');
		inView = null;
		if (t === tab) scrollToSection(t, 'smooth');
		else landOn = { tab: t, behavior: 'smooth' };
	}

	$effect(() => {
		if (!detail || !landOn || landOn.tab !== tab) return;
		const { tab: t, behavior } = landOn;
		landOn = null;
		tick().then(() => scrollToSection(t, behavior));
	});

	// Toggles, pickers and tabs navigate with reset: false, between which
	// SvelteKit restores no scroll position on Back and Forward. The page
	// does: each history entry keeps the position it was left at.
	snapshot<number>({
		capture: () => window.scrollY,
		restore: (y) => restoreScroll(y)
	});

	/**
	 * Scrolls to y; while the restored view is still shorter than that (a
	 * profile or benchmark arriving), tries again on the next frames for up
	 * to a second.
	 */
	function restoreScroll(y: number) {
		landOn = null;
		inView = null;
		const until = performance.now() + 1000;
		const step = () => {
			window.scrollTo({ top: y, behavior: 'instant' });
			if (Math.abs(window.scrollY - y) > 1 && performance.now() < until) {
				requestAnimationFrame(step);
			}
		};
		step();
	}
</script>

<svelte:head>
	<title>{data.name} · {detail?.run.label ?? data.ref} · nsop</title>
</svelte:head>
<svelte:window onscroll={onScroll} />

<TitleRow
	kind="Benchmark"
	title={detail?.name ?? data.name}
	mono
	suffix={pkgLabel(detail?.pkg ?? data.pkg) +
		(detail && detail.repo.environments.length > 1
			? ` · on ${environmentName(page.data.repositories, detail.run.environmentId)}`
			: '')}
>
	{#snippet picker()}
		<RunPicker
			size="title"
			runs={detail ? runs.filter((r) => r.environmentId === detail.run.environmentId) : runs}
			value={runSummary?.address ?? data.ref}
			onselect={pickRun}
		/>
		{#if runSummary && runSummary.status !== 'ok'}
			<Chip status={runSummary.status}>
				{runSummary.status === 'partial'
					? `partial: ${runSummary.benchmarks} of ${runSummary.benchmarksExpected}`
					: runSummary.status}
			</Chip>
		{/if}
	{/snippet}
	{#snippet actions()}
		{#if detail}
			{#if detail.test?.url}<a class="btn" href={detail.test.url}>Open on GitHub</a>{/if}
			{#if detail.githubSearchUrl}
				<a class="btn" href={detail.githubSearchUrl}>Search on GitHub</a>
			{/if}
			<a
				class="btn"
				href={compareUrl({
					repo: detail.run.repo,
					base: detail.previous?.address,
					head: detail.run.address
				})}
			>
				Compare versions
			</a>
		{/if}
	{/snippet}
</TitleRow>

{#if failure}
	{#if notFound}
		<EmptyState
			title={runOfUrl
				? `${data.name} is not in ${runOfUrl.label}`
				: `Could not find ${data.name} in ${data.ref}`}
		>
			{sentence((failure as ApiError).message)} Open
			{#if runOfUrl}the <a href={releaseUrl(runOfUrl)}>release {runOfUrl.label}</a>, pick another
				version above, or go to the{:else}the{/if}
			<a href={releasesUrl({ repo: repo ? [repo] : undefined })}>list of releases</a>.
		</EmptyState>
	{:else}
		<ErrorState error={failure} what="this benchmark" onretry={() => attempt++} />
	{/if}
{:else}
	<Breadcrumbs padding="10px 16px 0" items={crumbs} />
	<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
	<div class="tabs" bind:this={tabBar} onclick={onTabClick}>
		<Tabs active={activeTab} {tabs} />
	</div>
{/if}

{#if detail}
	{@const run = detail.run}
	<div class="stale" class:loading={loaded?.key !== key}>
		<Overview {detail} />
		{#if detail.siblings.length > 0}
			<SectionHeading
				title="Sub-benchmarks"
				note={`${detail.siblings.length} of ${detail.parent}. ` +
					'Click one to switch the history and profile below to it.'}
			/>
			<SiblingTable {detail} href={(name) => benchHref(run.address, name)} />
		{/if}
		<History {detail} {unit} href={(address) => benchHref(address, detail.name)} />

		<section class="anchor" bind:this={sections.profile}>
			<ProfilePanel
				{run}
				previous={profileBase}
				pkg={detail.pkg}
				name={detail.name}
				types={detail.profiles}
				count={detail.samples}
			/>
		</section>

		<section class="anchor" bind:this={sections.output}>
			<SectionHeading title="Output and source" />
			<OutputSource {detail} />
		</section>
	</div>
{:else if !failure}
	<div class="skeleton" aria-busy="true"></div>
{/if}

<style>
	.tabs {
		position: sticky;
		top: 0;
		z-index: 10;
	}
	.anchor {
		scroll-margin-top: 40px;
	}
	.stale {
		padding-bottom: 24px;
	}
	.stale.loading {
		opacity: 0.6;
		transition: opacity 0.2s 0.15s;
	}
	.skeleton {
		height: 100vh;
	}
</style>
