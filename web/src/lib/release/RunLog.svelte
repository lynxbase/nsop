<!-- Entries of a run log: source, message, time. -->
<script lang="ts">
	import type { LogEntry } from '#lib/api/types.ts';
	import { formatDateTime } from '#lib/format.ts';

	let { entries }: { entries: LogEntry[] } = $props();
</script>

<div class="log">
	{#each entries as e, i (i)}
		<div class="entry">
			<span class="source">{e.source}</span>
			<span class="message">{e.message}</span>
			<time class="muted" datetime={e.time}>{formatDateTime(e.time)}</time>
		</div>
	{/each}
</div>

<style>
	.log {
		border-top: 1px solid #dadce0;
	}
	.entry {
		display: flex;
		gap: 12px;
		padding: 10px 16px;
		border-bottom: 1px solid #f1f3f4;
		font-size: 12px;
	}
	.source {
		font-weight: 500;
		width: 140px;
		flex: none;
		overflow-wrap: anywhere;
	}
	.message {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	time {
		flex: none;
		white-space: nowrap;
	}
	@media (max-width: 600px) {
		.entry {
			flex-wrap: wrap;
			gap: 2px 12px;
		}
		.message {
			flex-basis: 100%;
			order: 1;
		}
	}
</style>
