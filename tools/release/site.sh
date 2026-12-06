#!/bin/sh
# usage: site.sh <releases directory> <site directory>
# Builds the download site from <releases directory>/<tag>/<release assets>:
# the files of every release under dist/<tag>/, the installer of the newest
# release as install.sh, and latest, which holds the version of that release
# and is what install.sh reads to find it. A candidate is served under dist/
# and is never the newest release.
set -eu

[ $# -eq 2 ] || {
    echo "usage: site.sh <releases directory> <site directory>" >&2
    exit 2
}

releases=$(CDPATH='' cd -- "$1" && pwd)
rm -rf "$2"
mkdir -p "$2/dist"
site=$(CDPATH='' cd -- "$2" && pwd)

for release in "$releases"/v[0-9]*; do
    [ -d "$release" ] || continue
    cp -R "$release" "$site/dist/"
done
if [ -z "$(ls "$site/dist")" ]; then
    echo "site.sh: no release under $releases" >&2
    exit 1
fi

# newest: the version of the highest release, a candidate left out.
newest()
{
    for release in "$releases"/v[0-9]*; do
        [ -d "$release" ] || continue
        tag=${release##*/}
        case $tag in
        *-rc.*) continue ;;
        esac
        printf '%s\n' "${tag#v}"
    done | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1
}

latest=$(newest)
# Candidates alone give no version to install by default.
[ -n "$latest" ] || exit 0

printf '%s\n' "$latest" >"$site/latest"
install -m 0755 "$releases/v$latest/install.sh" "$site/install.sh"
