<!--
	A change against base: "-1.8%" on green when it is an improvement, "+0.6%"
	on red when it is a regression, a grey "~" when it is not significant,
	"?" when the base is zero and no percentage exists.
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
		/** Shows a significant change in grey, for runs of two machines, which no change makes better or worse. */
		neutral?: boolean;
	}

	let { delta, higherIsBetter = false, empty = 'n/a', neutral = false }: Props = $props();

	const pct = $derived(delta?.pct ?? null);
	const better = $derived(pct !== null && (higherIsBetter ? pct > 0 : pct < 0));
</script>

{#if delta === null}
	<span class="muted">{empty}</span>
{:else if !delta.significant}
	<span
		class="muted"
		title={pct === null ? 'No significant change' : `No significant change (${formatDelta(pct)})`}
	>
		~
	</span>
{:else if pct === null}
	<span class="muted" title="Significant change from a base of zero">?</span>
{:else}
	<Chip tone={neutral ? 'neutral' : better ? 'good' : 'bad'}>{formatDelta(pct)}</Chip>
{/if}
