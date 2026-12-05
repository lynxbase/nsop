<!--
	The label and value grid of a meta block (Release, Commit, Go, CPU, ...).
	Children are MetaItem elements.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let { children }: { children: Snippet } = $props();
</script>

<div class="meta">{@render children()}</div>

<style>
	.meta {
		display: grid;
		grid-template-columns: 120px minmax(0, 1fr);
		gap: 5px 12px;
		font-size: 12px;
		align-content: start;
	}
	@media (max-width: 400px) {
		.meta {
			grid-template-columns: 96px minmax(0, 1fr);
		}
	}
</style>
