// What LynxDB 26.12.2.9 wrote for each JSONBench query on its best hot run:
// the explain analyze output, its stages, and the CPU profile written by
// LYNXDB_BENCH_PROFILE, as a call tree in the shape of the API's profiles.

import type { FlameNode, ProfileFunction } from '#lib/api/types.ts';
import { lynxdbSourceUrl } from './fixture.ts';
import type { QueryInsight, QueryProfile, Stage } from './types.ts';

interface FunctionDef {
	name: string;
	short: string;
	pkg: string;
	origin: ProfileFunction['origin'];
	/** Source path as profiles name it, and the line the function starts at. */
	path: string;
	line: number;
}

const lynxdb = 'github.com/lynxbase/lynxdb';
const version = '26.12.2.9';
/** The Go release the profiled LynxDB was built with. */
const goVersion = 'go1.27.4';
const lz4 = 'github.com/pierrec/lz4/v4@v4.1.21';

function repo(pkgPath: string, recv: string, file: string, line: number): FunctionDef {
	const pkg = pkgPath.slice(pkgPath.lastIndexOf('/') + 1);
	return {
		name: `${lynxdb}/${pkgPath}.${recv}`,
		short: `${pkg}.${recv}`,
		pkg,
		origin: 'repo',
		path: `${lynxdb}/${pkgPath}/${file}`,
		line
	};
}

function std(pkg: string, recv: string, file: string, line: number): FunctionDef {
	return {
		name: `${pkg}.${recv}`,
		short: `${pkg}.${recv}`,
		pkg,
		origin: 'std',
		path: `${pkg}/${file}`,
		line
	};
}

const functions: Record<string, FunctionDef> = {
	run: repo('pkg/colstore/exec', '(*Plan).Run', 'plan.go', 88),
	scanParts: repo('pkg/colstore/exec', 'scanParts', 'scan.go', 41),
	column: repo('pkg/colstore/part', '(*Reader).Column', 'reader.go', 212),
	uncompress: {
		name: 'github.com/pierrec/lz4/v4.UncompressBlock',
		short: 'lz4.UncompressBlock',
		pkg: 'lz4',
		origin: 'dep',
		path: `${lz4}/lz4.go`,
		line: 37
	},
	decodeDict: repo('pkg/colstore/part', 'decodeDictionary', 'dict.go', 57),
	readBlock: repo('pkg/colstore/part', '(*Reader).readBlock', 'reader.go', 318),
	filterBlock: repo('pkg/colstore/exec', 'filterBlock', 'filter.go', 73),
	mayContain: repo('pkg/colstore/tokenfilter', '(*Filter).MayContain', 'filter.go', 126),
	maskEq8: repo('pkg/vec', 'MaskEq8', 'mask.go', 11),
	maskIn: repo('pkg/vec', 'MaskIn', 'mask.go', 64),
	evalHour: repo('pkg/colstore/exec', 'evalHour', 'eval.go', 140),
	timeHour: std('time', 'Time.Hour', 'time.go', 721),
	hashAggAdd: repo('pkg/colstore/exec', '(*hashAgg).add', 'hashagg.go', 102),
	addDictCodes: repo('pkg/colstore/exec', '(*hashAgg).addDictCodes', 'hashagg.go', 171),
	hash128: repo('pkg/vec', 'Hash128', 'hash128.go', 12),
	setAdd: repo('pkg/vec', '(*HashSet128).Add', 'hash128.go', 132),
	setGrow: repo('pkg/vec', '(*HashSet128).grow', 'hash128.go', 158),
	keyPartitions: repo('pkg/vec', '(*KeyPartitions).Add', 'keypartitions.go', 75),
	minInt64: repo('pkg/vec', 'MinInt64', 'minmax.go', 12),
	minMaxInt64: repo('pkg/vec', 'MinMaxInt64', 'mask.go', 157),
	evalExpr: repo('pkg/colstore/exec', 'evalExpr', 'eval.go', 52),
	mergePartials: repo('pkg/colstore/exec', 'mergePartials', 'hashagg.go', 236),
	sortRows: repo('pkg/colstore/exec', 'sortRows', 'sort.go', 27),
	topN: repo('pkg/colstore/exec', '(*topN).push', 'topn.go', 44),
	gcWorker: std('runtime', 'gcBgMarkWorker', 'mgc.go', 1360),
	gcDrain: std('runtime', 'gcDrain', 'mgcmark.go', 1170),
	mcall: std('runtime', 'mcall', 'asm_amd64.s', 458),
	schedule: std('runtime', 'schedule', 'proc.go', 3990)
};

/** The files of the LynxDB functions above that the release tag has; the others get no source link. */
const filesAtTag = new Set([
	'pkg/colstore/exec/filter.go',
	'pkg/colstore/exec/plan.go',
	'pkg/colstore/part/reader.go',
	'pkg/vec/hash128.go',
	'pkg/vec/keypartitions.go',
	'pkg/vec/mask.go'
]);

function link(f: FunctionDef): ProfileFunction['link'] {
	const file = f.path.slice(f.path.lastIndexOf('/') + 1);
	let url: string | null;
	if (f.origin === 'repo') {
		const path = f.path.slice(lynxdb.length + 1);
		url = filesAtTag.has(path) ? `${lynxdbSourceUrl(version, path)}#L${f.line}` : null;
	} else if (f.origin === 'std') {
		url = `https://github.com/golang/go/blob/${goVersion}/src/${f.path}#L${f.line}`;
	} else {
		url = `https://github.com/pierrec/lz4/blob/v4.1.21/${f.path.slice(lz4.length + 1)}#L${f.line}`;
	}
	return { path: f.path, file, line: f.line, endLine: null, url };
}

/** A frame of a call tree: function key, percent of the total with callees, callees. */
type Frame = [string, number, Frame[]?];

/**
 * Builds the functions and the FlameNode tree of a profile from frames in
 * percent of total, with the children of each node sorted by value, largest
 * first, as the API sends them.
 */
export function buildProfile(
	frames: Frame[],
	wallSec: number,
	cpuSec: number,
	file: string
): QueryProfile {
	const total = cpuSec * 1e9;
	const index = new Map<string, number>();
	const list: ProfileFunction[] = [];

	function node([key, pct, children = []]: Frame): FlameNode {
		const def = functions[key];
		let f = index.get(key);
		if (f === undefined) {
			f = list.length;
			index.set(key, f);
			list.push({
				name: def.name,
				short: def.short,
				pkg: def.pkg,
				link: link(def),
				origin: def.origin,
				flat: 0,
				cum: 0,
				baseFlat: null,
				baseCum: null
			});
		}
		const v = (pct / 100) * total;
		const c = children.map(node).sort((a, b) => b.v - a.v);
		const s = v - c.reduce((sum, n) => sum + n.v, 0);
		list[f].flat += s;
		list[f].cum += v;
		return c.length > 0 ? { f, v, s, c } : { f, v, s };
	}

	const c = frames.map(node).sort((a, b) => b.v - a.v);
	const root: FlameNode = { f: -1, v: total, s: total - c.reduce((sum, n) => sum + n.v, 0), c };
	return { wallSec, total, functions: list, root, file };
}

const gc: Frame[] = [
	['gcWorker', 2.4, [['gcDrain', 2.2]]],
	['mcall', 1.3, [['schedule', 1.1]]]
];

function insight(
	query: string,
	stages: Stage[],
	explain: string,
	profile: QueryProfile
): QueryInsight {
	return { suite: 'jsonbench', query, version, stages, explain, profile };
}

export const insights: QueryInsight[] = [
	insight(
		'q1',
		[
			{ label: 'scan and decode', pct: 46 },
			{ label: 'hash group by collection', pct: 41 },
			{ label: 'merge partials', pct: 9 },
			{ label: 'sort, output', pct: 4 }
		],
		`scan bluesky: 412 parts, 61,208 blocks
  no filter: every block read
  columns: commit.collection
hash aggregate by commit.collection
  count() over dictionary codes
sort - count
rows 333 · read 6.2 GiB · peak memory 1.4 GiB`,
		buildProfile(
			[
				[
					'run',
					97.0,
					[
						[
							'scanParts',
							94.1,
							[
								[
									'column',
									44.8,
									[
										['uncompress', 21.3],
										['decodeDict', 17.6],
										['readBlock', 4.9]
									]
								],
								['hashAggAdd', 46.2, [['addDictCodes', 39.5]]]
							]
						],
						['mergePartials', 2.3],
						['sortRows', 0.2]
					]
				],
				['gcWorker', 1.8, [['gcDrain', 1.7]]],
				['mcall', 1.0, [['schedule', 0.9]]]
			],
			0.312,
			7.79,
			'q1.cpu.pprof'
		)
	),
	insight(
		'q2',
		[
			{ label: 'scan and decode', pct: 38 },
			{ label: 'filter kind, operation', pct: 14 },
			{ label: 'hash group by collection', pct: 19 },
			{ label: 'distinct_count(did)', pct: 25 },
			{ label: 'sort, output', pct: 4 }
		],
		`scan bluesky: 412 parts, 61,208 blocks
  token filter: kind='commit', commit.operation='create'
    blocks read 23,904 of 61,208 (39%)
  columns: kind, commit.operation, commit.collection, did
hash aggregate by commit.collection
  count(), distinct_count(did) over 128-bit hashes
sort - count, commit.collection
rows 129 · read 41.6 GiB · peak memory 6.1 GiB`,
		buildProfile(
			[
				[
					'run',
					96.1,
					[
						[
							'scanParts',
							93.0,
							[
								[
									'column',
									33.4,
									[
										['uncompress', 14.2],
										['decodeDict', 11.8],
										['readBlock', 5.1]
									]
								],
								[
									'filterBlock',
									15.6,
									[
										['mayContain', 4.3],
										['maskEq8', 9.4]
									]
								],
								[
									'hashAggAdd',
									41.7,
									[
										['hash128', 7.9],
										['setAdd', 23.6, [['setGrow', 3.8]]],
										['keyPartitions', 6.2]
									]
								]
							]
						],
						['mergePartials', 2.1],
						['sortRows', 0.6]
					]
				],
				...gc
			],
			2.904,
			71.4,
			'q2.cpu.pprof'
		)
	),
	insight(
		'q3',
		[
			{ label: 'scan and decode', pct: 34 },
			{ label: 'filter kind, operation, collection', pct: 21 },
			{ label: 'hour(_time)', pct: 12 },
			{ label: 'hash group by collection, hour', pct: 27 },
			{ label: 'sort, output', pct: 6 }
		],
		`scan bluesky: 412 parts, 61,208 blocks
  token filter: kind='commit', commit.operation='create',
                commit.collection in (3 values)
    blocks read 18,377 of 61,208 (30%)
  columns: kind, commit.operation, commit.collection, _time
eval hour_of_day = hour(_time)
hash aggregate by commit.collection, hour_of_day
  count()
sort hour_of_day, commit.collection
rows 72 · read 14.9 GiB · peak memory 2.2 GiB`,
		buildProfile(
			[
				[
					'run',
					96.4,
					[
						[
							'scanParts',
							93.6,
							[
								[
									'column',
									31.2,
									[
										['uncompress', 13.0],
										['decodeDict', 9.7],
										['readBlock', 6.4]
									]
								],
								[
									'filterBlock',
									21.4,
									[
										['mayContain', 6.1],
										['maskEq8', 8.2],
										['maskIn', 5.9]
									]
								],
								['evalHour', 11.8, [['timeHour', 8.9]]],
								[
									'hashAggAdd',
									27.1,
									[
										['hash128', 9.3],
										['setAdd', 12.6]
									]
								]
							]
						],
						['mergePartials', 2.0],
						['sortRows', 0.6]
					]
				],
				['gcWorker', 2.3, [['gcDrain', 2.1]]],
				['mcall', 1.2, [['schedule', 1.0]]]
			],
			1.402,
			34.1,
			'q3.cpu.pprof'
		)
	),
	insight(
		'q4',
		[
			{ label: 'scan and decode', pct: 31 },
			{ label: 'filter kind, operation, collection', pct: 17 },
			{ label: 'hash group by did', pct: 44 },
			{ label: 'top 3, output', pct: 8 }
		],
		`scan bluesky: 412 parts, 61,208 blocks
  token filter: kind='commit', commit.operation='create',
                commit.collection='app.bsky.feed.post'
    blocks read 9,742 of 61,208 (16%)
  columns: kind, commit.operation, commit.collection, did, _time
hash aggregate by did
  min(_time) over 128-bit hashes
top 3 by first_post_ts
rows 3 · read 9.8 GiB · peak memory 3.6 GiB`,
		buildProfile(
			[
				[
					'run',
					96.8,
					[
						[
							'scanParts',
							92.4,
							[
								[
									'column',
									30.6,
									[
										['uncompress', 14.8],
										['decodeDict', 8.3],
										['readBlock', 6.1]
									]
								],
								[
									'filterBlock',
									16.9,
									[
										['mayContain', 5.2],
										['maskEq8', 10.1]
									]
								],
								[
									'hashAggAdd',
									43.5,
									[
										['hash128', 8.8],
										['setAdd', 21.4, [['setGrow', 5.7]]],
										['minInt64', 7.6]
									]
								]
							]
						],
						['mergePartials', 3.6],
						['topN', 0.5]
					]
				],
				['gcWorker', 2.0, [['gcDrain', 1.9]]],
				['mcall', 1.1, [['schedule', 0.9]]]
			],
			0.711,
			17.2,
			'q4.cpu.pprof'
		)
	),
	insight(
		'q5',
		[
			{ label: 'scan and decode', pct: 30 },
			{ label: 'filter kind, operation, collection', pct: 16 },
			{ label: 'hash group by did', pct: 46 },
			{ label: 'top 3, output', pct: 8 }
		],
		`scan bluesky: 412 parts, 61,208 blocks
  token filter: kind='commit', commit.operation='create',
                commit.collection='app.bsky.feed.post'
    blocks read 9,742 of 61,208 (16%)
  columns: kind, commit.operation, commit.collection, did, _time
hash aggregate by did
  min(_time), max(_time) over 128-bit hashes
eval activity_span = timestampdiff(MILLISECOND, tmin, tmax)
top 3 by activity_span desc
rows 3 · read 9.8 GiB · peak memory 3.9 GiB`,
		buildProfile(
			[
				[
					'run',
					96.9,
					[
						[
							'scanParts',
							92.0,
							[
								[
									'column',
									29.8,
									[
										['uncompress', 14.1],
										['decodeDict', 8.2],
										['readBlock', 6.0]
									]
								],
								[
									'filterBlock',
									16.2,
									[
										['mayContain', 5.0],
										['maskEq8', 9.7]
									]
								],
								[
									'hashAggAdd',
									44.6,
									[
										['hash128', 8.6],
										['setAdd', 20.9, [['setGrow', 5.5]]],
										['minMaxInt64', 9.8]
									]
								]
							]
						],
						['mergePartials', 3.5],
						['evalExpr', 0.9],
						['topN', 0.4]
					]
				],
				['gcWorker', 2.0, [['gcDrain', 1.8]]],
				['mcall', 1.0, [['schedule', 0.8]]]
			],
			0.664,
			16.3,
			'q5.cpu.pprof'
		)
	)
];
