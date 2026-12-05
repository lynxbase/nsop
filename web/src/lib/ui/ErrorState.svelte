<!--
	A failed load: the HTTP status, the server's message and Try again.
-->
<script lang="ts">
	import { ApiError } from '#lib/api/client.ts';
	import Chip from './Chip.svelte';

	interface Props {
		error: unknown;
		/** What failed to load, for the title: "this release". */
		what?: string;
		onretry?: () => void;
	}

	let { error, what = 'this page', onretry }: Props = $props();

	const status = $derived(error instanceof ApiError ? error.status : null);
	const title = $derived(
		status === 404
			? `Could not find ${what}`
			: status === 0
				? 'The server did not answer'
				: `Could not load ${what}`
	);
	const message = $derived(error instanceof Error ? error.message : String(error));
</script>

<div class="error" role="alert">
	<div class="title">
		{#if status}<Chip tone="bad">{status}</Chip>{/if}
		<span>{title}</span>
	</div>
	<div class="text m">{message}</div>
	{#if onretry}<button type="button" class="btn retry" onclick={onretry}>Try again</button>{/if}
</div>

<style>
	.error {
		padding: 32px 16px;
	}
	.title {
		display: flex;
		align-items: center;
		gap: 8px;
		font-size: 14px;
		font-weight: 500;
	}
	.text {
		margin-top: 6px;
		font-size: 12px;
		color: #5f6368;
		max-width: 640px;
		overflow-wrap: anywhere;
	}
	.retry {
		margin: 8px 0 0 -6px;
	}
</style>
