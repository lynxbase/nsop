<!--
	A change against base: "-1.8%" on green when it is an improvement, "+0.6%"
	on red when it is a regression, a grey "~" when it is not significant.
-->
<script lang="ts">
	import type { Delta } from '#lib/api/types.ts';
	import { formatDelta } from '#lib/format.ts';
	import Chip from './Chip.svelte';

	interface Props {
		delta: Delta | null;
		/** True for B/s and other units where a larger value is better. */
		higherIsBetter?: boolean;
		/** Text when there is no delta (a new benchmark, no previous run). */
		empty?: string;
	}

	let { delta, higherIsBetter = false, empty = 'n/a' }: Props = $props();

	const better = $derived(delta !== null && (higherIsBetter ? delta.pct > 0 : delta.pct < 0));
</script>

{#if delta === null}
	<span class="muted">{empty}</span>
{:else if !delta.significant}
	<span class="muted" title="No significant change ({formatDelta(delta.pct)})">~</span>
{:else}
	<Chip tone={better ? 'good' : 'bad'}>{formatDelta(delta.pct)}</Chip>
{/if}
