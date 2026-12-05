# nsop

nsop is the benchmark site of [LynxDB](https://github.com/lynxbase/lynxdb). It runs
the Go micro benchmarks of a repository at a commit, stores the results with their
CPU and heap profiles and the source files the profiles name, and serves a site that
shows each release, compares any two runs the way benchstat does, and opens every
benchmark with its history, flame graph and source at the commit of the run.

The product is described in [docs/product.md](docs/product.md), the design of the
store, API and code in [docs/architecture.md](docs/architecture.md).

## Build

Needs Go 1.27.4 or later and Node (built and tested with Node 26).

```sh
make build        # builds the web app, embeds it and writes bin/nsop
```

## Benchmark a commit

```sh
bin/nsop run --repo ~/src/lynxdb --ref v26.12.2.9-stable --data ./data
```

`run` clones the repository at `--repo` (a local path or a URL; the original is never
modified), builds the test binaries of every package with
benchmarks, runs each benchmark `--count` times (10 by default) with a CPU and a heap
profile, and imports the run into the results store in `./data`. `--ref` takes a tag,
a branch or a commit. A commit with a release tag becomes a release run; pass
`--kind nightly` for a scheduled run on a branch. `--packages` and `--bench` limit
what runs, `--benchtime` and `--timeout` set the cost of one benchmark.

To run on one machine and store on another, write a bundle with `--out <dir>` instead
of `--data`, then import or upload it:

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

The server reads the store directory and notices new runs without a restart. Uploads
are accepted only when `NSOP_UPLOAD_TOKEN` is set in its environment.

The store is a directory of JSON files, raw `go test` output and `.pprof` files, one
directory per run, plus content-addressed source files. It can be copied, backed up
or synced to object storage as it is; `nsop import --reindex` rebuilds the derived
files after an upgrade.

## Develop

```sh
make test                      # Go tests
make web-check                 # type check, lint and tests of the web app
bin/nsop serve --data ./data   # API on :8080
cd web && npm run dev          # web app with hot reload, proxies /api to :8080
```

Set `NSOP_API` to point the dev server at an API on another address.
