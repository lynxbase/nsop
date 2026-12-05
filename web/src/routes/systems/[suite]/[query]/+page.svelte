<script lang="ts">
	import { page } from '$app/state';
	import { systemsUrl } from '#lib/url.ts';
	import Breadcrumbs from '#lib/ui/Breadcrumbs.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import TitleRow from '#lib/ui/TitleRow.svelte';
	import { suiteLabel } from '../../suites';

	const suite = $derived(page.params.suite ?? '');
	const query = $derived(page.params.query ?? '');
</script>

<svelte:head><title>{suiteLabel(suite)} {query} · nsop</title></svelte:head>

<TitleRow kind="Query" subject="{suiteLabel(suite)} {query}" title="One query, all systems">
	{#snippet actions()}<a class="btn" href={systemsUrl(suite)}>All queries</a>{/snippet}
</TitleRow>
<Breadcrumbs
	items={[
		{ label: 'Systems', href: systemsUrl() },
		{ label: suiteLabel(suite), href: systemsUrl(suite) },
		{ label: query }
	]}
/>
<EmptyState title="The query page is not built yet">
	It will show this query in each system's language with its cold and hot runs.
</EmptyState>
