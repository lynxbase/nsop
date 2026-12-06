<!--
	A line chart of one value by release, oldest on the left, with the value
	over each point and an optional dashed reference line (the fastest
	system).
-->
<script lang="ts">
	import { clearPlace, niceTicks, type Box } from './view.ts';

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

	// Text widths are estimated from the 11-unit font: Geist Mono is 6.6 units a
	// character, Geist about 6. Labels are 9 units above their baseline and 2 below.
	const monoWidth = 6.6;
	const sansWidth = 6;
	/** The lowest baseline a label may take: above the release names under the axis. */
	const lowestBaseline = 172;

	/** Where each point's value is written, as in the markup below. */
	const valueBoxes = $derived(
		points.map((p, i): Box => {
			const w = format(p.value).length * monoWidth;
			const x0 = i === 0 ? xs[i] - 3 : xs[i] - w / 2;
			const base = y(p.value) - 8;
			return { x0, x1: x0 + w, y0: base - 9, y1: base + 2 };
		})
	);
	/** The points and the line between them, as small boxes every few units. */
	const lineBoxes = $derived(
		points.flatMap((p, i): Box[] => {
			const dot = { x0: xs[i] - 4, x1: xs[i] + 4, y0: y(p.value) - 4, y1: y(p.value) + 4 };
			if (i === 0) return [dot];
			const [xa, ya, xb, yb] = [xs[i - 1], y(points[i - 1].value), xs[i], y(p.value)];
			const steps = Math.max(1, Math.ceil((xb - xa) / 4));
			const along = Array.from({ length: steps }, (_, k) => {
				const t = k / steps;
				const [px, py] = [xa + t * (xb - xa), ya + t * (yb - ya)];
				return { x0: px - 1, x1: px + 1, y0: py - 1, y1: py + 1 };
			});
			return [dot, ...along];
		})
	);

	/**
	 * The reference label at the right end above its line, else below it, else
	 * the same at the left end: the first place clear of the point values and
	 * the line.
	 */
	const referencePlace = $derived.by(() => {
		if (!reference) return null;
		const text = `${reference.label} ${format(reference.value)}`;
		const w = text.length * sansWidth;
		const ry = y(reference.value);
		const places = [
			{ anchor: 'end', x: width - 10, base: ry - 5 },
			{ anchor: 'end', x: width - 10, base: ry + 13 },
			{ anchor: 'start', x: left + 4, base: ry - 5 },
			{ anchor: 'start', x: left + 4, base: ry + 13 }
		].filter((p) => p.base <= lowestBaseline);
		const boxes = places.map((p): Box => ({
			x0: p.anchor === 'end' ? p.x - w : p.x,
			x1: p.anchor === 'end' ? p.x : p.x + w,
			y0: p.base - 9,
			y1: p.base + 2
		}));
		const place = places[clearPlace(boxes, [...valueBoxes, ...lineBoxes])];
		return { ...place, text };
	});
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
			{#if referencePlace}
				<text
					x={referencePlace.x}
					y={referencePlace.base}
					text-anchor={referencePlace.anchor === 'end' ? 'end' : 'start'}
					class="sans"
					fill="#b06000"
				>
					{referencePlace.text}
				</text>
			{/if}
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
