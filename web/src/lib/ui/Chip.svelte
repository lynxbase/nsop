<!--
	A small tinted label. With status, it shows a run status in its colour:
	ok green; partial and queued amber; running blue; failed red. tone sets
	the colour of any other text, and overrides the status colour (Systems
	shows a queued system in grey).
-->
<script lang="ts" module>
	export type ChipTone = 'good' | 'bad' | 'warn' | 'info' | 'neutral';
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { RunStatus } from '#lib/api/types.ts';

	interface Props {
		status?: RunStatus;
		tone?: ChipTone;
		/** Geist instead of Geist Mono, for words such as "Bug fix". */
		sans?: boolean;
		children?: Snippet;
	}

	let { status, tone, sans = false, children }: Props = $props();

	const statusTone: Record<RunStatus, ChipTone> = {
		ok: 'good',
		partial: 'warn',
		queued: 'warn',
		running: 'info',
		failed: 'bad'
	};

	const t = $derived(tone ?? (status ? statusTone[status] : 'neutral'));
</script>

<span class="chip {t}" class:sans>
	{#if children}{@render children()}{:else}{status}{/if}
</span>

<style>
	.good {
		background: #e6f4ea;
		color: #137333;
	}
	.bad {
		background: #fce8e6;
		color: #b3261e;
	}
	.warn {
		background: #fef7e0;
		color: #8c4a00;
	}
	.info {
		background: #e8f0fe;
		color: #174ea6;
	}
	.neutral {
		background: #f1f3f4;
		color: #5f6368;
	}
	.sans {
		font-family: Geist, Arial, sans-serif;
	}
</style>
