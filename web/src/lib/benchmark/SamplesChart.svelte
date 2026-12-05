<!--
	The samples of a metric as dots, one row per run: open dots for the base
	run, filled ones for the head, a bar at each median, and one x axis for
	all rows. Drawn one unit per pixel of its box, so text keeps its size.
-->
<script lang="ts">
	import { scaleOf, tickLabels, ticksWithin, type Metric } from './scale.ts';

	interface Row {
		label: string;
		values: number[];
		median: number;
		/** Draws open dots: the run the head is compared with. */
		base: boolean;
	}

	interface Props {
		rows: Row[];
		metric: Metric;
		/** Accessible name of the chart. */
		label: string;
	}

	let { rows, metric, label }: Props = $props();

	const height = 200;
	const top = 10;
	const axisY = 160;
	const labelY = 182;
	/** Width of a character of 12 px Geist Mono. */
	const charWidth = 7.2;
	// The mockup's 420 px wide chart drawn about 1.6 times larger: its dots,
	// strokes and median bars at that size, with text that is not scaled.
	const dotR = 5.5;
	const strokeW = 1.5;
	const barHalf = 16;

	let boxWidth = $state(0);
	const width = $derived(Math.max(280, boxWidth || 640));

	const all = $derived(rows.flatMap((r) => r.values));
	const lo = $derived(Math.min(...all));
	const hi = $derived(Math.max(...all));
	const domain = $derived.by(() => {
		const pad = hi > lo ? (hi - lo) * 0.06 : Math.abs(hi) * 0.01 || 1;
		return [lo - pad, hi + pad];
	});
	/** Samples that are all equal get one tick, at their value. */
	const xTicks = $derived(hi > lo ? ticksWithin(domain[0], domain[1]) : [lo]);
	const xLabels = $derived(
		tickLabels(xTicks, scaleOf(xTicks, metric.unit), metric.suffix, metric.spaced ? ' ' : '')
	);

	const left = $derived(Math.max(...rows.map((r) => r.label.length)) * charWidth + 32);
	const right = $derived(width - 16);
	const x = (v: number) => left + ((v - domain[0]) / (domain[1] - domain[0])) * (right - left);
	const rowY = (i: number) => top + ((i + 0.5) * (axisY - top)) / rows.length;

	/** Tick labels that would overlap the one before are left out. */
	const shown = $derived.by(() => {
		let end = -Infinity;
		return xTicks.map((t, i) => {
			const w = xLabels[i].length * charWidth;
			const start = x(t) - w / 2;
			if (start < end + 8) return false;
			end = start + w;
			return true;
		});
	});
</script>

<div bind:clientWidth={boxWidth}>
	<svg viewBox="0 0 {width} {height}" {width} {height} role="img" aria-label={label}>
		{#each xTicks as t, i (t)}
			<line x1={x(t)} x2={x(t)} y1={top} y2={axisY} stroke="#f1f3f4"></line>
			{#if shown[i]}
				<text x={x(t)} y={labelY} text-anchor="middle" fill="#5f6368">
					{xLabels[i]}
				</text>
			{/if}
		{/each}
		{#each rows as r, i (r.label)}
			{@const cy = rowY(i)}
			<text x={left - 16} y={cy + 4} text-anchor="end" fill="#202124">{r.label}</text>
			{#each r.values as v, j (j)}
				<circle
					cx={x(v)}
					{cy}
					r={dotR}
					fill={r.base ? 'none' : '#1967d2'}
					stroke={r.base ? '#5f6368' : '#1967d2'}
					stroke-width={strokeW}
				></circle>
			{/each}
			<line
				x1={x(r.median)}
				x2={x(r.median)}
				y1={cy - barHalf}
				y2={cy + barHalf}
				stroke="#202124"
				stroke-width="3"
			></line>
		{/each}
	</svg>
</div>

<style>
	div {
		min-width: 0;
	}
	svg {
		display: block;
		max-width: 100%;
	}
	text {
		font-family: 'Geist Mono', monospace;
		font-size: 12px;
	}
</style>
