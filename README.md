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

On Linux and macOS, on amd64 and arm64, this installs the newest release, and run
again it updates to the newest one:

```sh
curl -fsSL https://nsop.lynxdb.org/install.sh | sh
```

The installer downloads the archive for the machine, checks it against the release's
`SHA256SUMS` and puts `nsop` where one already is, else in `/usr/local/bin` or
`~/.local/bin`. `sh -s -- --version 0.1.0` installs that version and `sh -s -- --help`
lists the other options.

Each release on the [releases page](https://github.com/lynxbase/nsop/releases) has the
same archives of `nsop` for Linux and macOS on amd64 and arm64, and `SHA256SUMS`. The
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
| `--runner-name`, `--runner-note`, `--machine-type`, `--disk` | shown on the site next to the numbers | the host name, no note, no type, no disk |
| `--env-name` | name of the environment, to tell apart machines whose other facts are equal | none |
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

The server notices new runs in the store without a restart. It describes itself
to AI agents and scripts at `/llms.txt`: what the numbers mean, the API calls that
answer common questions and the downloads. `POST /api/v1/runs`
accepts uploads only when `NSOP_UPLOAD_TOKEN` is set in its environment. An upload may
hold up to 1 GiB of files, unpacked in the temporary directory (`TMPDIR`)
during the import.

## API

The site reads a JSON API under `/api/v1`, and scripts and agents can read it too.
[openapi.yaml](openapi.yaml) describes every endpoint, parameter, field and error in
OpenAPI 3.1, with the rules for naming runs and the search syntax, and every server
serves the copy it was built with:

```sh
curl http://localhost:8080/api/v1/openapi.yaml
```

## Store in S3

The store can live in an Amazon S3 bucket, or in a bucket of another service
with the S3 API such as MinIO, Cloudflare R2 or Backblaze B2, instead of a
directory. Every command takes `s3://bucket/prefix` wherever it takes a
store:

```sh
bin/nsop run    --repo <path or URL> --ref <ref> --data s3://bucket/prefix
bin/nsop import --data s3://bucket/prefix <bundle dir>
bin/nsop serve  --data s3://bucket/prefix
bin/nsop sync   ./data s3://bucket/prefix
```

The bucket holds the same files as a directory, so `nsop sync` works in both
directions, between two buckets too, and so does `aws s3 sync`. `nsop sync`
copies only what the target lacks, never deletes, and can be run again after
an interruption. `nsop serve` checks a bucket for new runs every 30 seconds
(`--poll`).

Credentials come from the usual AWS sources: `AWS_ACCESS_KEY_ID` and
`AWS_SECRET_ACCESS_KEY` (and `AWS_SESSION_TOKEN`), `AWS_PROFILE` with the
shared config and credentials files, SSO, or the role of the container or
instance. Set the region with `AWS_REGION`. On AWS:

```sh
export AWS_PROFILE=nsop AWS_REGION=eu-central-1
bin/nsop serve --data s3://my-bucket/nsop
```

For another service, give its endpoint in the location or in
`AWS_ENDPOINT_URL_S3`:

```sh
export AWS_ACCESS_KEY_ID=<key> AWS_SECRET_ACCESS_KEY=<secret>
bin/nsop serve --data 's3://nsop/data?endpoint=https://minio.example.com:9000'
```

The location also takes `region`, `path_style=true|false` and `profile`.
Keys never go in the location.

The runner, `nsop import` and the target of `nsop sync` need `s3:ListBucket`
on the bucket for the prefix, and `s3:GetObject`, `s3:PutObject`,
`s3:DeleteObject` and `s3:AbortMultipartUpload` on the objects under the
prefix. The server needs `s3:ListBucket` and `s3:GetObject`, and the write
actions too when it accepts uploads.

So far this has been tested against an S3 test server only, not against AWS or the
services named above.

## Deploy

The server is one binary and one store. On a host or container platform with
a persistent disk, mount the disk at the `--data` path. Without one, point
`--data` at a bucket; the server then keeps no state of its own. One instance
is enough: parsed runs, comparisons and profile trees are cached in memory.

The binary speaks plain HTTP. Put a reverse proxy or a load balancer in front for
TLS. Hashed assets are served as `immutable` and API responses carry ETags, so a CDN
in front needs no extra rules.

A run of 277 benchmarks, 10 samples each, with CPU and heap profiles takes about
18 MB. Back the store up with `nsop sync` to another directory or bucket, and
restore it the same way. Files of stored runs change only when a run is
imported again or reindexed, so the copy is incremental.

Run benchmarks on a different machine from the server, and on the same machine every
time. Numbers from two machines are not comparable. A dedicated host or a fixed cloud
instance type with nothing else running gives narrow intervals; a shared CI runner
does not. Pass `--machine-type` and `--runner-note` so the site says where the
numbers come from. `nsop env` prints what a run records about the machine and the
environment ID that results are compared by.

A typical setup is a CI job on that machine, started by a release tag and by a
nightly schedule, that runs `nsop run --out` and uploads the bundle with the token.

## Develop

```sh
mise run test          # Go tests
mise run test:web      # tests of the web app
mise run test:install  # the installer against a download site on the disk
mise run lint          # Go, web app, shell scripts, workflows and commit subjects
mise run dev           # builds bin/nsop and serves ./data on :8080
mise run web:dev       # web app with hot reload, proxies /api to :8080
mise run ci            # what continuous integration runs
```

Set `NSOP_API` to point the dev server at an API on another address. The
Systems and Query screens appear once the store the API serves has suite
results; `nsop suite import` adds some. `mise tasks` lists every task, and
[CONTRIBUTING.md](CONTRIBUTING.md) the commit format.

```
cmd/nsop        the binary: run, import, serve, sync, env, suite, version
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

Suites compare a project with other systems on one set of queries such as
JSONBench or ClickBench. A repository declares them in `nsop.yaml`; `nsop suite
run` runs one and stores the result, and `nsop suite import` brings in the
published results of other systems. The Systems screen ranks the systems of a
suite and opens each query, and the Releases page shows a release's score next
to its micro benchmarks when both ran in one environment.
[docs/suites.md](docs/suites.md) specifies them.
