<!-- One label and value of a MetaList. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let { label, children }: { label: string; children: Snippet } = $props();
</script>

<div class="label">{label}</div>
<div class="value">{@render children()}</div>

<style>
	.label {
		color: #5f6368;
	}
	.value {
		overflow-wrap: anywhere;
	}
</style>
