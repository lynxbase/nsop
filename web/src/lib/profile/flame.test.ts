import { describe, expect, it } from 'vitest';
import type { FlameNode, ProfileFunction } from '#lib/api/types.ts';
import {
	buildTree,
	layout,
	matchedValue,
	matchFunctions,
	packageColors,
	parseSearch,
	resolveZoom,
	zoomPath
} from './flame.ts';

function fn(short: string): ProfileFunction {
	return {
		name: 'example.com/m/' + short,
		short,
		pkg: short.split('.')[0],
		link: null,
		origin: 'repo',
		flat: 0,
		cum: 0,
		baseFlat: null,
		baseCum: null
	};
}

// root 100: a 60 (b 50 (a 30)), c 39, d 0.5, e 0.5
const functions = ['p.a', 'p.b', 'p.c', 'p.d', 'p.e'].map(fn);
const root: FlameNode = {
	f: -1,
	v: 100,
	s: 0,
	c: [
		{ f: 0, v: 60, s: 10, c: [{ f: 1, v: 50, s: 20, c: [{ f: 0, v: 30, s: 30 }] }] },
		{ f: 2, v: 39, s: 39 },
		{ f: 3, v: 0.5, s: 0.5 },
		{ f: 4, v: 0.5, s: 0.5 }
	]
};
const tree = buildTree(functions, root);

describe('flame graph model', () => {
	it('counts each sample once when a function is on its stack twice', () => {
		const search = parseSearch('p.a');
		if (!search || !('test' in search)) throw new Error('no search');
		expect(matchedValue(tree, matchFunctions(functions, search.test))).toBe(60);
		const re = parseSearch('/^p\\.[bc]$/');
		if (!re || !('test' in re)) throw new Error('no search');
		expect(matchedValue(tree, matchFunctions(functions, re.test))).toBe(89);
		expect(parseSearch('/(/')).toHaveProperty('error');
	});

	it('names a frame by its stack and finds it again, or its deepest ancestor', () => {
		const inner = tree.size - 1;
		expect(tree.fn[inner]).toBe(0);
		const path = zoomPath(tree, inner);
		expect(path.split('.')).toHaveLength(3);
		expect(resolveZoom(tree, path)).toBe(inner);
		const parent = tree.parent[inner];
		expect(resolveZoom(tree, path.split('.').slice(0, 2).join('.') + '.zzzzz')).toBe(parent);
		expect(resolveZoom(tree, '')).toBe(0);
	});

	it('merges children too narrow to draw into one sliver after the wide ones', () => {
		const { frames, rows } = layout(tree, 0, 100, 1);
		const others = frames.filter((f) => f.kind === 'other');
		expect(others).toHaveLength(1);
		expect(others[0]).toMatchObject({ count: 2, value: 1, depth: 1 });
		expect(others[0].x).toBeCloseTo(0.99);
		expect(frames.filter((f) => f.kind === 'node')).toHaveLength(5);
		expect(rows).toBe(4);

		const b = tree.parent[tree.size - 1];
		const zoomed = layout(tree, b, 100, 1);
		expect(zoomed.frames.filter((f) => f.kind === 'ancestor').map((f) => f.node)).toEqual([
			0,
			tree.parent[b]
		]);
		expect(zoomed.frames.filter((f) => f.kind === 'node')).toHaveLength(2);
	});

	it('colours the heaviest package of each origin as the mockup and the next ones apart', () => {
		const fs = ['part.g', 'tokenfilter.f', 'bytes.Index', 'runtime.mallocgc'].map(fn);
		fs[2].origin = 'std';
		fs[3].origin = 'std';
		const t = buildTree(fs, {
			f: -1,
			v: 100,
			s: 0,
			c: [
				{ f: 1, v: 70, s: 40, c: [{ f: 2, v: 30, s: 30 }] },
				{ f: 0, v: 20, s: 20 },
				{ f: 3, v: 10, s: 10 }
			]
		});
		expect(packageColors(t)).toEqual(['#efc49c', '#f6c9c4', '#c8e6c9', '#e6e1d8']);
	});
});
