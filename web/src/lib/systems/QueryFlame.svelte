<!--
	A top-down flame graph of a query's CPU profile: one 21 px row per call
	depth, each frame as wide as its share of the total, coloured by package,
	with its name and percentage. A frame with a source link opens it.
-->
<script lang="ts">
	import type { FlameNode, ProfileFunction } from '#lib/api/types.ts';

	interface Props {
		functions: ProfileFunction[];
		root: FlameNode;
		/** The value that is 100% wide. */
		total: number;
		/** Text after "root · " in the root frame: "2.90s wall, 71.4s CPU". */
		note?: string;
	}

	let { functions, root, total, note }: Props = $props();

	interface Frame {
		key: string;
		label: string;
		left: number;
		width: number;
		depth: number;
		color: string;
		href: string | null;
	}

	const rowHeight = 22;

	// Packages of the LynxDB query path in the colours of the mockups; any
	// other package takes one of the same tints by its name.
	const pkgColors: Record<string, string> = {
		exec: '#f6c9c4',
		part: '#fde2a0',
		lz4: '#fde2a0',
		tokenfilter: '#c6dafc',
		vec: '#c8e6c9'
	};
	const tints = ['#f6c9c4', '#fde2a0', '#c6dafc', '#c8e6c9', '#e1d5f5'];
	const stdColor = '#e6e1d8';
	const rootColor = '#d2d6dc';

	function colorOf(f: ProfileFunction): string {
		if (f.origin === 'std') return stdColor;
		const known = pkgColors[f.pkg];
		if (known) return known;
		let h = 0;
		for (const ch of f.pkg) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
		return tints[h % tints.length];
	}

	function pct(v: number): string {
		return v === total ? '100%' : `${((v / total) * 100).toFixed(1)}%`;
	}

	const frames = $derived.by(() => {
		const out: Frame[] = [];
		function walk(n: FlameNode, left: number, depth: number, path: string) {
			const f = n.f >= 0 ? functions[n.f] : null;
			const name = f ? f.short : note ? `root · ${note}` : 'root';
			out.push({
				key: path,
				label: `${name} ${pct(n.v)}`,
				left: (left / total) * 100,
				width: (n.v / total) * 100,
				depth,
				color: f ? colorOf(f) : rootColor,
				href: f?.link?.url ?? null
			});
			let x = left;
			n.c?.forEach((c, i) => {
				walk(c, x, depth + 1, `${path}.${i}`);
				x += c.v;
			});
		}
		walk(root, 0, 0, '0');
		return out;
	});

	const depth = $derived(Math.max(...frames.map((f) => f.depth)) + 1);
</script>

<div class="flame" style:height="{depth * rowHeight + 4}px">
	{#each frames as fr (fr.key)}
		{#if fr.href}
			<a
				class="frame blk"
				href={fr.href}
				title={fr.label}
				style:left="{fr.left}%"
				style:width="calc({fr.width}% - 1px)"
				style:top="{fr.depth * rowHeight}px"
				style:background={fr.color}
			>
				{fr.label}
			</a>
		{:else}
			<div
				class="frame"
				title={fr.label}
				style:left="{fr.left}%"
				style:width="calc({fr.width}% - 1px)"
				style:top="{fr.depth * rowHeight}px"
				style:background={fr.color}
			>
				{fr.label}
			</div>
		{/if}
	{/each}
</div>

<style>
	.flame {
		position: relative;
	}
	.frame {
		position: absolute;
		height: 21px;
		font:
			12px 'Geist Mono',
			monospace;
		line-height: 21px;
		padding: 0 4px;
		box-sizing: border-box;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		color: #202124;
	}
	a.frame:hover {
		color: #202124;
		filter: brightness(0.95);
	}
</style>
