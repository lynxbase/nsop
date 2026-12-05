<!--
	A line chart of one value by release, oldest on the left, with the value
	over each point and an optional dashed reference line (the fastest
	system).
-->
<script lang="ts">
	import { niceTicks } from './compute.ts';

	interface Props {
		points: { label: string; value: number }[];
		reference: { label: string; value: number } | null;
		/** Text of a point's value and of the reference: "2.904s". */
		format: (v: number) => string;
		/** Text of an axis tick: "2.5s". */
		tick: (v: number) => string;
		label: string;
	}

	let { points, reference, format, tick, label }: Props = $props();

	// The chart is drawn 600 units wide and scaled to its column, as in the
	// mockup; a column narrower than that gets one unit per pixel, so the
	// labels keep their size on phones.
	let columnWidth = $state(0);
	const width = $derived(columnWidth > 0 && columnWidth < 600 ? columnWidth : 600);
	const height = 190;
	const left = 44;
	const right = $derived(width - 8);
	/** x of the last point; the grid runs on past it to the right. */
	const lastX = $derived(width - 24);
	const zeroY = 162;
	const topY = 14;

	const ticks = $derived(niceTicks(Math.max(...points.map((p) => p.value), reference?.value ?? 0)));
	const max = $derived(ticks[ticks.length - 1]);
	const y = (v: number) => zeroY - (v / max) * (zeroY - topY);
	const xs = $derived(
		points.map((_, i) =>
			points.length > 1 ? left + (i * (lastX - left)) / (points.length - 1) : left
		)
	);
</script>

<div bind:clientWidth={columnWidth}>
	<svg viewBox="0 0 {width} {height}" width="100%" role="img" aria-label={label}>
		{#each ticks as t (t)}
			<line x1={left} x2={right} y1={y(t)} y2={y(t)} stroke="#f1f3f4"></line>
			<text x="38" y={y(t) + 3} text-anchor="end" class="mono" fill="#5f6368">{tick(t)}</text>
		{/each}
		{#if reference}
			<line
				x1={left}
				x2={right}
				y1={y(reference.value)}
				y2={y(reference.value)}
				stroke="#b06000"
				stroke-dasharray="4 3"
			></line>
			<text x={width - 10} y={y(reference.value) - 5} text-anchor="end" class="sans" fill="#b06000">
				{`${reference.label} ${format(reference.value)}`}
			</text>
		{/if}
		<polyline
			points={points.map((p, i) => `${xs[i]},${y(p.value)}`).join(' ')}
			fill="none"
			stroke="#1967d2"
			stroke-width="1.5"
		></polyline>
		{#each points as p, i (p.label)}
			<circle cx={xs[i]} cy={y(p.value)} r="3" fill="#1967d2"></circle>
			<!-- The first value starts at its point, clear of the axis labels. -->
			<text
				x={i === 0 ? xs[i] - 3 : xs[i]}
				y={y(p.value) - 8}
				text-anchor={i === 0 ? 'start' : 'middle'}
				class="mono"
				fill="#202124"
			>
				{format(p.value)}
			</text>
			<text x={xs[i]} y="182" text-anchor="middle" class="mono" fill="#5f6368">{p.label}</text>
		{/each}
	</svg>
</div>

<style>
	svg {
		overflow: visible;
	}
	text {
		font-size: 11px;
	}
	.mono {
		font-family: 'Geist Mono', monospace;
	}
	.sans {
		font-family: Geist, sans-serif;
	}
</style>
