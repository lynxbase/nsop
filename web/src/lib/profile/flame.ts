// The flame graph's model: a profile's call tree in flat arrays, frame paths
// for the zoom parameter, function search, and the layout pass that turns a
// zoom level into the list of frames to draw.

import type { FlameNode, ProfileFunction } from '#lib/api/types.ts';
import { profileUnit } from '#lib/format.ts';

/**
 * A call tree in flat arrays. Node 0 is the root. The children of a node are
 * contiguous (firstChild .. firstChild + childCount) and sorted by value,
 * largest first, as the API sends them. Values are in the profile's unit.
 */
export interface FlameTree {
	functions: ProfileFunction[];
	size: number;
	/** Index into functions; -1 for the root. */
	fn: Int32Array;
	value: Float64Array;
	self: Float64Array;
	/** Values in the base profile of a diff, 0 where the base lacks the node; null without a base. */
	baseValue: Float64Array | null;
	baseSelf: Float64Array | null;
	/** Left edge of the node in value units from the root's left edge. */
	start: Float64Array;
	parent: Int32Array;
	depth: Int32Array;
	firstChild: Int32Array;
	childCount: Int32Array;
	/** Value of the root. */
	total: number;
	/** Hash of each function's full name, for zoom paths. */
	fnHash: string[];
}

export function buildTree(functions: ProfileFunction[], root: FlameNode): FlameTree {
	let size = 0;
	const stack = [root];
	let hasBase = false;
	while (stack.length > 0) {
		const n = stack.pop()!;
		size++;
		if (n.bv !== undefined) hasBase = true;
		if (n.c) for (const c of n.c) stack.push(c);
	}

	const t: FlameTree = {
		functions,
		size,
		fn: new Int32Array(size),
		value: new Float64Array(size),
		self: new Float64Array(size),
		baseValue: hasBase ? new Float64Array(size) : null,
		baseSelf: hasBase ? new Float64Array(size) : null,
		start: new Float64Array(size),
		parent: new Int32Array(size),
		depth: new Int32Array(size),
		firstChild: new Int32Array(size),
		childCount: new Int32Array(size),
		total: root.v,
		fnHash: functions.map((f) => hashName(f.name))
	};

	// Breadth first, so that the children of each node get consecutive ids.
	const nodes: FlameNode[] = new Array(size);
	nodes[0] = root;
	t.parent[0] = -1;
	let next = 1;
	for (let i = 0; i < size; i++) {
		const n = nodes[i];
		t.fn[i] = n.f;
		t.value[i] = n.v;
		t.self[i] = n.s;
		if (t.baseValue && t.baseSelf) {
			t.baseValue[i] = n.bv ?? 0;
			t.baseSelf[i] = n.bs ?? 0;
		}
		t.firstChild[i] = next;
		t.childCount[i] = n.c?.length ?? 0;
		let at = t.start[i];
		if (n.c) {
			for (const c of n.c) {
				nodes[next] = c;
				t.parent[next] = i;
				t.depth[next] = t.depth[i] + 1;
				t.start[next] = at;
				at += c.v;
				next++;
			}
		}
	}
	return t;
}

// --- zoom paths -----------------------------------------------------------------
//
// The zoom parameter names a frame by the functions on its stack below the
// root, each as a five-character hash of its full name, joined by dots. The
// same frame gets the same path in every view of the profile (the diff tree
// numbers its functions differently) and in other runs of the benchmark.

/** FNV-1a of the name, in five base-36 digits. */
export function hashName(name: string): string {
	let h = 0x811c9dc5;
	for (let i = 0; i < name.length; i++) {
		h ^= name.charCodeAt(i);
		h = Math.imul(h, 0x01000193) >>> 0;
	}
	return (h % 36 ** 5).toString(36).padStart(5, '0');
}

export function zoomPath(t: FlameTree, node: number): string {
	const parts: string[] = [];
	for (let i = node; i > 0; i = t.parent[i]) parts.push(t.fnHash[t.fn[i]]);
	return parts.reverse().join('.');
}

/** The node a zoom path names; where the profile has no such frame, its deepest ancestor that it has. */
export function resolveZoom(t: FlameTree, path: string): number {
	let node = 0;
	if (!path) return node;
	for (const h of path.split('.')) {
		const first = t.firstChild[node];
		let found = -1;
		for (let c = first; c < first + t.childCount[node]; c++) {
			if (t.fnHash[t.fn[c]] === h && t.value[c] > 0) {
				found = c;
				break;
			}
		}
		if (found < 0) break;
		node = found;
	}
	return node;
}

/** The node and its ancestors, the root first. */
export function stackOf(t: FlameTree, node: number): number[] {
	const out: number[] = [];
	for (let i = node; i >= 0; i = t.parent[i]) out.push(i);
	return out.reverse();
}

// --- search -----------------------------------------------------------------------

export type Search = { test: (s: string) => boolean } | { error: string } | null;

/**
 * The function search: text matches names that contain it, ignoring case;
 * /text/ is a regular expression. null for an empty field.
 */
export function parseSearch(text: string): Search {
	const s = text.trim();
	if (s === '') return null;
	const re = /^\/(.+)\/$/.exec(s);
	if (re) {
		try {
			const r = new RegExp(re[1], 'i');
			return { test: (name) => r.test(name) };
		} catch (e) {
			return { error: e instanceof Error ? e.message : String(e) };
		}
	}
	const lower = s.toLowerCase();
	return { test: (name) => name.toLowerCase().includes(lower) };
}

/** 1 for each function whose short or full name matches. */
export function matchFunctions(functions: ProfileFunction[], test: (s: string) => boolean) {
	const out = new Uint8Array(functions.length);
	functions.forEach((f, i) => {
		if (test(f.short) || test(f.name)) out[i] = 1;
	});
	return out;
}

/**
 * The value of the samples that have a matching function on their stack,
 * each sample counted once: the sum over the matching nodes that have no
 * matching ancestor.
 */
export function matchedValue(t: FlameTree, match: Uint8Array): number {
	let sum = 0;
	const stack = [0];
	while (stack.length > 0) {
		const i = stack.pop()!;
		if (i > 0 && match[t.fn[i]]) {
			sum += t.value[i];
			continue;
		}
		const first = t.firstChild[i];
		for (let c = first; c < first + t.childCount[i]; c++) stack.push(c);
	}
	return sum;
}

/** The matching nodes with a value, heaviest first. */
export function matchingNodes(t: FlameTree, match: Uint8Array): number[] {
	const out: number[] = [];
	for (let i = 1; i < t.size; i++) if (match[t.fn[i]] && t.value[i] > 0) out.push(i);
	return out.sort((a, b) => t.value[b] - t.value[a]);
}

// --- layout -------------------------------------------------------------------------

export type FrameKind =
	/** A node of the zoomed subtree. */
	| 'node'
	/** An ancestor of the zoomed node, drawn full width and dimmed. */
	| 'ancestor'
	/** The children of one node too narrow to draw, merged. */
	| 'other'
	/** A node only the base of a diff has. */
	| 'ghost';

export interface Frame {
	/** Node id for node, ancestor and ghost; a negative number for a merged sliver. */
	key: number;
	kind: FrameKind;
	/** The node, or for a sliver the node whose children it merges. */
	node: number;
	depth: number;
	/** Left edge and width as fractions of the root. */
	x: number;
	w: number;
	/** For a sliver: how many nodes it merges and their value. */
	count: number;
	value: number;
}

export interface Layout {
	frames: Frame[];
	/** Rows drawn, the root's included. */
	rows: number;
	/** Packages drawn, by the value of their widest frame, largest first. */
	packages: string[];
}

/**
 * The frames to draw with the zoomed node spanning width pixels: its
 * ancestors, then its subtree down to frames of minPx pixels. Narrower
 * children of a node merge into one sliver after its wider ones. One pass
 * over the drawn nodes.
 */
export function layout(t: FlameTree, zoom: number, width: number, minPx = 1): Layout {
	const frames: Frame[] = [];
	const total = t.total || 1;
	const scale = width / (t.value[zoom] || 1);
	const weight = new Map<string, number>();
	let rows = 0;

	const add: AddFrame = (kind, node, key, depth, x, w, value, count = 0) => {
		frames.push({ key, kind, node, depth, x: x / total, w: w / total, count, value });
		if (depth + 1 > rows) rows = depth + 1;
		if ((kind === 'node' || kind === 'ancestor') && node > 0) {
			const pkg = t.functions[t.fn[node]].pkg;
			const shown = kind === 'ancestor' ? t.value[zoom] : value;
			if ((weight.get(pkg) ?? -1) < shown) weight.set(pkg, shown);
		}
	};

	for (let i = t.parent[zoom]; i >= 0; i = t.parent[i]) {
		add('ancestor', i, i, t.depth[i], t.start[i], t.value[i], t.value[i]);
	}

	const stack = [zoom];
	while (stack.length > 0) {
		const i = stack.pop()!;
		add('node', i, i, t.depth[i], t.start[i], t.value[i], t.value[i]);
		const first = t.firstChild[i];
		const end = first + t.childCount[i];
		let c = first;
		for (; c < end && t.value[c] * scale >= minPx; c++) stack.push(c);
		let rest = 0;
		let count = 0;
		const restStart = c < end ? t.start[c] : 0;
		for (; c < end && t.value[c] > 0; c++) {
			rest += t.value[c];
			count++;
		}
		if (count > 0 && rest * scale >= 1) {
			add('other', i, -1 - 2 * i, t.depth[i] + 1, restStart, rest, rest, count);
		}
		if (t.baseValue && c < end) addGhosts(t, i, c, end, scale, add);
	}
	frames.sort((a, b) => a.depth - b.depth);

	const packages = [...weight].sort((a, b) => b[1] - a[1]).map(([p]) => p);
	return { frames, rows, packages };
}

type AddFrame = (
	kind: FrameKind,
	node: number,
	key: number,
	depth: number,
	x: number,
	w: number,
	value: number,
	count?: number
) => void;

/** Smallest width of a ghost in pixels, so that a base-only frame stays visible. */
const ghostMinPx = 3;

/**
 * Children of parent from c to end that only the base has (head value 0),
 * laid out in the parent's free space after its other children, at their
 * base value scaled to the head. The ones that do not fit merge into one
 * ghost at the parent's right edge.
 */
function addGhosts(
	t: FlameTree,
	parent: number,
	c: number,
	end: number,
	scale: number,
	add: AddFrame
) {
	const base = t.baseValue!;
	const ratio = t.total / (base[0] || 1);
	const right = t.start[parent] + t.value[parent];
	const depth = t.depth[parent] + 1;
	let at = t.start[c];
	let rest = 0;
	let count = 0;
	let single = -1;
	for (; c < end; c++) {
		if (base[c] === 0) continue;
		const w = base[c] * ratio;
		if (w * scale >= ghostMinPx && at + w <= right) {
			add('ghost', c, c, depth, at, w, base[c], 1);
			at += w;
		} else {
			rest += base[c];
			count++;
			single = c;
		}
	}
	if (count === 0) return;
	const w = Math.max(Math.min(rest * ratio, right - at), ghostMinPx / scale);
	if (count === 1) add('ghost', single, single, depth, right - w, w, rest, 1);
	else add('ghost', parent, -2 - 2 * parent, depth, right - w, w, rest, count);
}

// --- tables -------------------------------------------------------------------------

/**
 * The unit of every time in a table, as the mockup prints them ("0.82s" next
 * to "11.83s"); exact for CPU samples of 10 ms. Bytes and counts are scaled
 * one by one, as pprof does, since one unit would round small values to 0.
 */
export function tableUnit(total: number, unit: string): string | undefined {
	return unit === 'nanoseconds' ? profileUnit(total, unit) : undefined;
}

// --- colours ------------------------------------------------------------------------

/** The root frame. */
export const rootColor = '#d2d6dc';

// Tints of the mockups. Runtime, testing and sort have their own colour. The
// other packages take the shades of their origin's palette (benchmarked
// module, standard library, dependency) in the order of their widest frame,
// so the heaviest package of the benchmarked module has the mockup's
// #f6c9c4 and no two packages of a profile share a shade while the palette
// lasts. The shades of a palette keep about the lightness of its first, so
// the text on them reads the same.
const fixedColors: Record<string, string> = {
	runtime: '#e6e1d8',
	testing: '#c6dafc',
	sort: '#fde2a0',
	slices: '#fde2a0'
};
const palettes: Record<ProfileFunction['origin'], string[]> = {
	repo: ['#f6c9c4', '#f7d6bf', '#f5c7d3', '#f0cce3', '#f8dfd8', '#f6dae6'],
	std: ['#c8e6c9', '#a8dab5', '#b8e0d6', '#cee4be', '#d3eede', '#c2e0e0'],
	dep: ['#e1d5f5', '#d7cdf0', '#ebe0f7', '#d0c4ec']
};

function fixedColor(f: ProfileFunction): string | undefined {
	if (f.origin !== 'std') return undefined;
	if (f.pkg.split('/')[0] === 'runtime' || f.pkg.startsWith('internal/runtime')) {
		return fixedColors.runtime;
	}
	return fixedColors[f.pkg];
}

/** The colour of each function of the tree, by its package. */
export function packageColors(t: FlameTree): string[] {
	const widest = new Map<string, { f: ProfileFunction; value: number }>();
	for (let i = 1; i < t.size; i++) {
		const f = t.functions[t.fn[i]];
		const w = widest.get(f.pkg);
		if (!w || w.value < t.value[i]) widest.set(f.pkg, { f, value: t.value[i] });
	}
	const color = new Map<string, string>();
	const used = { repo: 0, std: 0, dep: 0 };
	const order = [...widest.values()].sort(
		(a, b) => b.value - a.value || (a.f.pkg < b.f.pkg ? -1 : 1)
	);
	for (const { f } of order) {
		const palette = palettes[f.origin];
		color.set(f.pkg, fixedColor(f) ?? palette[used[f.origin]++ % palette.length]);
	}
	// Functions on no stack of the tree are not drawn.
	return t.functions.map((f) => color.get(f.pkg) ?? palettes[f.origin][0]);
}

// --- diff ---------------------------------------------------------------------------

/** Red shades for more than in base, weakest first; green shades for less. */
export const moreColors = ['#fbe3e0', '#f6c9c4', '#f1a29a', '#ea8076'];
export const lessColors = ['#e2f3e5', '#c8e6c9', '#a8dab5', '#81c995'];
export const sameColor = '#e8eaed';
export const ghostColor = '#a8dab5';

/**
 * How a value changed against base: 0 within noise, otherwise the sign
 * times a strength from 1 to 4. For CPU profiles the noise is that of the
 * sample counts (a z score under 2 of two Poisson counts); for other
 * profiles a change under 5% of the larger value or 0.1% of the profile is
 * noise.
 */
export function changeLevel(
	head: number,
	base: number,
	opts: { sampleNs: number | null; total: number }
): number {
	if (head === base) return 0;
	const big = Math.max(head, base);
	const diff = head - base;
	if (opts.sampleNs) {
		const h = head / opts.sampleNs;
		const b = base / opts.sampleNs;
		if (Math.abs(h - b) / Math.sqrt(h + b) < 2) return 0;
	} else if (Math.abs(diff) < 0.05 * big || Math.abs(diff) < 0.001 * opts.total) {
		return 0;
	}
	const r = Math.abs(diff) / big;
	const strength = r < 0.1 ? 1 : r < 0.25 ? 2 : r < 0.5 ? 3 : 4;
	return Math.sign(diff) * strength;
}

export function changeColor(level: number): string {
	if (level === 0) return sameColor;
	return (level > 0 ? moreColors : lessColors)[Math.abs(level) - 1];
}
