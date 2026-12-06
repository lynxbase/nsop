// Sample data for the kit page, taken from the mockups.

import type { RunSummary } from '#lib/api/types.ts';

function run(
	ref: string,
	kind: RunSummary['kind'],
	date: string,
	shortCommit: string,
	extra: Partial<RunSummary> = {}
): RunSummary {
	return {
		id: `${date.replace(/[-:]/g, '').slice(0, 15)}Z-${shortCommit}`,
		ref,
		kind,
		version: kind === 'release' ? ref : null,
		label: kind === 'release' ? ref : `main @ ${shortCommit}`,
		commit: shortCommit.padEnd(40, '0'),
		shortCommit,
		branch: kind === 'release' ? null : 'main',
		date,
		status: 'ok',
		repo: 'lynxbase/lynxdb',
		environmentId: 'dc4942fac865',
		// The kit's pickers name runs by ref.
		address: ref,
		benchmarks: 142,
		benchmarksExpected: 142,
		previous: null,
		geomeanPct: null,
		faster: null,
		slower: null,
		failure: null,
		hasLog: true,
		...extra
	};
}

export const runs: RunSummary[] = [
	run('3e1d0a2', 'nightly', '2026-12-05T02:00:00Z', '3e1d0a2'),
	run('26.12.2.9', 'release', '2026-12-05T18:47:02+01:00', 'f1c9b0c'),
	run('26.12.1.106', 'release', '2026-12-04T12:10:00+01:00', '8f35eee'),
	run('26.11.1.896', 'release', '2026-11-23T10:00:00+01:00', 'a2d41b9'),
	run('0.2.5', 'release', '2026-11-02T10:00:00+01:00', '5c07e13'),
	run('0.2.4', 'release', '2026-10-19T10:00:00+02:00', 'e61a0d4'),
	run('0.2.3', 'release', '2026-10-03T10:00:00+02:00', '77b2c90', {
		status: 'partial',
		benchmarks: 118,
		benchmarksExpected: 131
	})
];

export const packages = [
	'pkg/colstore/tokenfilter',
	'pkg/vec',
	'pkg/query',
	'pkg/ingest/pipeline',
	'pkg/colstore'
];

export const command = "go test -run '^$' -bench . -benchmem -count 10 ./pkg/...";

export const output = `goos: linux
goarch: amd64
pkg: github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter
cpu: AMD EPYC 9R14 96-Core Processor
BenchmarkPhrase/literal-16            24000       41213 ns/op    31803.56 MB/s     312 values     0 B/op     0 allocs/op
BenchmarkPhrase/phrase-16             16000       58904 ns/op    22251.80 MB/s     312 values     0 B/op     0 allocs/op
PASS
ok      github.com/lynxbase/lynxdb/pkg/colstore/tokenfilter    98.412s`;

export const query = `source=bluesky
| where kind = 'commit' and commit.operation = 'create'
| stats count() as count, distinct_count(did) as users by commit.collection
| fields commit.collection, count, users
| sort - count, commit.collection`;
