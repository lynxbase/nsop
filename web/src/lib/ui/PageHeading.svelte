<!--
	The page title of the start page ("Releases") with its note and an action
	on the right, set as the titles of TitleRow; deeper pages use TitleRow.
-->
<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		title: string;
		note?: string;
		actions?: Snippet;
	}

	let { title, note, actions }: Props = $props();
</script>

<div class="head">
	<h1>{title}</h1>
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
		padding: 14px 16px 10px;
		flex-wrap: wrap;
	}
	h1 {
		margin: 0;
		font-size: 14px;
		font-weight: 600;
	}
	.note {
		font-size: 12px;
		color: #5f6368;
	}
</style>
