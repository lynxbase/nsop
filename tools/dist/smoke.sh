#!/bin/sh
# usage: smoke.sh <nsop binary>
#        smoke.sh --archive [<nsop-*.tar.gz>]
#        smoke.sh --image <image>
# Starts nsop serve on an empty store, requests the web app and the list of
# runs, and stops it. --archive first unpacks an archive, by default the one
# of this machine in dist/, and checks what it holds and the version its
# binary reports. --image runs the container image with its default command.
# NSOP_VERSION overrides the version git reports.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)

die()
{
    printf 'smoke.sh: %s\n' "$*" >&2
    exit 1
}

work=$(mktemp -d)
container=
pid=
# On a failure the server's log follows the message.
cleanup()
{
    status=$?
    if [ -n "$pid" ]; then
        kill "$pid" 2>/dev/null || true
        [ "$status" -eq 0 ] || cat "$work/log" >&2
    fi
    if [ -n "$container" ]; then
        [ "$status" -eq 0 ] || docker logs "$container" >&2 || true
        docker rm --force --volumes "$container" >/dev/null 2>&1 || true
    fi
    rm -rf "$work"
}
trap cleanup EXIT

# check <base URL>: the requests every mode makes.
check()
{
    i=0
    until curl --silent --fail --output /dev/null "$1/api/v1/runs"; do
        i=$((i + 1))
        [ "$i" -lt 50 ] || die "no answer from $1 after 10 s"
        sleep 0.2
    done

    curl --silent --show-error --fail --dump-header "$work/headers" "$1/" >"$work/index.html"
    grep -qi '^<!doctype html>' "$work/index.html" || die "/ is not the web app"
    grep -qi '^server: nsop/' "$work/headers" || die "/ names no nsop version in its Server header"

    curl --silent --show-error --fail "$1/api/v1/runs" >"$work/runs.json"
    grep -q '"runs":\[\]' "$work/runs.json" || die "/api/v1/runs of an empty store: $(cat "$work/runs.json")"

    printf 'smoke.sh: %s answers / and /api/v1/runs as %s\n' "$1" \
        "$(sed -n 's/^[Ss]erver: *\(.*\)\r$/\1/p' "$work/headers")"
}

# serve <nsop binary>
serve()
{
    "$1" serve --data "$work/data" --addr 127.0.0.1:0 2>"$work/log" &
    pid=$!
    i=0
    until addr=$(sed -n 's/.*msg=serving .* addr=\([^ ]*\).*/\1/p' "$work/log") && [ -n "$addr" ]; do
        i=$((i + 1))
        if [ "$i" -ge 50 ] || ! kill -0 "$pid" 2>/dev/null; then
            die "$1 serve did not start"
        fi
        sleep 0.2
    done
    check "http://$addr"
    kill -TERM "$pid"
    exited=0
    wait "$pid" || exited=$?
    [ "$exited" -eq 0 ] || die "$1 serve exited with $exited after SIGTERM"
    pid=
}

case ${1:-} in
--archive)
    version=${NSOP_VERSION:-$("$root/tools/release/version.sh")}
    archive=${2:-$root/dist/nsop-$version-$(go env GOOS)-$(go env GOARCH).tar.gz}
    [ -f "$archive" ] || die "no archive $archive; run mise run dist and mise run package first"
    name=$(basename "$archive" .tar.gz)
    tar -xzf "$archive" -C "$work"
    for file in nsop README.md LICENSE; do
        [ -f "$work/$name/$file" ] || die "$archive holds no $name/$file"
    done
    reported=$("$work/$name/nsop" version --short)
    [ "$reported" = "$version" ] || die "$archive reports '$reported', expected '$version'"
    serve "$work/$name/nsop"
    ;;
--image)
    [ $# -eq 2 ] || die "usage: smoke.sh --image <image>"
    user=$(docker image inspect --format '{{.Config.User}}' "$2")
    case $user in
    '' | 0 | 0:* | root | root:*) die "$2 runs as root" ;;
    esac
    container=$(docker run --detach --publish 127.0.0.1::8080 "$2")
    port=$(docker port "$container" 8080/tcp | sed -n '1s/.*://p')
    check "http://127.0.0.1:$port"
    docker stop "$container" >/dev/null
    exited=$(docker inspect --format '{{.State.ExitCode}}' "$container")
    [ "$exited" -eq 0 ] || die "$2 exited with $exited after docker stop"
    ;;
'' | -*)
    die "usage: smoke.sh <nsop binary> | --archive [<archive>] | --image <image>"
    ;;
*)
    serve "$1"
    ;;
esac
