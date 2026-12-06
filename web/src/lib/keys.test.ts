import { parse } from 'svelte/compiler';
import { describe, expect, it } from 'vitest';

// A keyed {#each} stops the page when two items share a key, so every key
// is the item's index unless the items are unique by construction. These
// are those keys, by file, with why they cannot repeat.
const unique: Record<string, Record<string, string>> = {
	'lib/benchmark/SiblingTable.svelte': { 'r.name': 'getBenchmark lists each sibling once' },
	'lib/compare/GeomeanBars.svelte': { 'p.pkg': 'getCompare lists each package once' },
	'lib/profile/FlameGraph.svelte': {
		'it.key': 'node ids of the tree, negative ids for merged frames',
		'l.pkg': 'the keys of a Map',
		k: 'the fixed labels of the tooltip'
	},
	'lib/release/BenchTable.svelte': {
		'group.pkg': 'getRun lists each package once',
		'b.name': 'getRun lists each benchmark of a package once',
		'l.label': 'three fixed labels'
	},
	'lib/release/ColumnsMenu.svelte': { 'c.key': 'the fixed optional columns' },
	'lib/release/MachineCell.svelte': { t: 'the fixed titles of machineDetails' },
	'lib/shell/Header.svelte': { 's.key': 'the fixed sections' },
	'lib/shell/SearchPanel.svelte': {
		s: 'the fixed search scopes',
		'g.key': 'the fixed result groups',
		f: 'the fixed filter examples'
	},
	'lib/systems/QueryScreen.svelte': {
		'r.result.id': 'result ids are directory names of the store'
	},
	'lib/systems/SuiteScreen.svelte': {
		'rowId(r)': 'result ids are directory names of the store, the second row marked',
		'f.id': 'result ids are directory names of the store',
		'b.label': 'the fixed ratio bands'
	},
	'routes/+page.svelte': {
		"col.repo + ' ' + col.suite": 'the server lists each suite of each repository once',
		'g.key': 'fixed group keys and the branches of a Set',
		'run.id': 'run ids are directory names of the store'
	},
	'routes/_kit/+page.svelte': { 'r.sub': 'fixed rows', n: 'a range' },
	'routes/_profile/+page.svelte': {
		'p.pkg': 'getRun lists each package once',
		'b.name': 'getRun lists each benchmark of a package once'
	},
	'routes/compare/+page.svelte': {
		"t.pkg + ' ' + t.row.name": 'getCompare lists each package and row once',
		'p.pkg': 'getCompare lists each package once',
		'r.row.name': 'getCompare lists each row of a package once',
		entry: 'getCompare lists each benchmark one side lacks once'
	},
	'routes/search/+page.svelte': { 'g.key': 'the fixed result groups' }
};

interface Each {
	file: string;
	key: string;
	index: string | undefined;
}

// Sources of every component and page, by path below src.
const sources = Object.fromEntries(
	Object.entries(
		import.meta.glob<string>('/src/**/*.svelte', { query: '?raw', import: 'default', eager: true })
	).map(([path, src]) => [path.slice('/src/'.length), src])
);

function eachBlocks(): Each[] {
	const out: Each[] = [];
	for (const [file, src] of Object.entries(sources)) {
		const seen = new Set<object>();
		const walk = (n: unknown) => {
			if (!n || typeof n !== 'object' || seen.has(n)) return;
			seen.add(n);
			const node = n as Record<string, unknown> & { type?: string };
			if (node.type === 'EachBlock' && node.key) {
				const k = node.key as { start: number; end: number };
				out.push({ file, key: src.slice(k.start, k.end), index: node.index as string | undefined });
			}
			for (const [k, v] of Object.entries(node)) if (k !== 'metadata') walk(v);
		};
		walk(parse(src, { modern: true }).fragment);
	}
	return out;
}

describe('keyed lists', () => {
	const blocks = eachBlocks();

	it('finds the lists', () => {
		expect(blocks.length).toBeGreaterThan(80);
	});

	it('key each item by its index unless the items are unique by construction', () => {
		const wrong = blocks
			.filter((b) => b.key !== b.index && !unique[b.file]?.[b.key])
			.map((b) => `${b.file}: (${b.key})`);
		expect(wrong).toEqual([]);
	});
});
