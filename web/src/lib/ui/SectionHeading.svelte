<!--
	A section title (h2) with a muted note and optional controls on the right.
	The default sits at the page edge (Sub-benchmarks, Run log, Commits in
	...); inline is the heading inside a column (LynxDB on Q2 by release).
-->
<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		title: string;
		note?: string;
		/** Anchor id, for links such as #runlog. */
		id?: string;
		inline?: boolean;
		/** Controls and links after a spacer, on the right. */
		actions?: Snippet;
	}

	let { title, note, id, inline = false, actions }: Props = $props();
</script>

<div class="head" class:inline {id}>
	<h2>{title}</h2>
	{#if note}<span class="note">{note}</span>{/if}
	{#if actions}
		<div class="spacer"></div>
		{@render actions()}
	{/if}
</div>

<style>
	.head {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 14px 16px 8px;
		flex-wrap: wrap;
	}
	.head.inline {
		gap: 8px;
		padding: 0;
		margin-bottom: 6px;
	}
	h2 {
		margin: 0;
		font-size: 14px;
		font-weight: 500;
	}
	.note {
		font-size: 12px;
		color: #5f6368;
	}
</style>
