<!--
	The samples of one row on a shared scale: base as open grey dots above,
	head as filled blue dots below.
-->
<script lang="ts">
	let { base, head }: { base: number[]; head: number[] } = $props();

	const width = 96;
	const pad = 4;

	const xs = $derived.by(() => {
		const all = [...base, ...head];
		const min = Math.min(...all);
		const span = Math.max(...all) - min;
		const x = (v: number) =>
			(span > 0 ? pad + ((v - min) / span) * (width - 2 * pad) : width / 2).toFixed(1);
		return { base: base.map(x), head: head.map(x) };
	});
</script>

<svg
	{width}
	height="14"
	viewBox="0 0 {width} 14"
	role="img"
	aria-label="{base.length} base samples above, {head.length} head samples below"
>
	{#each xs.base as cx, i (i)}<circle {cx} cy="4" r="2" fill="none" stroke="#80868b"
		></circle>{/each}
	{#each xs.head as cx, i (i)}<circle {cx} cy="10" r="2" fill="#1967d2"></circle>{/each}
</svg>
