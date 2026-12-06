# nsop

<img src="docs/assets/nsop-logo.svg" alt="" width="56" align="right">

nsop runs the Go benchmarks of a repository and serves a site with the results of
every version, comparisons between versions, branches and commits, flame graphs and
the source code of each benchmark. The name is `ns/op`, the unit `go test -bench`
prints for the time of one operation.

![A release with its benchmarks, one benchmark with its history, flame graph and source, a profile diff, a comparison of two versions and the search panel](docs/assets/nsop-demo.gif)

## Quick start

```sh
curl -fsSL https://nsop.lynxdb.org/install.sh | sh
nsop run --repo <path or URL> --ref <tag, branch or commit> --data ./data
nsop serve --data ./data
```

Open http://localhost:8080. Run `nsop run` again with another `--ref` to have two
runs to compare.

Any Go module with `testing` benchmarks works, and nothing in it has to change. The
machine needs `git` and the Go toolchain the repository builds with. `nsop run`
calls `go test` once per benchmark with CPU and heap profiles and writes the results
into a directory of plain files; `nsop serve` reads that directory, so there is no
database.

## Documentation

- [Install](docs/install.md): the installer, release archives, the container image, building from source
- [Run benchmarks](docs/benchmarks.md): flags, kinds of run, running on one machine and storing on another
- [Serve and deploy](docs/server.md): the server, uploads, TLS, backups
- [Store in S3](docs/s3.md): a bucket in place of the directory, credentials, permissions
- [Suites](docs/suites.md): compare a project with other systems on a set of queries such as ClickBench or JSONBench
- [API](openapi.yaml) and [llms.txt](llms.txt): for scripts and AI agents
- [Screens](docs/product.md) and [architecture](docs/architecture.md): what the site shows, the store format, the routes
- [Contributing](CONTRIBUTING.md) and [releasing](RELEASING.md)

nsop was written for [LynxDB](https://github.com/lynxbase/lynxdb), a log analytics
database, to follow its releases and nightly builds. The recording above shows its
benchmarks.
