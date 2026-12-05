<!--
	What a page or section shows when it has nothing to list: a short title
	and, as children, one line on why and what to do.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let { title, children }: { title: string; children?: Snippet } = $props();
</script>

<div class="empty">
	<div class="title">{title}</div>
	{#if children}<div class="text">{@render children()}</div>{/if}
</div>

<style>
	.empty {
		padding: 32px 16px;
	}
	.title {
		font-size: 14px;
		font-weight: 500;
	}
	.text {
		margin-top: 6px;
		font-size: 12px;
		color: #5f6368;
		max-width: 640px;
	}
</style>
