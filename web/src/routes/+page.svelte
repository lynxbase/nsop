<script lang="ts">
	import { compareUrl } from '#lib/url.ts';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import PageHeading from '#lib/ui/PageHeading.svelte';
</script>

<svelte:head><title>Releases · nsop</title></svelte:head>

<PageHeading
	title="Releases"
	note="Every tag runs the micro benchmarks; JSONBench and ClickBench run on the larger machines after each minor release."
>
	{#snippet actions()}<a class="cta" href={compareUrl({})}>Compare versions</a>{/snippet}
</PageHeading>
<EmptyState title="The releases list is not built yet">
	It will list every release and nightly run with its geomean change and status.
</EmptyState>
