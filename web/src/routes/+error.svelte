<script lang="ts">
	import { page } from '$app/state';
	import { releasesUrl } from '#lib/url.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import PageHeading from '#lib/ui/PageHeading.svelte';
</script>

<svelte:head><title>{page.status} · nsop</title></svelte:head>

{#if page.status === 404}
	<PageHeading title="Page not found" />
	<EmptyState title="Nothing lives at {page.url.pathname}">
		{page.error?.message ?? ''} Start from the <a href={releasesUrl()}>list of releases</a>.
	</EmptyState>
{:else}
	<PageHeading title="Something went wrong" />
	<EmptyState title="Error {page.status}">
		{page.error?.message ?? ''} Reload the page or start from the
		<a href={releasesUrl()}>list of releases</a>.
	</EmptyState>
{/if}
