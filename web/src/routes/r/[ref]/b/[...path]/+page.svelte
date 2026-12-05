<script lang="ts">
	import { page } from '$app/state';
	import { benchmarkUrl, compareUrl, param, releasesUrl, releaseUrl } from '#lib/url.ts';
	import Breadcrumbs from '#lib/ui/Breadcrumbs.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Tabs from '#lib/ui/Tabs.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const tab = $derived(
		param.oneOf(page.url, 'tab', ['overview', 'profile', 'output'] as const, 'overview')
	);
	const parts = $derived(data.name.split('/'));
</script>

<svelte:head><title>{data.name} · {data.ref} · nsop</title></svelte:head>

<TitleRow kind="Benchmark" subject={data.ref} title={data.name} mono suffix={data.pkg}>
	{#snippet actions()}
		<a class="btn" href={compareUrl({ head: data.ref })}>Compare versions</a>
	{/snippet}
</TitleRow>
<Breadcrumbs
	padding="10px 16px 0"
	items={[
		{ label: 'Releases', href: releasesUrl() },
		{ label: data.ref, href: releaseUrl(data.ref) },
		{ label: data.pkg, href: releaseUrl(data.ref, { pkg: data.pkg }), mono: true },
		...parts.map((p, i) => ({
			label: p,
			href: benchmarkUrl(data.ref, data.pkg, parts.slice(0, i + 1).join('/')),
			mono: true
		}))
	]}
/>
<Tabs
	active={tab}
	tabs={[
		{ key: 'overview', label: 'Overview' },
		{ key: 'profile', label: 'CPU profile' },
		{ key: 'output', label: 'Output and source' }
	]}
/>
<EmptyState title="The benchmark page is not built yet">
	It will show the history, the CPU profile, the go test output and the source of this benchmark.
</EmptyState>
