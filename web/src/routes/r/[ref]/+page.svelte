<script lang="ts">
	import { page } from '$app/state';
	import { csvUrl, rawUrl } from '#lib/api/client.ts';
	import { compareUrl, param, releasesUrl } from '#lib/url.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';

	const ref = $derived(page.params.ref ?? '');
	const tab = $derived(
		param.oneOf(page.url, 'tab', ['all', 'changed', 'faster', 'slower', 'log'] as const, 'all')
	);
</script>

<svelte:head><title>{ref} · nsop</title></svelte:head>

<TitleRow kind="Release" subject={ref} title="Micro benchmarks">
	{#snippet actions()}
		<a class="btn" href={releasesUrl()}>All releases</a>
		<a class="btn" href={compareUrl({ head: ref })}>Compare versions</a>
		<a class="btn" href={rawUrl(ref)}>Download raw output</a>
		<a class="btn" href={csvUrl(ref)}>Download CSV</a>
	{/snippet}
</TitleRow>
<Tabs
	active={tab}
	tabs={[
		{ key: 'all', label: 'All benchmarks' },
		{ key: 'changed', label: 'Changed' },
		{ key: 'faster', label: 'Faster' },
		{ key: 'slower', label: 'Slower' },
		{ key: 'log', label: 'Run log' }
	]}
/>
<EmptyState title="The release page is not built yet">
	It will show the run's metadata, its summary against the previous release and the benchmark table.
</EmptyState>
