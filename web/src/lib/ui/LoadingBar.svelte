<!--
	A thin bar across the top of the window while a route or API data loads.
	It appears only after a short delay, so instant (cached) loads do not flash.
-->
<script lang="ts">
	import { navigating } from '$app/state';
	import { loading } from '#lib/loading.svelte.ts';

	/** Shows the bar regardless of loading state; for the kit page. */
	let { active = false }: { active?: boolean } = $props();

	const busy = $derived(active || navigating.to !== null || loading.pending > 0);
	let shown = $state(false);

	$effect(() => {
		if (!busy) {
			shown = false;
			return;
		}
		const t = setTimeout(() => (shown = true), 150);
		return () => clearTimeout(t);
	});
</script>

{#if shown}
	<div class="bar" role="progressbar" aria-label="Loading"><span></span></div>
{/if}

<style>
	.bar {
		position: fixed;
		top: 0;
		left: 0;
		right: 0;
		height: 2px;
		z-index: 100;
		overflow: hidden;
		pointer-events: none;
	}
	span {
		position: absolute;
		top: 0;
		bottom: 0;
		left: 0;
		width: 40%;
		background: #8ab4f8;
		animation: slide 1.1s ease-in-out infinite;
	}
	@keyframes slide {
		from {
			transform: translateX(-100%);
		}
		to {
			transform: translateX(250%);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		span {
			animation: none;
			width: 100%;
			opacity: 0.8;
		}
	}
</style>
