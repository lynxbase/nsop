#!/bin/sh
# usage: run.sh [<case>...]
# Packs stand-ins for nsop with tools/dist/package.sh, lays them out as the
# download site a release publishes, and checks what the installer does with
# that site, which it reads from the disk. A stand-in is a script that answers
# nsop version --short, so one runs on every machine.
# Cases: host runs the installer on this machine; debian and alpine run it in
# containers, as root under dash and as an ordinary user under BusyBox, and
# need Docker. The default is all of them.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"

[ $# -gt 0 ] || set -- host debian alpine

work=$root/dist/test
rm -rf "$work"
mkdir -p "$work"

# release <version> <directory> [<note>]: packs a stand-in of every platform
# as that release into the directory.
release()
{
    for platform in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
        mkdir -p "$work/stage/$platform"
        cat >"$work/stage/$platform/nsop" <<STANDIN
#!/bin/sh
# nsop $1 $platform
[ "\$*" = "version --short" ] || exit 2
echo $1 ${3:-}
STANDIN
    done
    NSOP_VERSION=$1 tools/dist/package.sh "$work/stage" "$2" >/dev/null
}

newest=0.10.0
older=0.9.2
candidate=1.0.0-rc.1
release "$newest" "$work/releases/v$newest"
release "$older" "$work/releases/v$older"
release "$candidate" "$work/releases/v$candidate"

site=$work/site
tools/release/site.sh "$work/releases" "$site"

if [ "$(cat "$site/latest")" != "$newest" ]; then
    echo "run.sh: latest holds '$(cat "$site/latest")', expected '$newest'" >&2
    exit 1
fi
cmp -s "$site/install.sh" packaging/install.sh || {
    echo "run.sh: the site does not serve the installer of the newest release" >&2
    exit 1
}

# A site of candidates alone names no release to install by default.
mkdir -p "$work/early/v$candidate"
cp "$work/releases/v$candidate"/* "$work/early/v$candidate/"
tools/release/site.sh "$work/early" "$work/early-site"
if [ -e "$work/early-site/latest" ] || [ -e "$work/early-site/install.sh" ]; then
    echo "run.sh: a site of candidates alone names a newest release" >&2
    exit 1
fi

# The same site with other archives under the names of the release, which
# its checksums do not match.
bad=$work/bad
release "$newest" "$bad/dist/v$newest" '# replaced'
cp "$site/latest" "$bad/"
cp "$site/dist/v$newest/SHA256SUMS" "$bad/dist/v$newest/"

for case in "$@"; do
    echo "== $case"
    case $case in
    host)
        mkdir -p "$work/home"
        env -i HOME="$work/home" PATH=/usr/bin:/bin:/usr/sbin:/sbin \
            sh test/packaging/check.sh "$site" "$bad" "$newest" "$older" "$candidate"
        ;;
    debian | alpine)
        image=nsop-test-$case
        docker build -q -t "$image" -f "test/packaging/images/$case.Dockerfile" \
            test/packaging/images >/dev/null
        docker run --rm --entrypoint sh \
            -v "$work:/work:ro" -v "$root/test/packaging:/checks:ro" \
            "$image" /checks/check.sh --default-dir \
            /work/site /work/bad "$newest" "$older" "$candidate"
        ;;
    *)
        echo "run.sh: unknown case: $case" >&2
        exit 1
        ;;
    esac
done
