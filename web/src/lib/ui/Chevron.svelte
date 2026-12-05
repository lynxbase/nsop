<!--
	size 10 is the arrow of a .sel dropdown; size 12 is the collapse arrow of
	a table group row (down when open, right when collapsed).
-->
<script lang="ts">
	let { size = 10, dir = 'down' }: { size?: 10 | 12; dir?: 'down' | 'right' | 'up' } = $props();

	const paths = {
		10: { down: 'M2 3.5 5 6.5 8 3.5', up: 'M2 6.5 5 3.5 8 6.5', right: 'M3.5 2 6.5 5 3.5 8' },
		12: { down: 'M3 4.5 6 7.5 9 4.5', up: 'M3 7.5 6 4.5 9 7.5', right: 'M4.5 3 7.5 6 4.5 9' }
	};
</script>

<svg width={size} height={size} viewBox="0 0 {size} {size}" aria-hidden="true">
	<path d={paths[size][dir]} fill="none" stroke="currentColor" stroke-width="1.5"></path>
</svg>
