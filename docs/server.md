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
is enough: parsed runs, comparisons and profile trees are cached in memory.
[install.md](install.md#container-image) describes the container image.

The binary speaks plain HTTP. Put a reverse proxy or a load balancer in front
for TLS. Hashed assets are served as `immutable` and API responses carry ETags,
so a CDN in front needs no extra rules.

A run of 277 benchmarks, 10 samples each, with CPU and heap profiles takes
about 18 MB. Back the store up with `nsop sync` to another directory or bucket,
and restore it the same way. Files of stored runs change only when a run is
imported again or reindexed, so the copy is incremental.
