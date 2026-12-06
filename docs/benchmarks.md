# Run benchmarks

Any Go module with `testing` benchmarks works, and nothing in it has to
change. The machine needs `git` and the Go toolchain the repository builds
with.

```sh
nsop run --repo <path or URL> --ref <tag, branch or commit> --data ./data
```

`--repo` takes whatever `git clone` takes: a local path, an HTTPS URL or an SSH
address such as `git@github.com:owner/name.git`. The repository is cloned and
never modified. `nsop run` calls `go test` once per benchmark with CPU and heap
profiles and writes the results, the profiles and the source files they name
into the store. go test also runs every benchmark whose name extends the one
asked for, so for a benchmark whose name is a prefix of another's, such as
`BenchmarkOps/And/Dense` next to `BenchmarkOps/And/Dense/ByRow`, nsop passes
`-test.skip` for the longer names (Go 1.20 or newer), which it measures in
calls of their own; its results and profiles hold that benchmark alone.
Useful flags:

| Flag | Meaning | Default |
|---|---|---|
| `--packages` | package patterns, comma-separated | `./...` |
| `--bench` | regexp of top-level benchmark names | all |
| `--count` | samples per benchmark | 10 |
| `--benchtime` | `go test -benchtime` | `1s` |
| `--timeout` | limit of one benchmark call | `10m` |
| `--kind` | `release`, `nightly` or `commit` | from the tag |
| `--branch` | branch the run belongs to | the branch `--ref` names, else `main` |
| `--mutexprofile` | also write a mutex profile | off |
| `--runner-name`, `--runner-note`, `--machine-type`, `--disk` | shown on the site next to the numbers | the host name, no note, no type, no disk |
| `--env-name` | name of the environment, to tell apart machines whose other facts are equal | none |
| `--workdir` | clone and test binaries, reused across runs | a temporary directory |

`nsop run -h` lists the rest.

A run is a release when a release tag points at its commit (`--release-tag`
sets the tag pattern), a nightly when it is a scheduled run on a branch, and a
commit run otherwise. A run belongs to the branch `--ref` names; for a tag or
a commit, give `--branch` when it is not `main`. On the site a run is
addressed by its version, tag, commit hash or branch name (the run with
results of the newest commit on the branch), and the Compare screen takes
any two of them.

## Run on one machine and store on another

Write a bundle with `--out <dir>` instead of `--data`, then import it or upload
it:

```sh
nsop import --data ./data <bundle dir>

tar -czf - -C <bundle dir> . | curl --data-binary @- \
  -H "Authorization: Bearer $NSOP_UPLOAD_TOKEN" -H "Content-Type: application/gzip" \
  https://<host>/api/v1/runs
```

The server accepts uploads only when `NSOP_UPLOAD_TOKEN` is set in its
environment. [server.md](server.md) has the limits.

## Where to run

Run benchmarks on a different machine from the server, and on the same machine
every time. Numbers from two machines are not comparable. A dedicated host or a
fixed cloud instance type with nothing else running gives narrow intervals; a
shared CI runner does not. Pass `--machine-type` and `--runner-note` so the
site says where the numbers come from.

A store can hold runs of several environments, such as the same releases
measured on an amd64 and an arm64 instance. `nsop env` prints what a run
records about the machine and its environment ID, which equal machines with
equal `--machine-type`, `--env-name`, `--runner-note` and `--disk` share. A run
is compared only with runs of its own environment: its previous run, history,
deltas and geomean. The Releases page lists the runs of every environment in
one list, the runs of one revision in adjacent rows, and its Machine column
names each run's machine.

A run's URL names it by a ref and its environment ID:
`/r/26.12.2.9@dc4942fac865`, `/r/main@dc4942fac865`, and the same on its
benchmark pages and in Compare's `base` and `head`. A prefix of 6 or more hex
digits of the ID works when it names one environment. A ref without an
environment resolves as follows, and the page redirects to the URL with the
environment of the run it named:

- a run id names that run;
- a version, tag or commit names the run of the environment that measured it
  first: the earliest start among its runs with results, else among all its
  runs, so that a link keeps naming the same run when another environment
  measures the release later;
- `latest` and a branch name the newest of what each environment resolves
  them to.

A typical setup is a CI job on that machine, started by a release tag and by a
nightly schedule, that runs `nsop run --out` and uploads the bundle with the
token.
