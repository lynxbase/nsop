<script lang="ts">
	import QueryScreen from '#lib/systems/QueryScreen.svelte';
	import SuiteScreen from '#lib/systems/SuiteScreen.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import PageHeading from '#lib/ui/PageHeading.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();
</script>

<svelte:head>
	{#if !data.suites}<title>Systems · nsop</title>{/if}
</svelte:head>

{#if !data.suites || !data.found}
	<PageHeading title="Systems" />
	<EmptyState title="This store has no suite results yet">
		Suites compare a project with other systems on one set of queries. A project declares its
		suites, and they run separately from the micro benchmarks.
		<a href="https://github.com/lynxbase/nsop/blob/main/docs/suites.md">How suites work</a>
	</EmptyState>
{:else if data.query}
	<QueryScreen
		repos={data.suites}
		repo={data.found.repo}
		suite={data.found.suite}
		query={data.query}
	/>
{:else}
	<SuiteScreen repos={data.suites} repo={data.found.repo} suite={data.found.suite} />
{/if}
