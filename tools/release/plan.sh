#!/bin/sh
# usage: plan.sh <tag>
# Refuses a tag that does not name a release, vMAJOR.MINOR.PATCH or a
# candidate vMAJOR.MINOR.PATCH-rc.N, and prints what the release workflow
# needs to know about it, one key=value per line:
#   version     the tag without its v
#   tag         the tag
#   commit      the commit it names
#   previous    the release before it, where its notes start; empty for the first
#   latest      true when it is the newest release, which the image tag latest names
#   prerelease  true for a candidate
set -eu

die()
{
    printf 'plan.sh: %s\n' "$*" >&2
    exit 1
}

[ $# -eq 1 ] || die "usage: plan.sh <tag>"
tag=$1
printf '%s\n' "$tag" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$' ||
    die "$tag names no release: a release is tagged vMAJOR.MINOR.PATCH, a candidate vMAJOR.MINOR.PATCH-rc.N"
commit=$(git rev-parse --verify --quiet "refs/tags/$tag^{commit}") || die "no tag $tag"

# releases: every tag of a release proper, a candidate left out.
releases()
{
    git tag --list 'v[0-9]*' | grep -E '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' || true
}

# The previous release is the nearest one the commit descends from.
previous=
distance=
for release in $(releases); do
    [ "$release" != "$tag" ] || continue
    git merge-base --is-ancestor "$release" "$commit" || continue
    d=$(git rev-list --count "$release..$commit")
    if [ -z "$distance" ] || [ "$d" -lt "$distance" ]; then
        previous=$release
        distance=$d
    fi
done

prerelease=false
latest=false
case $tag in
*-rc.*) prerelease=true ;;
*)
    newest=$({
        releases
        printf '%s\n' "$tag"
    } | sed 's/^v//' | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1)
    [ "v$newest" != "$tag" ] || latest=true
    ;;
esac

printf 'version=%s\n' "${tag#v}"
printf 'tag=%s\n' "$tag"
printf 'commit=%s\n' "$commit"
printf 'previous=%s\n' "$previous"
printf 'latest=%s\n' "$latest"
printf 'prerelease=%s\n' "$prerelease"
