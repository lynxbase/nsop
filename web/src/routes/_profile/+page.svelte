<!--
	The test page of the profile panel: /_profile?ref=&pkg=&name= mounts the
	panel for one benchmark as the Benchmark page does; without a benchmark it
	lists the benchmarks of a run. /_profile?synthetic=20000 draws the flame
	graph of a made-up profile of that many nodes.
-->
<script lang="ts">
	import { page } from '$app/state';
	import { getBenchmark, getRun } from '#lib/api/client.ts';
	import type { BenchmarkDetail, RunDetail } from '#lib/api/types.ts';
	import { formatProfileValue } from '#lib/format.ts';
	import FlameGraph from '#lib/profile/FlameGraph.svelte';
	import { buildTree, resolveZoom, zoomPath } from '#lib/profile/flame.ts';
	import ProfilePanel from '#lib/profile/ProfilePanel.svelte';
	import { param, setParams, withParams } from '#lib/url.ts';
	import ErrorState from '#lib/ui/ErrorState.svelte';
	import PageHeading from '#lib/ui/PageHeading.svelte';
	import { syntheticProfile } from './synthetic.ts';

	const ref = $derived(param.string(page.url, 'ref', 'latest'));
	const pkg = $derived(param.string(page.url, 'pkg'));
	const name = $derived(param.string(page.url, 'name'));
	const synthetic = $derived(param.number(page.url, 'synthetic', 0));

	let bench = $state.raw<BenchmarkDetail | null>(null);
	let run = $state.raw<RunDetail | null>(null);
	let error = $state<unknown>(null);

	$effect(() => {
		if (synthetic > 0) return;
		const ac = new AbortController();
		error = null;
		const done = (e: unknown) => {
			if (!ac.signal.aborted) error = e;
		};
		if (pkg && name) {
			getBenchmark({ ref }, pkg, name, { signal: ac.signal }).then((b) => (bench = b), done);
		} else {
			getRun({ ref }, { signal: ac.signal }).then((r) => (run = r), done);
		}
		return () => ac.abort();
	});

	const synth = $derived.by(() => {
		if (synthetic <= 0) return null;
		const p = syntheticProfile(synthetic);
		return buildTree(p.functions, p.root);
	});
	const synthZoom = $derived(synth ? resolveZoom(synth, param.string(page.url, 'zoom')) : 0);
</script>

<svelte:head><title>Profile panel · nsop</title></svelte:head>

{#if synth}
	<PageHeading title="Synthetic profile of {synth.size} nodes" />
	<FlameGraph
		tree={synth}
		zoom={synthZoom}
		unit="nanoseconds"
		rootLabel="root · {formatProfileValue(synth.total, 'nanoseconds')} (100%)"
		note="Made-up profile for testing."
		onzoom={(node) => setParams({ zoom: zoomPath(synth, node) || null })}
	/>
{:else if error}
	<ErrorState {error} what="this benchmark" />
{:else if pkg && name}
	{#if bench}
		<ProfilePanel
			run={bench.run}
			previous={bench.previous}
			pkg={bench.pkg}
			name={bench.name}
			types={bench.profiles}
			count={bench.samples}
		/>
	{/if}
{:else if run}
	<PageHeading title="Profiles of {run.run.label}" />
	<ul class="list">
		{#each run.packages as p (p.pkg)}
			{#each p.benchmarks as b (b.name)}
				<li>
					<a
						class="m"
						href={withParams(page.url, { ref: run.run.address, pkg: p.pkg, name: b.name })}
					>
						{p.pkg}
						{b.name}
					</a>
				</li>
			{/each}
		{/each}
	</ul>
{/if}

<style>
	.list {
		font-size: 12px;
		columns: 2 420px;
		padding: 0 16px 0 32px;
	}
</style>
