# nsop

<img src="docs/assets/nsop-logo.svg" alt="" width="56" align="right">

nsop runs the Go benchmarks of a repository and serves a site with the results of
every version, comparisons between versions, branches and commits, flame graphs and
the source code of each benchmark. The name is `ns/op`, the unit `go test -bench`
prints for the time of one operation.

![A release with its benchmarks, one benchmark with its history, flame graph and source, a profile diff, a comparison of two versions and the search panel](docs/assets/nsop-demo.gif)

## Quick start

```sh
mise install && mise run build
bin/nsop run --repo <path or URL> --ref <tag, branch or commit> --data ./data
bin/nsop serve --data ./data
```

Open http://localhost:8080. Run `nsop run` again with another `--ref` to have two
runs to compare.

Any Go module with `testing` benchmarks works, and nothing in it has to change.
`nsop run` calls `go test` once per benchmark with CPU and heap profiles and writes
the results, the profiles and the source files they name into a directory of plain
files; `nsop serve` reads that directory, so there is no database.
[docs/architecture.md](docs/architecture.md) has the details.

## Releases

Each release on the [releases page](https://github.com/lynxbase/nsop/releases) has an
archive of `nsop` for Linux and macOS on amd64 and arm64, and `SHA256SUMS`. The
container image `ghcr.io/lynxbase/nsop` is tagged with each version, and `latest`
names the newest release. It runs `nsop serve` as user 65532 on port 8080 and keeps
the store in the volume `/data`:

```sh
docker run -d -p 8080:8080 -v nsop-data:/data \
  -e NSOP_UPLOAD_TOKEN=<token> ghcr.io/lynxbase/nsop:latest
```

A directory mounted from the host instead of the volume must be writable by user
65532. The image holds no `git` and no Go toolchain, so benchmarks run with the
binary of an archive and reach the server as uploads. [RELEASING.md](RELEASING.md)
says what a version promises.

## Build

[mise](https://mise.jdx.dev/) installs Go, Node and the other tools at the versions
`mise.lock` records.

```sh
mise install
mise run build    # builds the web app, embeds it and writes bin/nsop
```

## Benchmark a repository

The machine needs `git` and the Go toolchain the repository builds with.

```sh
bin/nsop run --repo <path or URL> --ref <tag, branch or commit> --data ./data
```

`--repo` takes whatever `git clone` takes: a local path, an HTTPS URL or an SSH
address such as `git@github.com:owner/name.git`. The repository is cloned and never
modified. Useful flags:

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

A run is a release when a release tag points at its commit (`--release-tag` sets the
tag pattern), a nightly when it is a scheduled run on a branch, and a commit run
otherwise. On the site a run is addressed by its version, tag, commit hash or branch
name, and the Compare screen takes any two of them.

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

A run of 277 benchmarks, 10 samples each, with CPU and heap profiles takes about
18 MB. Back the store up by copying the directory. Files are never rewritten, which makes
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
mise run test          # Go tests
mise run test:web      # tests of the web app
mise run lint          # Go, web app, shell scripts, workflows and commit subjects
mise run dev           # builds bin/nsop and serves ./data on :8080
mise run web:dev       # web app with hot reload, proxies /api to :8080
mise run ci            # what continuous integration runs
```

Set `NSOP_API` to point the dev server at an API on another address. `mise tasks`
lists every task, and [CONTRIBUTING.md](CONTRIBUTING.md) the commit format.

```
cmd/nsop        the binary: run, import, serve, version
internal/       runner, importer, store, statistics, profiles, search, API
web/            SvelteKit app, embedded into the binary from web/build
docs/           product description, architecture, design mockups
tools/          build, release and lint scripts that the mise tasks run
```

[docs/product.md](docs/product.md) describes what each screen shows.
[docs/architecture.md](docs/architecture.md) has the store format, the API and the
routes in full.

## Who uses it

nsop was written for [LynxDB](https://github.com/lynxbase/lynxdb), a log analytics
database, to follow its releases and nightly builds. The benchmark names in this
README come from LynxDB.

One part of the web app is still specific to LynxDB: the Systems and Query screens
compare it with other databases on JSONBench and ClickBench. They are drawn from
fixture data in the web app and have no runner yet.
