#!/bin/sh
# usage: version.sh
# Prints the version a build of the work tree reports: the tag without its v
# when a release tag points at the commit (0.1.0, 0.2.0-rc.1), else what git
# describe says (0.1.0-3-gabc1234, or the short commit before the first
# release). A work tree with changes adds -dirty.
set -eu

cd "$(dirname -- "$0")/../.."

described=$(git describe --tags --always --abbrev=7 --dirty --match 'v[0-9]*')
printf '%s\n' "${described#v}"
