# nsop

<img src="docs/assets/nsop-logo.svg" alt="" width="56" align="right">

nsop runs the Go benchmarks of a repository, stores every run, and serves a site for
reading the results: a table per version, a comparison of any two versions, branches
or commits computed the way benchstat does it, and a page per benchmark with its
history, flame graph and source code. The name is `ns/op`, the unit `go test -bench`
prints for the time of one operation.

It is for answering two questions about a Go project. Did this version get faster or
slower than the last one, and by how much? And where does a benchmark spend its time
and memory, down to the line of code at the commit that was measured?

It works with any Go module that has `testing` benchmarks. Nothing in the benchmarked
repository has to change, and there is no database or other service to run.

## Quick start

```sh
make build
bin/nsop run --repo <path or URL> --ref <tag, branch or commit> --data ./data
bin/nsop serve --data ./data
```

Open http://localhost:8080. Run `nsop run` again with another `--ref` to have two
runs to compare.

## How it works

```
repository at a commit
        │  nsop run        go test per benchmark, profiles, source capture
        ▼
   run bundle (a directory)
        │  nsop import     parse output, index profiles, store sources
        ▼
   results store (a directory)
        │  nsop serve      statistics, profile views, search
        ▼
   /api/v1 (JSON)  ──►  web app
```

One binary does all three steps. The store is a directory of JSON files, raw
`go test` output and `.pprof` files, and the server reads it into memory.

`nsop run` clones the repository, builds the test binary of every package that has
benchmarks, and lists the benchmarks, sub-benchmarks included. It then calls the test
binary once per benchmark with `-test.count`, a CPU profile and a heap profile. One
call per benchmark is what ties a profile to exactly one benchmark. A call that
exceeds `--timeout` is killed and the run is stored as partial.

`nsop import` parses the output with the `golang.org/x/perf` packages that benchstat
uses. A benchmark is identified by its package path inside the module and its full
name: `pkg/colstore/tokenfilter` and `BenchmarkPhrase/phrase`. The same key in two
runs is the same benchmark, which is how history and comparison line up. The
`-N` GOMAXPROCS suffix is not part of the name. Units are tidied as benchstat does
(`ns/op` becomes `sec/op`), and values from `b.ReportMetric` are kept as custom
metrics.

Statistics follow benchstat: the median of the samples, its 95% confidence interval,
and a Mann-Whitney U test between two runs. A change counts only when p < 0.05.
Summaries are geometric means.

### Source at the commit of the run

The site never fetches code from the network. The runner builds with `-trimpath`, so
profiles name files by import path, and it copies every file a profile names plus the
`_test.go` files of benchmarked packages into the bundle. The importer stores them
once by content hash. Code shown next to a profile is therefore the code that ran.

Links out are built from the same paths:

| File belongs to | Link |
|---|---|
| the benchmarked module | `github.com/<owner>/<repo>/blob/<commit>/<path>#L<line>` |
| a dependency | its repository at the module version, or pkg.go.dev |
| the standard library | `github.com/golang/go/blob/go<version>/src/<path>#L<line>` |

The GitHub owner and name come from the origin URL of the clone, or from `--github`.

### Runs and versions

A run is a release when a release tag points at its commit. The version is the tag
without `v` and without `-stable` or `-lts`; `--release-tag` sets the tag pattern for
repositories that name releases differently. A nightly is a scheduled run on a
branch, and anything else is a commit run: a feature branch, a pull request, a
single commit.

A run is addressed by its version, its tag, a commit hash, a branch name (the newest
run on that branch) or `latest`. The Compare screen takes any two of these, so a
branch can be compared with a release, or two commits with each other.

Each run is compared with its previous run: for a release the release before it, for
a nightly the previous nightly on the same branch, for a commit run the newest release
among its ancestors. `run.json` also stores the commits since the parent release, so
the Compare screen lists what changed between two versions without git access.

### Store layout

```
<data>/
  runs/<id>/
    run.json          what was run, where and how; commits since the parent release
    benchmarks.json   one entry per go test call: output file, profiles, status
    log.txt           runner log
    raw/NNNN.txt      go test output of one call
    profiles/NNNN.cpu.pprof, NNNN.mem.pprof
    results.json      benchmark × metric × sample rows        (written by import)
    functions.json    functions of the profiles, for search   (written by import)
    sources.json      source path → blob hash                 (written by import)
  blobs/<aa>/<sha256> source files, shared by all runs
```

A run id is the UTC start time and the short commit, `20261205T174702Z-e394d3a`.
Every file is written once, under a temporary name and then renamed. The three files
written by import can be rebuilt from the rest with `nsop import --reindex`.

A run of 277 benchmarks, 10 samples each, with CPU and heap profiles takes about
18 MB.

## Build

Needs Go 1.27.4 or later and Node (built and tested with Node 26).

```sh
make build        # builds the web app, embeds it and writes bin/nsop
```

## Benchmark a repository

The machine needs `git` and the Go toolchain the repository builds with.

```sh
bin/nsop run --repo <path or URL> --ref <tag, branch or commit> --data ./data
```

The repository at `--repo` is cloned and never modified. Useful flags:

| Flag | Meaning | Default |
|---|---|---|
| `--packages` | package patterns, comma-separated | `./...` |
| `--bench` | regexp of top-level benchmark names | all |
| `--count` | samples per benchmark | 10 |
| `--benchtime` | `go test -benchtime` | `1s` |
| `--timeout` | limit of one benchmark call | `10m` |
| `--kind` | `release`, `nightly` or `commit` | from the tag |
| `--mutexprofile` | also write a mutex profile | off |
| `--runner-name`, `--runner-note`, `--machine-type` | shown on the site next to the numbers | the host name, no note, no type |
| `--workdir` | clone and test binaries, reused across runs | a temporary directory |

`nsop run -h` lists the rest.

To run on one machine and store on another, write a bundle with `--out <dir>` instead
of `--data`, then import it or upload it:

```sh
bin/nsop import --data ./data <bundle dir>

tar -czf - -C <bundle dir> . | curl --data-binary @- \
  -H "Authorization: Bearer $NSOP_UPLOAD_TOKEN" -H "Content-Type: application/gzip" \
  https://<host>/api/v1/runs
```

## Serve

```sh
bin/nsop serve --data ./data --addr :8080
```

The server notices new runs in the store without a restart. `POST /api/v1/runs`
accepts uploads only when `NSOP_UPLOAD_TOKEN` is set in its environment. An upload may
hold up to 1 GiB of files.

## Deploy

The server is one binary and one directory, so any host or container platform with a
persistent disk will do. Mount the disk at the `--data` path. One
instance is enough: parsed runs, comparisons and profile trees are cached in memory.

The binary speaks plain HTTP. Put a reverse proxy or a load balancer in front for
TLS. Hashed assets are served as `immutable` and API responses carry ETags, so a CDN
in front needs no extra rules.

Back the store up by copying the directory. Files are never rewritten, which makes
`rclone sync` or `aws s3 sync` to a bucket incremental. The server reads a local
directory, so restoring means syncing back to disk.

Run benchmarks on a different machine from the server, and on the same machine every
time. Numbers from two machines are not comparable. A dedicated host or a fixed cloud
instance type with nothing else running gives narrow intervals; a shared CI runner
does not. Pass `--machine-type` and `--runner-note` so the site says where the
numbers come from.

A typical setup is a CI job on that machine, started by a release tag and by a
nightly schedule, that runs `nsop run --out` and uploads the bundle with the token.

## Develop

```sh
make test                      # Go tests
make web-check                 # type check, lint and tests of the web app
bin/nsop serve --data ./data   # API on :8080
cd web && npm run dev          # web app with hot reload, proxies /api to :8080
```

Set `NSOP_API` to point the dev server at an API on another address.

```
cmd/nsop        the binary: run, import, serve
internal/       runner, importer, store, statistics, profiles, search, API
web/            SvelteKit app, embedded into the binary from web/build
docs/           product description, architecture, design mockups
```

[docs/product.md](docs/product.md) describes what each screen shows.
[docs/architecture.md](docs/architecture.md) has the store format, the API and the
routes in full.

## Who uses it

nsop was written for [LynxDB](https://github.com/lynxbase/lynxdb), a log analytics
database, to follow its releases and nightly builds. The benchmark names in this
README come from LynxDB.

Two parts of the web app are still specific to LynxDB. The header links to its
repository and benchmark notes. The Systems and Query screens compare LynxDB with
other databases on JSONBench and ClickBench; they are drawn from fixture data in the
web app and have no runner yet.
