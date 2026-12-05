<!--
	A top-down flame graph of a FlameTree: the root on top, callees below,
	each frame as wide as its value, coloured by package, or in a diff by its
	change against base. Click zooms a frame to the full width, Alt-click opens
	its source; the graph is focusable and the arrow keys walk the frames.
	A zoom animates as one transform of the layer of frames, from where the
	new layout's frames were in the old one, so the browser lays the frames
	out once per zoom and not in every animation frame.
-->
<script module lang="ts">
	let nextId = 0;
</script>

<script lang="ts">
	import { formatDelta, formatPct, formatProfileValue } from '#lib/format.ts';
	import {
		changeColor,
		changeLevel,
		ghostColor,
		layout,
		lessColors,
		moreColors,
		packageColors,
		rootColor,
		sameColor,
		type FlameTree,
		type Frame
	} from './flame.ts';

	interface Props {
		tree: FlameTree;
		/** The node that spans the full width. */
		zoom: number;
		/** Sample unit of the values: "nanoseconds", "bytes" or "count". */
		unit: string;
		/** Text of the root frame: "root · 12.41s (100%)". */
		rootLabel: string;
		/** 1 for each function that matches the search; null without a search. */
		match?: Uint8Array | null;
		/** Function index whose frames are marked; -1 for none. */
		selected?: number;
		/** Colour by change against base; tree must hold base values. */
		diff?: { head: string; base: string; sampleNs: number | null } | null;
		/** The line at the right of the legend. */
		note?: string;
		/** A frame was picked: zoom to it, and select its function when select is true. */
		onzoom: (node: number, select: boolean) => void;
	}

	let {
		tree,
		zoom,
		unit,
		rootLabel,
		match = null,
		selected = -1,
		diff = null,
		note = '',
		onzoom
	}: Props = $props();

	const rowHeight = 22;
	/** Frames narrower than this have no label. */
	const labelPx = 30;
	const otherColor = '#dadce0';
	const uid = `fg${nextId++}`;

	let width = $state(0);
	let layer: HTMLDivElement | undefined = $state();

	const lay = $derived(width > 0 ? layout(tree, zoom, width) : null);
	const byKey = $derived(new Map(lay?.frames.map((f) => [f.key, f]) ?? []));
	const colors = $derived(packageColors(tree));
	const pxPerValue = $derived(width / (tree.value[zoom] || 1));
	const x0 = $derived(tree.start[zoom] / (tree.total || 1));
	const x1 = $derived((tree.start[zoom] + tree.value[zoom]) / (tree.total || 1));

	/** Packages the legend names, the heaviest; the rest are in the title of "+N more". */
	const legendShown = 10;
	const legend = $derived.by(() => {
		if (!lay) return [];
		const fnOfPkg = new Map<string, number>();
		tree.functions.forEach((f, i) => {
			if (!fnOfPkg.has(f.pkg)) fnOfPkg.set(f.pkg, i);
		});
		return lay.packages.map((pkg) => ({ pkg, color: colors[fnOfPkg.get(pkg)!] }));
	});

	const fmt = (v: number) => formatProfileValue(v, unit);
	const pctOf = (v: number, of: number) => (of > 0 ? formatPct((v / of) * 100) : '0%');

	function fnName(node: number): string {
		const f = tree.fn[node];
		return f < 0 ? 'root' : tree.functions[f].short;
	}

	function colorOf(fr: Frame): string {
		if (fr.kind === 'other') return otherColor;
		if (fr.kind === 'ghost') return ghostColor;
		if (diff && tree.baseValue) {
			const total = tree.total;
			return changeColor(
				changeLevel(tree.value[fr.node], tree.baseValue[fr.node], {
					sampleNs: diff.sampleNs,
					total
				})
			);
		}
		return fr.node === 0 ? rootColor : colors[tree.fn[fr.node]];
	}

	function labelOf(fr: Frame): string {
		if (fr.kind === 'other' || fr.kind === 'ghost') return '';
		if (fr.kind === 'node' && tree.value[fr.node] * pxPerValue < labelPx) return '';
		return fr.node === 0 ? rootLabel : fnName(fr.node);
	}

	function ariaOf(fr: Frame): string {
		if (fr.kind === 'other') return `${fr.count} more functions, ${fmt(fr.value)}`;
		if (fr.kind === 'ghost') {
			return fr.count > 1
				? `${fr.count} functions only in ${diff?.base}, ${fmt(fr.value)}`
				: `${fnName(fr.node)}, only in ${diff?.base}, ${fmt(fr.value)}`;
		}
		const v = tree.value[fr.node];
		const name = fr.node === 0 ? 'root' : fnName(fr.node);
		return `${name}, ${fmt(v)}, ${pctOf(v, tree.total)}, self ${fmt(tree.self[fr.node])}`;
	}

	function hrefOf(fr: Frame): string | undefined {
		if (fr.kind !== 'node' && fr.kind !== 'ancestor') return undefined;
		const f = tree.fn[fr.node];
		return (f >= 0 && tree.functions[f].link?.url) || undefined;
	}

	const isHit = (fr: Frame) =>
		match !== null &&
		(fr.kind === 'node' || fr.kind === 'ancestor') &&
		fr.node > 0 &&
		match[tree.fn[fr.node]] === 1;

	const isSel = (fr: Frame) =>
		selected >= 0 &&
		(fr.kind === 'node' || fr.kind === 'ancestor') &&
		tree.fn[fr.node] === selected;

	interface Item {
		key: number;
		cls: string;
		style: string;
		label: string;
		aria: string;
		href: string | undefined;
		ancestor: boolean;
	}

	// Accessible names do not change with the zoom; kept per tree.
	const ariaCache = $derived.by(() => {
		void tree;
		void diff;
		return new Map<number, string>();
	});

	/**
	 * The markup of each frame as plain strings, so that a frame element
	 * depends on its item alone and a zoom touches only the frames that change.
	 */
	const items = $derived.by(() =>
		(lay?.frames ?? []).map((fr): Item => {
			const ancestor = fr.kind === 'ancestor';
			// Percent of the zoom window; ancestors span it and stay put.
			const left = ancestor ? 0 : ((fr.x - x0) / (x1 - x0)) * 100;
			const w = ancestor ? 100 : (fr.w / (x1 - x0)) * 100;
			const gap = fr.kind === 'other' ? 0 : 1;
			let cls = 'f ' + fr.kind;
			if (isHit(fr)) cls += ' hit';
			if (isSel(fr)) cls += ' picked';
			// Slivers (negative keys) merge different children at each zoom.
			let aria = fr.key >= 0 ? ariaCache.get(fr.key) : undefined;
			if (aria === undefined) {
				aria = ariaOf(fr);
				if (fr.key >= 0) ariaCache.set(fr.key, aria);
			}
			return {
				key: fr.key,
				cls,
				style:
					`left:${left.toFixed(4)}%;width:calc(${w.toFixed(4)}% - ${gap}px);` +
					`top:${fr.depth * rowHeight}px;background-color:${colorOf(fr)}`,
				label: labelOf(fr),
				aria,
				href: hrefOf(fr),
				ancestor
			};
		})
	);

	const ancestorItems = $derived(items.filter((it) => it.ancestor));
	const nodeItems = $derived(items.filter((it) => !it.ancestor));

	/** The zoom window last drawn, as fractions of the root, and the tree it was of. */
	let drawn: { x0: number; x1: number; tree: FlameTree } | null = null;

	$effect(() => {
		// Runs after the frames of the new zoom are in place and before they
		// are painted: start them where the old zoom showed them.
		const now = { x0, x1, tree };
		const was = drawn;
		drawn = now;
		if (!layer || !was || was.tree !== now.tree || (was.x0 === x0 && was.x1 === x1)) return;
		if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
		const scale = (x1 - x0) / (was.x1 - was.x0);
		const shift = ((x0 - was.x0) / (was.x1 - was.x0)) * 100;
		for (const a of layer.getAnimations()) a.cancel();
		layer.animate(
			[{ transform: `translateX(${shift}%) scaleX(${scale})` }, { transform: 'none' }],
			{ duration: 150, easing: 'ease-out' }
		);
	});

	// --- pointer -------------------------------------------------------------------

	let tip = $state<{ key: number; x: number; y: number } | null>(null);
	const tipFrame = $derived(tip ? byKey.get(tip.key) : undefined);

	function frameAt(e: Event): Frame | undefined {
		const el = (e.target as Element).closest<HTMLElement>('[data-k]');
		return el ? byKey.get(Number(el.dataset.k)) : undefined;
	}

	function onpointermove(e: PointerEvent) {
		const fr = frameAt(e);
		tip = fr ? { key: fr.key, x: e.clientX, y: e.clientY } : null;
	}

	function onclick(e: MouseEvent) {
		const fr = frameAt(e);
		if (!fr) return;
		// Cmd-, Ctrl-, Shift- and middle clicks open the frame's link as links do.
		if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
		e.preventDefault();
		if (e.altKey) {
			openSource(fr);
			return;
		}
		pick(fr);
	}

	function pick(fr: Frame) {
		if (fr.kind === 'ghost') return;
		const node = fr.node;
		active = node;
		onzoom(node, fr.kind !== 'other' && node > 0);
	}

	function openSource(fr: Frame) {
		const href = hrefOf(fr);
		if (href) window.open(href, '_blank', 'noopener');
	}

	// --- keyboard ------------------------------------------------------------------

	/** Key of the frame the keyboard is on: the zoomed one after each zoom. */
	let active = $state(-1);
	let keyboard = $state(false);
	const activeFrame = $derived(byKey.get(active));

	$effect(() => {
		active = zoom;
	});

	$effect(() => {
		// Set outside the template, so that a key press does not re-render every frame.
		void items;
		const el = document.getElementById(`${uid}-${active}`);
		el?.setAttribute('aria-selected', 'true');
		return () => el?.setAttribute('aria-selected', 'false');
	});

	function onfocus() {
		if (active === -1 || !byKey.has(active)) active = zoom;
	}

	function move(to: number) {
		const fr = byKey.get(to);
		if (!fr) return;
		active = to;
		keyboard = true;
		const el = document.getElementById(`${uid}-${to}`);
		if (!el) return;
		el.scrollIntoView({ block: 'nearest', inline: 'nearest' });
		const r = el.getBoundingClientRect();
		tip = { key: to, x: r.left + Math.min(r.width / 2, 40), y: r.bottom };
	}

	function onkeydown(e: KeyboardEvent) {
		const fr = activeFrame;
		const node = fr && fr.key >= 0 ? fr.node : zoom;
		const parent = tree.parent[node];
		switch (e.key) {
			case 'ArrowUp':
				if (fr && fr.key < 0) move(fr.node);
				else if (parent >= 0) move(parent);
				break;
			case 'ArrowDown':
				if (tree.childCount[node] > 0) move(tree.firstChild[node]);
				break;
			case 'ArrowLeft':
				if (node > 0 && node - 1 >= tree.firstChild[parent]) move(node - 1);
				break;
			case 'ArrowRight':
				if (node > 0 && node + 1 < tree.firstChild[parent] + tree.childCount[parent])
					move(node + 1);
				break;
			case 'Enter':
				if (!fr) return;
				if (e.altKey) openSource(fr);
				else pick(fr);
				break;
			case 'Escape':
				if (zoom === 0) return;
				active = 0;
				onzoom(0, false);
				break;
			default:
				return;
		}
		e.preventDefault();
	}

	/** Scrolls the widest frame of a function into view. */
	export function reveal(f: number) {
		let best: Frame | undefined;
		for (const fr of lay?.frames ?? []) {
			if ((fr.kind === 'node' || fr.kind === 'ancestor') && tree.fn[fr.node] === f) {
				if (!best || fr.w > best.w) best = fr;
			}
		}
		if (best) {
			document
				.getElementById(`${uid}-${best.key}`)
				?.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'smooth' });
		}
	}

	// --- tooltip -------------------------------------------------------------------

	const tipLines = $derived.by(() => {
		const fr = tipFrame;
		if (!fr) return null;
		const zoomV = tree.value[zoom];
		if (fr.kind === 'other') {
			return {
				title: `${fr.count} more ${fr.count === 1 ? 'function' : 'functions'}`,
				where: `called from ${fnName(fr.node)}, each too narrow to draw`,
				rows: [['total', `${fmt(fr.value)} · ${pctOf(fr.value, tree.total)} of profile`]]
			};
		}
		if (fr.kind === 'ghost') {
			const title =
				fr.count > 1 ? `${fr.count} functions` : (tree.functions[tree.fn[fr.node]]?.name ?? '');
			return {
				title,
				where: `only in ${diff?.base}, not in ${diff?.head}`,
				rows: [['base', `${fmt(fr.value)}`]]
			};
		}
		const i = fr.node;
		const f = tree.fn[i] >= 0 ? tree.functions[tree.fn[i]] : null;
		const v = tree.value[i];
		const s = tree.self[i];
		const share = (x: number) =>
			zoom === 0
				? `${pctOf(x, tree.total)} of profile`
				: `${pctOf(x, tree.total)} of profile, ${pctOf(x, zoomV)} of zoomed`;
		const rows: string[][] = [];
		if (diff && tree.baseValue && tree.baseSelf) {
			const bv = tree.baseValue[i];
			const d = v - bv;
			rows.push(['base', `${fmt(bv)} total, ${fmt(tree.baseSelf[i])} self`]);
			rows.push(['head', `${fmt(v)} total, ${fmt(s)} self`]);
			rows.push([
				'change',
				`${d >= 0 ? '+' : '-'}${fmt(Math.abs(d))}` +
					(bv > 0 ? ` (${formatDelta((d / bv) * 100)})` : ', new')
			]);
		} else {
			rows.push(['total', `${fmt(v)} · ${share(v)}`]);
			rows.push(['self', `${fmt(s)} · ${share(s)}`]);
		}
		return {
			title: f ? f.name : 'root',
			where: f?.link ? `${f.link.file}:${f.link.line}` : f ? f.pkg : 'all samples',
			rows
		};
	});

	const tipStyle = $derived.by(() => {
		if (!tip) return '';
		// The viewport without scroll bars, which fixed positions are relative to.
		const vw = document.documentElement.clientWidth;
		const vh = document.documentElement.clientHeight;
		const flipX = tip.x + 420 > vw;
		const flipY = tip.y + 150 > vh;
		return (
			(flipX ? `right:${vw - tip.x + 12}px;` : `left:${tip.x + 14}px;`) +
			(flipY ? `bottom:${vh - tip.y + 10}px` : `top:${tip.y + 16}px`)
		);
	});
</script>

<div class="wrap" bind:clientWidth={width}>
	<div
		class="flame"
		class:keyboard
		role="tree"
		tabindex="0"
		aria-label="Flame graph. Arrow keys move between frames, Enter zooms, Escape resets the zoom."
		aria-activedescendant={activeFrame ? `${uid}-${active}` : undefined}
		style:height="{(lay?.rows ?? 1) * rowHeight}px"
		{onclick}
		{onkeydown}
		{onfocus}
		onblur={() => {
			keyboard = false;
			tip = null;
		}}
		{onpointermove}
		onpointerleave={() => (tip = null)}
		onpointerdown={() => (keyboard = false)}
	>
		{#snippet frame(it: Item)}
			<a
				id="{uid}-{it.key}"
				class={it.cls}
				href={it.href}
				tabindex="-1"
				role="treeitem"
				aria-selected="false"
				aria-label={it.aria}
				data-k={it.key}
				style={it.style}
			>
				{it.label}
			</a>
		{/snippet}
		<div class="layer" bind:this={layer}>
			{#each nodeItems as it (it.key)}{@render frame(it)}{/each}
		</div>
		{#each ancestorItems as it (it.key)}{@render frame(it)}{/each}
	</div>
</div>

<div class="legend">
	{#if diff}
		<span class="item">
			<span class="sw" style:background={moreColors[2]}></span>more than base
		</span>
		<span class="item">
			<span class="sw" style:background={lessColors[2]}></span>less than base
		</span>
		<span class="item"><span class="sw" style:background={sameColor}></span>within noise</span>
		<span class="item"><span class="sw ghost-sw"></span>only in base</span>
	{:else}
		{#each legend.slice(0, legendShown) as l (l.pkg)}
			<span class="item">
				<span class="sw" style:background={l.color}></span><span class="m">{l.pkg}</span>
			</span>
		{/each}
		{#if legend.length > legendShown}
			{@const rest = legend.slice(legendShown).map((l) => l.pkg)}
			<span class="item muted" title={rest.join(', ')}>+{rest.length} more</span>
		{/if}
	{/if}
	{#if note}<span class="note">{note}</span>{/if}
</div>

{#if tip && tipLines}
	<div class="tip" style={tipStyle} role="tooltip">
		<div class="tt m">{tipLines.title}</div>
		<div class="tw">{tipLines.where}</div>
		{#each tipLines.rows as [k, v] (k)}
			<div class="tr"><span class="tk">{k}</span><span class="m">{v}</span></div>
		{/each}
		{#if !keyboard}<div class="th">
				Click to zoom{#if tipFrame && hrefOf(tipFrame)}{' · '}Alt-click opens the source{/if}
			</div>{/if}
	</div>
{/if}

<style>
	/* A deep profile scrolls inside its box, so the tables below stay near. */
	.wrap {
		margin: 0 16px;
		max-height: max(360px, 75vh);
		overflow-y: auto;
	}
	.flame {
		position: relative;
		overflow: hidden;
		contain: layout paint;
	}
	.layer {
		position: absolute;
		inset: 0;
		transform-origin: 0 0;
	}
	.flame:focus-visible {
		outline: 2px solid #1967d2;
		outline-offset: 2px;
	}
	.f {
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
		cursor: pointer;
	}
	.f:hover {
		color: #202124;
		filter: brightness(0.95);
	}
	.f.ancestor {
		background-image: linear-gradient(rgb(255 255 255 / 0.5), rgb(255 255 255 / 0.5));
		color: #5f6368;
	}
	.f.other {
		padding: 0;
		background-image: repeating-linear-gradient(
			135deg,
			transparent 0 2px,
			rgb(255 255 255 / 0.7) 2px 3px
		);
	}
	.f.ghost {
		padding: 0;
		background-color: transparent !important;
		background-image: repeating-linear-gradient(
			135deg,
			#a8dab5 0 2px,
			rgb(255 255 255 / 0) 2px 4px
		);
		box-shadow: inset 0 0 0 1px #81c995;
		cursor: default;
	}
	.f.hit {
		outline: 2px solid #1967d2;
		outline-offset: -2px;
	}
	.f.picked {
		font-weight: 500;
		box-shadow: inset 0 -3px 0 #3c4043;
	}
	.keyboard .f:global([aria-selected='true']) {
		outline: 2px solid #202124;
		outline-offset: -2px;
		z-index: 1;
	}
	.legend {
		display: flex;
		gap: 14px;
		flex-wrap: wrap;
		padding: 8px 16px 0;
		font-size: 12px;
		color: #5f6368;
	}
	.item {
		display: inline-flex;
		align-items: center;
		gap: 4px;
	}
	.sw {
		width: 10px;
		height: 10px;
		display: inline-block;
	}
	.ghost-sw {
		background-image: repeating-linear-gradient(135deg, #a8dab5 0 2px, transparent 2px 4px);
		box-shadow: inset 0 0 0 1px #81c995;
	}
	.note {
		margin-left: auto;
	}
	.tip {
		position: fixed;
		z-index: 50;
		max-width: 400px;
		pointer-events: none;
		background: #fff;
		border: 1px solid #dadce0;
		border-radius: 4px;
		box-shadow: 0 2px 8px rgb(60 64 67 / 0.18);
		padding: 8px 10px;
		font-size: 12px;
		color: #202124;
	}
	.tt {
		overflow-wrap: anywhere;
		font-weight: 500;
	}
	.tw {
		color: #5f6368;
		margin: 2px 0 6px;
		overflow-wrap: anywhere;
	}
	.tr {
		display: flex;
		gap: 8px;
		line-height: 18px;
	}
	.tk {
		color: #5f6368;
		width: 48px;
		flex: none;
	}
	.th {
		margin-top: 6px;
		color: #5f6368;
	}
</style>
