#!/bin/sh
# usage: build.sh [<os>-<arch>...]
# Builds the release binary of every platform, or of the ones named, with the
# web app in web/build embedded, and stages each in dist/stage/<os>-<arch>/.
# NSOP_VERSION and NSOP_COMMIT override what git reports.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"

platforms='linux-amd64 linux-arm64 darwin-amd64 darwin-arm64'
[ $# -eq 0 ] || platforms=$*

if [ ! -f web/build/index.html ]; then
    echo "build.sh: web/build holds no web app; run mise run web:build first" >&2
    exit 1
fi

version=${NSOP_VERSION:-$(tools/release/version.sh)}
ldflags="-s -w $(tools/dist/ldflags.sh)"
host=$(go env GOHOSTOS)-$(go env GOHOSTARCH)

for platform in $platforms; do
    case $platform in
    linux-amd64 | linux-arm64 | darwin-amd64 | darwin-arm64) ;;
    *)
        echo "build.sh: unknown platform: $platform" >&2
        exit 1
        ;;
    esac
    os=${platform%-*}
    arch=${platform#*-}

    stage=dist/stage/$platform
    rm -rf "$stage"
    mkdir -p "$stage"
    env CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
        go build -trimpath -ldflags "$ldflags" -o "$stage/nsop" ./cmd/nsop

    if [ "$platform" = "$host" ]; then
        reported=$("$stage/nsop" version --short)
        if [ "$reported" != "$version" ]; then
            echo "build.sh: built '$reported', expected '$version'" >&2
            exit 1
        fi
    fi
done

ls -l dist/stage/*/
