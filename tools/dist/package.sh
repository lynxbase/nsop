#!/bin/sh
# usage: package.sh [<stage directory> <output directory>]
# Turns every tree under dist/stage into the release archive
# dist/nsop-<version>-<os>-<arch>.tar.gz, which holds the binary, the README
# and the license. Adds the installer and dist/SHA256SUMS, which lists them
# all. The same staged binaries give the same archives. With two arguments it
# reads the trees and writes the files there instead. NSOP_VERSION overrides
# the version git reports.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
case $# in
0) set -- "$root/dist/stage" "$root/dist" ;;
2) ;;
*)
    echo "usage: package.sh [<stage directory> <output directory>]" >&2
    exit 2
    ;;
esac
mkdir -p "$2"
stages=$(CDPATH='' cd -- "$1" && pwd)
dist=$(CDPATH='' cd -- "$2" && pwd)
cd "$root"

version=${NSOP_VERSION:-$(tools/release/version.sh)}
SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct)}
export SOURCE_DATE_EPOCH

# stamp <tree>: gives every file the time of the commit.
stamp()
{
    if touch -d "@$SOURCE_DATE_EPOCH" "$1" 2>/dev/null; then
        find "$1" -exec touch -d "@$SOURCE_DATE_EPOCH" {} +
    else
        find "$1" -exec env TZ=UTC0 \
            touch -t "$(date -u -r "$SOURCE_DATE_EPOCH" +%Y%m%d%H%M.%S)" {} +
    fi
}

# archive <parent directory> <entry> <output.tar.gz>
archive()
{
    stamp "$1/$2"
    if tar --version 2>/dev/null | grep -q 'GNU tar'; then
        tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$SOURCE_DATE_EPOCH" \
            -C "$1" -cf "$3.tar" "$2"
    else
        tar --no-xattrs --no-mac-metadata --uid 0 --gid 0 --numeric-owner \
            -C "$1" -cf "$3.tar" "$2"
    fi
    gzip -n -9 <"$3.tar" >"$3"
    rm "$3.tar"
}

rm -rf "$dist/work"
rm -f "$dist"/*.tar.gz "$dist/install.sh" "$dist/SHA256SUMS"

found=0
for stage in "$stages"/*; do
    [ -d "$stage" ] || continue
    found=1
    name=nsop-$version-$(basename "$stage")
    tree=$dist/work/$name
    mkdir -p "$tree"
    install -m 0644 README.md LICENSE "$tree/"
    # The mode is set here and not copied: an artifact store between the build
    # and this script does not keep it.
    install -m 0755 "$stage/nsop" "$tree/"
    archive "$dist/work" "$name" "$dist/$name.tar.gz"
done
if [ "$found" -eq 0 ]; then
    echo "package.sh: nothing is staged under $stages; run mise run dist first" >&2
    exit 1
fi
rm -rf "$dist/work"

install -m 0755 packaging/install.sh "$dist/install.sh"

(
    cd "$dist"
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum nsop-*.tar.gz install.sh >SHA256SUMS
    else
        shasum -a 256 nsop-*.tar.gz install.sh >SHA256SUMS
    fi
)

find "$dist" -maxdepth 1 -type f | sort
