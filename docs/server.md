# Serve and deploy

```sh
nsop serve --data ./data --addr :8080
```

The server reads the store, a directory of plain files or an
[S3 bucket](s3.md), so there is no database. It notices new runs in the store
without a restart.

`POST /api/v1/runs` accepts uploads only when `NSOP_UPLOAD_TOKEN` is set in the
server's environment. An upload may hold up to 1 GiB of files, unpacked in the
temporary directory (`TMPDIR`) during the import.

## API

The site reads a JSON API under `/api/v1`, and scripts and agents can read it
too. [openapi.yaml](../openapi.yaml) describes every endpoint, parameter, field
and error in OpenAPI 3.1, with the rules for naming runs and the search syntax,
and every server serves the copy it was built with:

```sh
curl http://localhost:8080/api/v1/openapi.yaml
```

The server also describes itself to AI agents and scripts at `/llms.txt`: what
the numbers mean, the API calls that answer common questions and the
downloads.

## Deploy

The server is one binary and one store. On a host or container platform with
a persistent disk, mount the disk at the `--data` path. Without one, point
`--data` at a bucket; the server then keeps no state of its own. One instance
is enough. [install.md](install.md#container-image) describes the container
image.

The server serves the newest 100 runs of the store by start time, across all
repositories. Older runs stay in the store, but the server does not list them,
resolve refs to them or search them, and a repository whose runs are all older
is not shown. When a new run arrives, the oldest served run drops out.

In memory the server keeps the parsed files of the served runs as pages read
them, the comparisons of the 256 most recently used pairs of runs (the
Releases page needs the comparison of every served run with its previous run),
the search indexes of the 16 most recently searched runs and up to 64 parsed
profiles and profile trees; over a bucket also up to 64 MiB of small files.
With runs of 277 benchmarks and their profiles, on macOS, a server over a
store of 500 runs used about 200 MB after start and 1.3 GB after every served
run had been opened and searched and 2000 pairs of runs compared. Its live
heap stayed near 600 MB through 8000 compares; the rest is memory the Go
runtime had not returned to the system.

The binary speaks plain HTTP. Put a reverse proxy or a load balancer in front
for TLS. Hashed assets are served as `immutable` and API responses carry ETags,
so a CDN in front needs no extra rules.

A run of 277 benchmarks, 10 samples each, with CPU and heap profiles takes
about 18 MB. Back the store up with `nsop sync` to another directory or bucket,
and restore it the same way. Files of stored runs change only when a run is
imported again or reindexed, so the copy is incremental.

nsop 0.3.0 and older stored a benchmark whose name extends another's, such
as `BenchmarkOps/And/Dense/ByRow` next to `BenchmarkOps/And/Dense`, twice:
from its own go test call and from the call of the shorter name, which ran
it too. The server shows each benchmark once, the result of its own call,
and logs `run holds benchmarks twice; served once` with the run's id. To
remove the other result from the store, reindex the run with nsop 0.3.1 or
newer on a machine that can write to the store:

```
$ nsop import --data s3://<bucket> --reindex 20261206T194353Z-0a693a0
20261206T194353Z-0a693a0	370 benchmarks	ok
```

The reindex rebuilds the run's `results.json` and `functions.json` from what
the runner wrote. The run's id, `run.json`, `benchmarks.json`, log, go test
output, profiles and sources stay as they are, and so does the result of
every other benchmark; a second reindex changes nothing. A run whose
`run.json` is not in the store yet, as one still being written, is refused:
`nsop: reindex: read run <id>: ... run.json: no such file or directory`. A
running server reads the run again within its `--poll` interval, without a
restart.

nsop 0.3.1 and older listed a recursive function under test of a benchmark
once per recursive call, as `opt.prune` twice under
`BenchmarkStagesTypical/Timechart/Optimize`. The server lists it once; a
reindex with nsop 0.4.0 or newer rewrites `functions.json` with it once.
