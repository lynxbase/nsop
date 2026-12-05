<!--
	Releases › 26.12.2.9 › pkg/colstore/tokenfilter › BenchmarkPhrase › phrase.
	The last item is the current page and is not a link.
-->
<script lang="ts">
	interface Crumb {
		label: string;
		href?: string;
		/** Monospace, for packages and benchmark names. */
		mono?: boolean;
	}

	interface Props {
		items: Crumb[];
		/** Overrides the padding (10px 16px); the Benchmark page uses 10px 16px 0. */
		padding?: string;
	}

	let { items, padding }: Props = $props();
</script>

<nav aria-label="Breadcrumb" style:padding>
	{#each items as c, i (i)}
		{#if i > 0}<span class="sep" aria-hidden="true">›</span>{/if}
		{#if c.href && i < items.length - 1}
			<a class:m={c.mono} href={c.href}>{c.label}</a>
		{:else}
			<span class:m={c.mono} aria-current={i === items.length - 1 ? 'page' : undefined}>
				{c.label}
			</span>
		{/if}
	{/each}
</nav>

<style>
	nav {
		display: flex;
		align-items: center;
		gap: 6px;
		padding: 10px 16px;
		font-size: 12px;
		flex-wrap: wrap;
	}
	/* The global rule drops the link underline inside nav; breadcrumbs keep it. */
	nav a {
		background-image: linear-gradient(currentColor, currentColor);
		overflow-wrap: anywhere;
	}
	.sep {
		color: #5f6368;
	}
</style>
