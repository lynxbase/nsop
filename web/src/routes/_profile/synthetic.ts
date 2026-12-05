// A made-up profile of a given number of call tree nodes, for checking how
// the flame graph copes with large profiles. Deterministic for a given size.

import type { FlameNode, ProfileFunction } from '#lib/api/types.ts';

export function syntheticProfile(size: number): { functions: ProfileFunction[]; root: FlameNode } {
	let seed = 1;
	const rand = () => {
		seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
		return seed / 2 ** 32;
	};

	const pkgs: [string, ProfileFunction['origin']][] = [
		['exec', 'repo'],
		['part', 'repo'],
		['query', 'repo'],
		['vec', 'repo'],
		['runtime', 'std'],
		['bytes', 'std'],
		['sort', 'std'],
		['strconv', 'std'],
		['internal/bytealg', 'std'],
		['lz4', 'dep']
	];
	const functions: ProfileFunction[] = [];
	const fnCount = Math.max(8, Math.floor(size / 4));
	for (let i = 0; i < fnCount; i++) {
		const [pkg, origin] = pkgs[i % pkgs.length];
		const last = pkg.split('/').pop();
		functions.push({
			name: `example.com/synthetic/${pkg}.Func${i}`,
			short: `${last}.Func${i}`,
			pkg,
			link: null,
			origin,
			flat: 0,
			cum: 0,
			baseFlat: null,
			baseCum: null
		});
	}

	// Grow the tree breadth first: each node gets 0 to 6 children until the
	// size is reached, so the depth ends up around 15 to 40.
	const root: FlameNode = { f: -1, v: 0, s: 0, c: [] };
	const queue: { n: FlameNode; depth: number }[] = [{ n: root, depth: 0 }];
	let made = 1;
	for (let q = 0; q < queue.length && made < size; q++) {
		const { n, depth } = queue[q];
		const kids = depth < 2 ? 3 : Math.floor(rand() * (depth > 30 ? 2 : 4.2));
		for (let k = 0; k < kids && made < size; k++) {
			const c: FlameNode = { f: Math.floor(rand() * fnCount), v: 0, s: 0 };
			(n.c ??= []).push(c);
			queue.push({ n: c, depth: depth + 1 });
			made++;
		}
		if (q === queue.length - 1 && made < size) queue.push({ n: root, depth: 0 });
	}

	// Values in nanoseconds at 100 Hz: self time in whole samples.
	const fill = (n: FlameNode): number => {
		n.s = n.f < 0 ? 0 : Math.floor(rand() ** 3 * 40) * 1e7;
		let v = n.s;
		for (const c of n.c ?? []) v += fill(c);
		n.v = v || 1e7;
		if (n.v !== v) n.s += 1e7;
		n.c?.sort((a, b) => b.v - a.v);
		if (n.f >= 0) {
			functions[n.f].flat += n.s;
			functions[n.f].cum += n.v;
		}
		return n.v;
	};
	fill(root);
	return { functions, root };
}
