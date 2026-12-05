#!/bin/sh
# usage: notes.sh [<tag> <previous release tag or ""> <commit>]
# Prints the notes of the release that tags <commit> as <tag>: the changelog
# section of the commits after <previous release tag>. Without arguments,
# prints what a release tagged at HEAD would say.
set -eu

cd "$(dirname -- "$0")/../.."

# GitHub refuses a release whose notes are longer than 125000 characters.
limit=120000

tag=${1:-}
previous=${2:-}
commit=$(git rev-parse --verify "${3:-HEAD}^{commit}")

# A release candidate is not a release, so the notes start after the last
# release proper, as the sections of CHANGELOG.md do.
if [ $# -eq 0 ]; then
    previous=$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' \
        --exclude '*-*' "$commit" 2>/dev/null || true)
fi
range=$commit
[ -z "$previous" ] || range=$previous..$commit

if [ -z "$tag" ]; then
    exec git-cliff --strip all "$range"
fi

# Behind a pipe, a failure of git-cliff would leave notes that say nothing.
notes=$(mktemp)
trap 'rm -f "$notes"' EXIT
git-cliff --tag "$tag" --strip all "$range" >"$notes"
LC_ALL=C awk -v limit="$limit" '
    { size += length($0) + 1 }
    size > limit { cut = 1; exit }
    { print }
    END { if (cut) print "\nThe list is cut short here; the link below shows every change." }' "$notes"
[ -z "$previous" ] ||
    printf '\n[Every change](https://github.com/lynxbase/nsop/compare/%s...%s)\n' \
        "$previous" "$tag"
