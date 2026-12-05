<script lang="ts">
	import { page } from '$app/state';
	import { param } from '#lib/url.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import PageHeading from '#lib/ui/PageHeading.svelte';

	const q = $derived(param.string(page.url, 'q'));
</script>

<svelte:head><title>Search · nsop</title></svelte:head>

<PageHeading title="Search" note={q ? `Results for ${q}` : undefined} />
<EmptyState title="Full search results are not built yet">
	Search from the field in the header; press / to focus it.
</EmptyState>
