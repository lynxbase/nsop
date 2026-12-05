<!--
	A metric of one benchmark by release: a line through the medians with the
	95% confidence interval as a whisker at each point, the y axis from zero,
	and a dashed marker with a label at each step. Runs are evenly spaced; a
	run without the metric leaves a gap. A single run is drawn in the middle
	with a note. Each point is a link to the
	benchmark in that run and shows the run, median and interval on hover and
	focus. The chart is drawn one unit per pixel of its box, so text keeps its
	size at any width.
-->
<script lang="ts">
	import type { RunRef } from '#lib/api/types.ts';
	import { axisLabels, formatValue, scaleOf, shownLabels, ticks, type Metric } from './scale.ts';

	interface Point {
		run: RunRef;
		/** null where the run does not have the metric. */
		value: { median: number; lo: number; hi: number } | null;
		href: string;
	}

	interface Step {
		/** Index of the point where the new level starts. */
		at: number;
		/** The change in percent; the larger one keeps its label in a collision. */
		pct: number;
		text: string;
		href: string;
		/** Longer text for the tooltip of the label. */
		title: string;
	}

	interface Props {
		points: Point[];
		steps: Step[];
		metric: Metric;
		/** Accessible name of the chart. */
		label: string;
	}

	let { points, steps, metric, label }: Props = $props();

	const height = 200;
	const top = 12;
	const zeroY = 172;
	const labelY = 192;
	/** Width of a character of 12 px Geist Mono, and about that of Geist. */
	const charWidth = 7.2;

	let boxWidth = $state(0);
	const width = $derived(Math.max(280, boxWidth || 640));

	const values = $derived(points.flatMap((p) => (p.value ? [p.value.hi, p.value.median] : [])));
	const yTicks = $derived(ticks(0, Math.max(0, ...values), 5));
	const yMax = $derived(yTicks[yTicks.length - 1] || 1);
	const yLabels = $derived(axisLabels(yTicks, metric));
	const left = $derived(Math.max(32, ...yLabels.map((l) => l.length * charWidth)) + 12);
	const right = $derived(width - 8);
	const lastX = $derived(width - 16);
	const step = $derived(points.length > 1 ? (lastX - left) / (points.length - 1) : 0);

	/** Step labels share one line above the plot, so the line never crosses them. */
	const plotTop = $derived(top + (steps.length > 0 ? 14 : 0));
	const x = (i: number) => (points.length > 1 ? left + i * step : (left + lastX) / 2);
	const y = (v: number) => zeroY - (v / yMax) * (zeroY - plotTop);

	/** Runs of consecutive points with a value, each drawn as one polyline. */
	const segments = $derived.by(() => {
		const out: string[] = [];
		let current: string[] = [];
		points.forEach((p, i) => {
			if (!p.value) {
				if (current.length > 1) out.push(current.join(' '));
				current = [];
				return;
			}
			current.push(`${x(i).toFixed(1)},${y(p.value.median).toFixed(1)}`);
		});
		if (current.length > 1) out.push(current.join(' '));
		return out;
	});

	const xLabels = $derived.by(() => {
		const widest = Math.max(...points.map((p) => p.run.label.length)) * charWidth;
		const shown = shownLabels(points.length, step, widest);
		return points.map((p, i) => {
			const w = p.run.label.length * charWidth;
			// Labels at the ends stay inside the chart.
			const cx = Math.min(Math.max(x(i), w / 2), width - w / 2);
			return { text: p.run.label, x: cx, shown: shown[i] };
		});
	});

	/**
	 * Every step keeps its dashed marker; the labels share one line. Taking
	 * the steps from the largest change down, a label goes beside its marker
	 * on the side with more room up to the chart's edge or the next marker,
	 * cut to that room, or on the other side when the first collides with a
	 * label already placed; when both sides do, it is left out, and its
	 * marker's tooltip still tells the change. So no two labels overlap or
	 * cross a marker, and a label is left out only for a larger change.
	 */
	const stepMarks = $derived.by(() => {
		const sansWidth = charWidth - 0.6;
		const placed: [number, number][] = [];
		const free = (a: number, b: number) => placed.every(([c, d]) => b + 8 <= c || a >= d + 8);
		const marks = steps.map((s) => ({ ...s, x: x(s.at), toLeft: false, label: '' }));
		const byChange = [...marks].sort((a, b) => Math.abs(b.pct) - Math.abs(a.pct));
		const xs = marks.map((m) => m.x);
		for (const m of byChange) {
			const before = Math.max(left, ...xs.filter((v) => v < m.x).map((v) => v + 4));
			const after = Math.min(right, ...xs.filter((v) => v > m.x).map((v) => v - 4));
			const preferLeft = m.x - before > after - m.x;
			for (const toLeft of [preferLeft, !preferLeft]) {
				const room = toLeft ? m.x - 6 - before : after - m.x - 6;
				const fits = Math.floor(room / sansWidth);
				if (fits < 8) continue;
				const text = m.text.length > fits ? m.text.slice(0, fits - 1) + '…' : m.text;
				const w = text.length * sansWidth;
				const [a, b] = toLeft ? [m.x - 6 - w, m.x - 6] : [m.x + 6, m.x + 6 + w];
				if (!free(a, b)) continue;
				placed.push([a, b]);
				m.toLeft = toLeft;
				m.label = text;
				break;
			}
		}
		return marks;
	});

	let hover: number | null = $state(null);
	const tip = $derived.by(() => {
		if (hover === null) return null;
		const p = points[hover];
		if (!p?.value) return null;
		const { median, lo, hi } = p.value;
		const s = scaleOf([lo, median, hi], metric.unit);
		return {
			run: p.run.label,
			median: formatValue(median, metric, s),
			interval: `${formatValue(lo, metric, s)} to ${formatValue(hi, metric, s)}`,
			x: x(hover),
			y: y(median)
		};
	});
</script>

<div class="chart" bind:clientWidth={boxWidth}>
	<svg viewBox="0 0 {width} {height}" {width} {height} role="img" aria-label={label}>
		{#each yTicks as t, i (t)}
			<line x1={left} x2={right} y1={y(t)} y2={y(t)} stroke="#f1f3f4"></line>
			<text x={left - 6} y={y(t) + 4} text-anchor="end" class="mono" fill="#5f6368">
				{yLabels[i]}
			</text>
		{/each}
		{#each stepMarks as s (s.at)}
			<line x1={s.x} x2={s.x} y1={top} y2={zeroY} stroke="#5f6368" stroke-dasharray="3 3">
				<title>{s.title}</title>
			</line>
			{#if s.label}
				<a href={s.href} class="step">
					<title>{s.title}</title>
					<text
						x={s.toLeft ? s.x - 6 : s.x + 6}
						y={top + 4}
						text-anchor={s.toLeft ? 'end' : 'start'}
						class="sans"
						fill="#202124"
					>
						{s.label}
					</text>
				</a>
			{/if}
		{/each}
		{#each segments as pts, i (i)}
			<polyline points={pts} fill="none" stroke="#1967d2" stroke-width="1.5"></polyline>
		{/each}
		{#each points as p, i (p.run.id)}
			{#if p.value}
				{@const px = x(i)}
				<line x1={px} x2={px} y1={y(p.value.lo)} y2={y(p.value.hi)} stroke="#1967d2"></line>
				<line x1={px - 3} x2={px + 3} y1={y(p.value.lo)} y2={y(p.value.lo)} stroke="#1967d2"></line>
				<line x1={px - 3} x2={px + 3} y1={y(p.value.hi)} y2={y(p.value.hi)} stroke="#1967d2"></line>
				<a
					href={p.href}
					class="point"
					aria-label="{p.run.label}: {formatValue(p.value.median, metric)}"
					onpointerenter={() => (hover = i)}
					onpointerleave={() => (hover = null)}
					onfocus={() => (hover = i)}
					onblur={() => (hover = null)}
				>
					<circle cx={px} cy={y(p.value.median)} r="10" fill="transparent"></circle>
					<circle
						cx={px}
						cy={y(p.value.median)}
						r={hover === i ? 4.5 : 3}
						fill="#1967d2"
						class="dot"
					></circle>
				</a>
			{/if}
		{/each}
		{#if points.length === 1}
			<text x={left + 8} y={zeroY - 8} class="sans" fill="#5f6368">one run so far</text>
		{/if}
		{#each xLabels as l, i (i)}
			{#if l.shown}
				<text x={l.x} y={labelY} text-anchor="middle" class="mono" fill="#5f6368">{l.text}</text>
			{/if}
		{/each}
	</svg>
	{#if tip}
		<div
			class="tip"
			style:left="{Math.min(Math.max(tip.x, 90), width - 90)}px"
			style:top="{tip.y - 10}px"
			role="status"
		>
			<div class="m run">{tip.run}</div>
			<div><span class="m">{tip.median}</span> <span class="muted">median</span></div>
			<div><span class="m">{tip.interval}</span> <span class="muted">95% CI</span></div>
		</div>
	{/if}
</div>

<style>
	.chart {
		position: relative;
		min-width: 0;
	}
	svg {
		display: block;
		max-width: 100%;
		overflow: visible;
	}
	text {
		font-size: 12px;
	}
	.mono {
		font-family: 'Geist Mono', monospace;
	}
	.sans {
		font-family: Geist, sans-serif;
	}
	.point {
		cursor: pointer;
		outline: none;
	}
	.point:focus-visible .dot {
		stroke: #174ea6;
		stroke-width: 2;
	}
	.step text {
		fill: #202124;
	}
	.step:hover text,
	.step:focus-visible text {
		fill: #1967d2;
		text-decoration: underline;
	}
	.tip {
		position: absolute;
		transform: translate(-50%, -100%);
		background: #ffffff;
		border: 1px solid #dadce0;
		border-radius: 4px;
		box-shadow: 0 2px 6px rgba(60, 64, 67, 0.25);
		padding: 6px 8px;
		font-size: 12px;
		line-height: 17px;
		white-space: nowrap;
		pointer-events: none;
		z-index: 2;
	}
	.run {
		font-weight: 500;
	}
</style>
