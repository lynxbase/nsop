<!--
	A 72 × 16 line of a value across releases ("Last 6 releases"), higher
	values drawn higher, with a dot on the newest value. Missing values break
	the line. The dot is green or red when the newest change is significant.
-->
<script lang="ts">
	interface Props {
		values: (number | null)[];
		/** Colour of the end dot. */
		tone?: 'good' | 'bad' | 'neutral';
	}

	let { values, tone = 'neutral' }: Props = $props();

	const width = 72;
	const height = 16;
	const pad = 2;
	const dotColor = { good: '#137333', bad: '#b3261e', neutral: '#5f6368' };

	const shape = $derived.by(() => {
		const present = values.filter((v): v is number => v !== null);
		if (present.length === 0) return null;
		const min = Math.min(...present);
		const max = Math.max(...present);
		const step = values.length > 1 ? (width - 2 * pad) / (values.length - 1) : 0;
		const x = (i: number) => (values.length > 1 ? pad + i * step : width - pad);
		const y = (v: number) =>
			max === min ? height / 2 : pad + ((max - v) / (max - min)) * (height - 2 * pad);

		const segments: string[] = [];
		let current: string[] = [];
		let end: { x: number; y: number } | null = null;
		values.forEach((v, i) => {
			if (v === null) {
				if (current.length > 1) segments.push(current.join(' '));
				current = [];
				return;
			}
			end = { x: x(i), y: y(v) };
			current.push(`${end.x.toFixed(1)},${end.y.toFixed(1)}`);
		});
		if (current.length > 1) segments.push(current.join(' '));
		return { segments, end: end as { x: number; y: number } | null };
	});
</script>

<svg {width} {height} viewBox="0 0 {width} {height}" aria-hidden="true">
	{#if shape}
		{#each shape.segments as points, i (i)}
			<polyline {points} fill="none" stroke="#5f6368" stroke-width="1"></polyline>
		{/each}
		{#if shape.end}
			<circle cx={shape.end.x.toFixed(1)} cy={shape.end.y.toFixed(1)} r="2" fill={dotColor[tone]}
			></circle>
		{/if}
	{/if}
</svg>

<style>
	svg {
		vertical-align: middle;
	}
</style>
