<!--
	Every shared component in its states, with the mockups' sample data, for
	checking the look against docs/design. Not linked from the site.
-->
<script lang="ts">
	import { page } from '$app/state';
	import { ApiError } from '#lib/api/client.ts';
	import type { Delta } from '#lib/api/types.ts';
	import { formatInterval, formatMBPerSec, formatNsPerOp, formatPlain } from '#lib/format.ts';
	import { param, releasesUrl } from '#lib/url.ts';
	import Breadcrumbs from '#lib/ui/Breadcrumbs.svelte';
	import Chevron from '#lib/ui/Chevron.svelte';
	import Chip from '#lib/ui/Chip.svelte';
	import CodeBox from '#lib/ui/CodeBox.svelte';
	import CopyButton from '#lib/ui/CopyButton.svelte';
	import DeltaChip from '#lib/ui/DeltaChip.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import ExternalIcon from '#lib/ui/ExternalIcon.svelte';
	import FilterInput from '#lib/ui/FilterInput.svelte';
	import GroupRow from '#lib/ui/GroupRow.svelte';
	import LoadingBar from '#lib/ui/LoadingBar.svelte';
	import MetaItem from '#lib/ui/MetaItem.svelte';
	import MetaList from '#lib/ui/MetaList.svelte';
	import PageHeading from '#lib/ui/PageHeading.svelte';
	import RunPicker from '#lib/ui/RunPicker.svelte';
	import SearchIcon from '#lib/ui/SearchIcon.svelte';
	import SectionHeading from '#lib/ui/SectionHeading.svelte';
	import Select from '#lib/ui/Select.svelte';
	import Sparkline from '#lib/ui/Sparkline.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import ToggleGroup from '#lib/ui/ToggleGroup.svelte';
	import { command, output, packages, query, runs } from './fixtures';

	let version = $state('26.12.2.9');
	let base = $state('26.12.1.106');
	let head = $state('26.12.2.9');
	let pkg = $state('all');
	let filter = $state('');
	let show = $state('all');
	let scope = $state('all');
	let loadingBar = $state(false);
	let open = $state<Record<string, boolean>>({ tokenfilter: true, vec: false });

	const tab = $derived(
		param.oneOf(page.url, 'tab', ['all', 'changed', 'faster', 'slower', 'log'] as const, 'all')
	);
	const metric = $derived(param.string(page.url, 'metric', 'sec/op'));

	const rows: {
		name: string;
		sub: string;
		n: number;
		sec: number;
		ci: number;
		bps: number | null;
		custom: number | null;
		delta: Delta | null;
		history: (number | null)[];
	}[] = [
		{
			name: 'BenchmarkPhrase',
			sub: '/literal',
			n: 24000,
			sec: 41213e-9,
			ci: 1,
			bps: 31803.56e6,
			custom: 312,
			delta: { pct: -0.4, significant: false },
			history: [60, 56, 51, 48, 37, 36.6]
		},
		{
			name: 'BenchmarkPhrase',
			sub: '/short_words',
			n: 10000,
			sec: 97441e-9,
			ci: 2,
			bps: 13451.42e6,
			custom: 1024,
			delta: { pct: -2.2, significant: true },
			history: [120, 116, 110, 104, 99.6, 97.4]
		},
		{
			name: 'BenchmarkPhrase',
			sub: '/regexp',
			n: 525,
			sec: 1904211e-9,
			ci: 3,
			bps: 688.33e6,
			custom: 312,
			delta: { pct: 1.4, significant: true },
			history: [1.7, 1.75, 1.8, null, 1.88, 1.9]
		},
		{
			name: 'BenchmarkFilter',
			sub: '/probe',
			n: 70000000,
			sec: 14.2e-9,
			ci: 2,
			bps: null,
			custom: null,
			delta: null,
			history: [null, null, null, null, 14.6, 14.2]
		}
	];

	const notFound = new ApiError(404, 'run 26.99.1 not found', '/api/v1/runs/26.99.1');
	const unreachable = new ApiError(0, 'Could not reach the server.', '/api/v1/runs');
</script>

<svelte:head><title>Kit · nsop</title></svelte:head>

<PageHeading
	title="Kit"
	note="Every shared component in its states, with the mockups' sample data."
>
	{#snippet actions()}<a class="cta" href={releasesUrl()}>Primary action</a>{/snippet}
</PageHeading>

<section id="titlerows">
	<SectionHeading title="TitleRow" note="Release, Benchmark, Compare, Suite, Query" />
	<TitleRow kind="Release" title="Micro benchmarks" suffix={command} suffixMono>
		{#snippet picker()}
			<RunPicker size="title" {runs} value={version} onselect={(r) => (version = r)} />
		{/snippet}
		{#snippet actions()}
			<a class="btn" href={releasesUrl()}>All releases</a><a class="btn" href="/compare">
				Compare versions
			</a><a class="btn" href="#titlerows">Download raw output</a><a class="btn" href="#titlerows">
				Download profiles
			</a>
		{/snippet}
	</TitleRow>
	<TitleRow kind="Benchmark" title="BenchmarkPhrase/phrase" mono suffix="pkg/colstore/tokenfilter">
		{#snippet picker()}
			<RunPicker size="title" {runs} value={version} onselect={(r) => (version = r)} />
		{/snippet}
		{#snippet actions()}
			<a class="btn" href="#titlerows">Open on GitHub</a><a class="btn" href="#titlerows">
				Search on GitHub
			</a><a class="btn" href="/compare">Compare versions</a>
		{/snippet}
	</TitleRow>
	<TitleRow kind="Compare" subject="26.12.1.106 → 26.12.2.9" title="Micro benchmarks, benchstat">
		{#snippet actions()}
			<button class="btn" type="button">Swap versions</button><CopyButton>Copy link</CopyButton>
		{/snippet}
	</TitleRow>
	<TitleRow
		kind="Suite"
		subject="JSONBench"
		title="1 billion Bluesky events as JSON · 11 systems · m6i.8xlarge (32 vCPU, 128 GiB, gp3 1.5 TB)"
	>
		{#snippet actions()}
			<a class="btn" href="#titlerows">Read the methodology</a><a class="btn" href="#titlerows">
				Reproduce the runs
			</a><a class="btn" href="#titlerows">Download all results</a>
		{/snippet}
	</TitleRow>
	<TitleRow
		kind="Query"
		subject="JSONBench Q2"
		title="Events and distinct users by collection, creates only · 1000m · m6i.8xlarge"
	>
		{#snippet actions()}<a class="btn" href="/systems">All queries</a><CopyButton>
				Copy link
			</CopyButton>{/snippet}
	</TitleRow>
</section>

<section id="breadcrumbs">
	<SectionHeading title="Breadcrumbs" />
	<Breadcrumbs
		items={[
			{ label: 'Releases', href: '/' },
			{ label: '26.12.2.9', href: '/r/26.12.2.9' },
			{
				label: 'pkg/colstore/tokenfilter',
				href: '/r/26.12.2.9?pkg=pkg/colstore/tokenfilter',
				mono: true
			},
			{
				label: 'BenchmarkPhrase',
				href: '/r/26.12.2.9/b/pkg/colstore/tokenfilter/BenchmarkPhrase',
				mono: true
			},
			{ label: 'phrase', mono: true }
		]}
	/>
</section>

<section id="tabs">
	<SectionHeading
		title="Tabs"
		note="Links that set tab= (or metric=) and keep the other parameters"
	/>
	<Tabs
		active={tab}
		tabs={[
			{ key: 'all', label: 'All benchmarks', count: 142 },
			{ key: 'changed', label: 'Changed', count: 32 },
			{ key: 'faster', label: 'Faster', count: 23 },
			{ key: 'slower', label: 'Slower', count: 9 },
			{ key: 'log', label: 'Run log' }
		]}
	/>
	<div style="height: 12px"></div>
	<Tabs
		param="metric"
		active={metric}
		tabs={[
			{ key: 'sec/op', label: 'sec/op' },
			{ key: 'B/op', label: 'B/op' },
			{ key: 'allocs/op', label: 'allocs/op' },
			{ key: 'B/s', label: 'B/s' },
			{ key: 'custom', label: 'Custom metrics' }
		]}
	/>
</section>

<section id="toolbar">
	<SectionHeading title="Toolbar" note="Select, FilterInput, ToggleGroup, RunPicker, buttons" />
	<div class="toolbar">
		<Select
			items={['all', ...packages]}
			key={(p) => p}
			value={pkg}
			onselect={(p) => (pkg = p)}
			label="Package"
			width={260}
		>
			{#snippet button()}{pkg === 'all' ? 'All packages' : pkg}{/snippet}
			{#snippet row(p, { selected })}<span
					class:m={p !== 'all'}
					style:font-weight={selected ? 500 : 400}
				>
					{p === 'all' ? 'All packages' : p}
				</span>{/snippet}
		</Select>
		<FilterInput
			bind:value={filter}
			placeholder="Filter this table (regexp)"
			label="Filter benchmarks"
		/>
		<span style="font-size: 12px; color: #5f6368">
			Δ column: against the previous release, 26.12.1.106. Any two versions: <a href="/compare">
				Compare
			</a>.
		</span>
		<div class="spacer"></div>
		<button class="btn" type="button" style="display: inline-flex; align-items: center; gap: 4px">
			Choose columns <Chevron />
		</button>
		<button class="btn" type="button">Download CSV</button>
		<button class="btn" type="button">Expand all</button>
		<button class="btn" type="button">Collapse all</button>
	</div>
	<div class="toolbar">
		<span style="color: #5f6368; font-size: 12px">Base</span>
		<RunPicker
			label="Base"
			{runs}
			value={base}
			other={{ address: head, label: 'head' }}
			anyCommit
			onselect={(r) => (base = r)}
		/>
		<span aria-hidden="true" style="color: #5f6368">→</span>
		<span style="font-size: 12px; color: #5f6368">Head</span>
		<RunPicker
			label="Head"
			{runs}
			value={head}
			other={{ address: base, label: 'base' }}
			anyCommit
			onselect={(r) => (head = r)}
		/>
		<span class="m" style="font-size: 12px; color: #5f6368">
			8f35eee..f1c9b0c · <a href="#toolbar">6 commits</a>
		</span>
		<span style="width: 12px"></span>
		<ToggleGroup
			label="Show"
			value={show}
			onchange={(v) => (show = v)}
			options={[
				{ value: 'all', label: 'All', count: 142 },
				{ value: 'changed', label: 'Changed', count: 32 },
				{ value: 'faster', label: 'Faster', count: 23 },
				{ value: 'slower', label: 'Slower', count: 9 }
			]}
		/>
		<div class="spacer"></div>
		<span style="font-size: 12px; color: #5f6368">alpha 0.05 · Mann-Whitney U</span>
		<CopyButton text="benchstat text">Copy benchstat text</CopyButton>
		<button class="btn" type="button">Download CSV</button>
	</div>
	<div class="toolbar">
		<ToggleGroup
			label="Releases shown"
			param="show"
			value={param.string(page.url, 'show', 'all')}
			options={[
				{ value: 'all', label: 'All' },
				{ value: 'releases', label: 'Releases' },
				{ value: 'nightly', label: 'Nightly' },
				{ value: 'failed', label: 'Failed' }
			]}
		/>
		<ToggleGroup
			label="Scope"
			small
			value={scope}
			onchange={(v) => (scope = v)}
			options={[
				{ value: 'all', label: 'All', count: 23 },
				{ value: 'benchmarks', label: 'Benchmarks', count: 8 },
				{ value: 'functions', label: 'Functions', count: 9 }
			]}
		/>
		<button class="tg" type="button" disabled>disabled</button>
		<a class="cta" href="#toolbar">Compare selected releases</a>
	</div>
</section>

<section id="chips">
	<SectionHeading title="Chip, DeltaChip" />
	<div class="toolbar">
		<Chip status="ok" />
		<Chip status="partial" />
		<Chip status="queued" />
		<Chip status="running" />
		<Chip status="failed" />
		<Chip status="queued" tone="neutral" />
		<Chip tone="neutral" sans>Bug fix</Chip>
		<span class="muted">|</span>
		<DeltaChip delta={{ pct: -1.84, significant: true }} />
		<DeltaChip delta={{ pct: 0.6, significant: true }} />
		<DeltaChip delta={{ pct: -0.4, significant: false }} />
		<DeltaChip delta={null} />
		<DeltaChip delta={{ pct: 12.4, significant: true }} higherIsBetter />
		<span class="muted">|</span>
		<Sparkline values={[60, 56, 51, 48, 37, 36.6]} tone="good" />
		<Sparkline values={[1.7, 1.75, 1.8, null, 1.88, 1.9]} tone="bad" />
		<Sparkline values={[null, null, null, null, 14.6, 14.2]} />
		<Sparkline values={[5, 5, 5, 5, 5, 5]} />
		<span class="muted">|</span>
		<SearchIcon /><ExternalIcon /><Chevron /><Chevron size={12} dir="right" /><CopyButton
			text="copied text"
			label="Copy text"
		/>
	</div>
</section>

<section id="table">
	<SectionHeading title="Table" note=".t in .tbox, group rows, sparklines, links" />
	<div class="tbox">
		<table class="t">
			<thead>
				<tr>
					<th class="l" style="width: 30%">Benchmark</th><th>N</th><th>ns/op</th><th>±</th><th>
						MB/s
					</th><th>B/op</th><th>allocs/op</th><th class="l">Custom metrics</th><th>
						vs 26.12.1.106
					</th><th>Last 6 releases</th><th class="l">Links</th>
				</tr>
			</thead>
			<tbody>
				<GroupRow
					colspan={11}
					name="pkg/colstore/tokenfilter"
					open={open.tokenfilter}
					ontoggle={() => (open.tokenfilter = !open.tokenfilter)}
				>
					<a href="#table" class="m" style="font-weight: 500">pkg/colstore/tokenfilter</a>
					<span class="muted">
						· 11 benchmarks · phrase_test.go and 3 more · geomean -1.7% · 4 faster · 0 slower
					</span>
				</GroupRow>
				{#if open.tokenfilter}
					{#each rows as r (r.sub)}
						<tr>
							<td class="l">
								<a href="/r/26.12.2.9/b/pkg/colstore/tokenfilter/{r.name}{r.sub}">
									{r.name}<span class="muted">{r.sub}</span>
								</a><span class="muted">-16</span>
							</td>
							<td class="muted">{formatPlain(r.n)}</td>
							<td>{formatNsPerOp(r.sec)}</td>
							<td class="muted">{formatInterval(r.ci, 10).text}</td>
							<td>{r.bps === null ? '' : formatMBPerSec(r.bps)}</td>
							<td>0</td>
							<td>0</td>
							<td class="l">
								{#if r.custom !== null}{r.custom} <span class="muted">values</span>{/if}
							</td>
							<td><DeltaChip delta={r.delta} empty="new" /></td>
							<td>
								<Sparkline
									values={r.history}
									tone={r.delta?.significant
										? (r.delta.pct ?? 0) < 0
											? 'good'
											: 'bad'
										: 'neutral'}
								/>
							</td>
							<td class="l" style="font-family: Geist, Arial, sans-serif">
								<a href="#table">src</a> · <a href="#table">test</a> · <a href="#table">profile</a>
							</td>
						</tr>
					{/each}
				{/if}
				<GroupRow
					colspan={11}
					name="pkg/vec"
					open={open.vec}
					ontoggle={() => (open.vec = !open.vec)}
				>
					<a href="#table" class="m" style="font-weight: 500">pkg/vec</a>
					<span class="muted">
						· 14 benchmarks · hash_test.go and 2 more · geomean -0.5% · 1 faster · 0 slower
					</span>
				</GroupRow>
				{#if open.vec}
					<tr><td class="l" colspan="11">BenchmarkHash/bytes=8-16</td></tr>
				{/if}
			</tbody>
		</table>
	</div>
	<div class="foot">
		Showing 4 of 142 benchmarks. Values are the median of 10 runs; ± is the 95% confidence interval.
	</div>
	<div style="padding: 0 16px 16px">
		<div class="tscroll" style="max-height: 160px">
			<table class="t">
				<thead>
					<tr>
						<th>flat</th><th>cum</th><th>line</th><th class="l">
							phrase.go · (*phrase).appendMatches
						</th>
					</tr>
				</thead>
				<tbody>
					{#each Array.from({ length: 12 }, (_, i) => 533 + i) as n (n)}
						<tr style:background={n === 540 ? '#fef7e0' : undefined}>
							<td class="muted">.</td><td class="muted">.</td><td class="muted">{n}</td><td
								class="l"
								style="white-space: pre"
							>
								{n === 540
									? '        at := ph.anchor.index(data, pos)'
									: '    n := len(offsets) - 1'}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	</div>
</section>

<section id="meta">
	<SectionHeading title="MetaList" note="in .blocks" />
	<div class="blocks">
		<MetaList>
			<MetaItem label="Release">
				<a href="#meta">26.12.2.9</a>
				<span class="muted">· previous <a href="/compare">26.12.1.106</a></span>
			</MetaItem>
			<MetaItem label="Commit"><a class="m" href="#meta">f1c9b0cf5def</a></MetaItem>
			<MetaItem label="Released">2026-12-05 18:47 +0100</MetaItem>
			<MetaItem label="Triggered by">tag push · release-please</MetaItem>
			<MetaItem label="Runner">
				<span class="m">bench-01</span> <span class="muted">· dedicated, turbo off</span>
			</MetaItem>
		</MetaList>
		<MetaList>
			<MetaItem label="Go"><span class="m">go1.27.0 linux/amd64</span></MetaItem>
			<MetaItem label="CPU">AMD EPYC 9R14 · c7a.4xlarge</MetaItem>
			<MetaItem label="GOMAXPROCS"><span class="m">16</span></MetaItem>
			<MetaItem label="Flags"><span class="m">-benchtime 1s -count 10 -benchmem</span></MetaItem>
			<MetaItem label="Duration">41m 12s · 14 packages · 142 benchmarks</MetaItem>
		</MetaList>
		<div style="display: flex; flex-direction: column; gap: 6px; min-width: 0">
			<div style="font-size: 12px; color: #5f6368">Run locally</div>
			<CodeBox
				variant="command"
				text="go test -run '^$' -bench '^BenchmarkPhrase$' -benchmem -count 10 -cpuprofile cpu.pprof ./pkg/colstore/tokenfilter"
			/>
		</div>
	</div>
</section>

<section id="code">
	<SectionHeading title="CodeBox" note="output and query, in .cols" />
	<div class="cols" style="padding: 0 16px 16px">
		<CodeBox text={output} />
		<CodeBox variant="query" text={query} copy copyLabel="Copy query" />
	</div>
	<SectionHeading title="LynxDB on Q2 by release" note="SectionHeading inline, in a column">
		{#snippet actions()}
			<ToggleGroup
				label="Measure"
				value="hot"
				onchange={() => {}}
				options={[
					{ value: 'hot', label: 'Hot' },
					{ value: 'cold', label: 'Cold' },
					{ value: 'memory', label: 'Memory' }
				]}
			/>
		{/snippet}
	</SectionHeading>
</section>

<section id="states">
	<SectionHeading title="EmptyState, ErrorState, LoadingBar" />
	<EmptyState title="No benchmarks match">Clear the filter or pick another package.</EmptyState>
	<ErrorState error={notFound} what="release 26.99.1" onretry={() => {}} />
	<ErrorState error={unreachable} what="the list of runs" onretry={() => {}} />
	<div class="toolbar">
		<button class="btn" type="button" onclick={() => (loadingBar = !loadingBar)}>
			{loadingBar ? 'Hide' : 'Show'} the loading bar
		</button>
	</div>
	<LoadingBar active={loadingBar} />
</section>

<div style="height: 24px"></div>
