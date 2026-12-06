# Install

## The installer

On Linux and macOS, on amd64 and arm64, this installs the newest release, and
run again it updates to the newest one:

```sh
curl -fsSL https://nsop.lynxdb.org/install.sh | sh
```

The installer downloads the archive for the machine, checks it against the
release's `SHA256SUMS` and puts `nsop` where one already is, else in
`/usr/local/bin` or `~/.local/bin`. When that directory is not on `PATH`, it
adds a line to the startup file of the shell; `--no-modify-path` leaves the
file alone.

```sh
curl -fsSL https://nsop.lynxdb.org/install.sh | sh -s -- --version 0.1.0
curl -fsSL https://nsop.lynxdb.org/install.sh | sh -s -- --dir ~/bin
curl -fsSL https://nsop.lynxdb.org/install.sh | sh -s -- --help
```

## Release archives

Each release on the [releases page](https://github.com/lynxbase/nsop/releases)
has the same archives of `nsop` for Linux and macOS on amd64 and arm64, and
`SHA256SUMS`. [RELEASING.md](../RELEASING.md) says what a version promises and
how to check an archive's provenance.

## Container image

The image `ghcr.io/lynxbase/nsop` is tagged with each version, and `latest`
names the newest release. It runs `nsop serve` as user 65532 on port 8080 and
keeps the store in the volume `/data`:

```sh
docker run -d -p 8080:8080 -v nsop-data:/data \
  -e NSOP_UPLOAD_TOKEN=<token> ghcr.io/lynxbase/nsop:latest
```

A directory mounted from the host instead of the volume must be writable by
user 65532. The image holds no `git` and no Go toolchain, so benchmarks run
with the binary of an archive and reach the server as
[uploads](benchmarks.md#run-on-one-machine-and-store-on-another).

## Build from source

[mise](https://mise.jdx.dev/) installs Go, Node and the other tools at the
versions `mise.lock` records.

```sh
mise install
mise run build    # builds the web app, embeds it and writes bin/nsop
```

[CONTRIBUTING.md](../CONTRIBUTING.md) lists the other tasks.
