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
