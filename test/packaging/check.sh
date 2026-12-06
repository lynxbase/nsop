#!/bin/sh
# usage: check.sh [--default-dir] <site> <bad site> <newest> <older> <candidate>
# Runs the installer of the download site in the directory <site> and checks
# what it installs. The site holds the releases <newest> and <older> and the
# candidate <candidate>. <bad site> serves archives that do not match their
# checksums. With --default-dir it also installs where the installer chooses
# to, which only a throwaway machine should allow.
set -eu

default_dir=0
if [ "${1:-}" = --default-dir ]; then
    default_dir=1
    shift
fi
site=$1
bad=$2
newest=$3
older=$4
candidate=$5

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT

fail()
{
    echo "check.sh: $*" >&2
    exit 1
}

# install <site> <directory> [<installer option>...]
install()
{
    base=$1
    dir=$2
    shift 2
    NSOP_INSTALL_BASE_URL="file://$base" NSOP_INSTALL_DIR="$dir" NSOP_NO_MODIFY_PATH=1 \
        sh "$site/install.sh" --quiet "$@"
}

# installed <directory> <version>: stops unless the directory holds that version.
installed()
{
    reported=$("$1/nsop" version --short) || fail "$1/nsop does not run"
    [ "$reported" = "$2" ] || fail "$1/nsop reports '$reported', expected '$2'"
}

install "$site" "$scratch/newest"
installed "$scratch/newest" "$newest"

install "$site" "$scratch/pinned" --version "$older"
installed "$scratch/pinned" "$older"

install "$site" "$scratch/tagged" --version "v$older"
installed "$scratch/tagged" "$older"

install "$site" "$scratch/candidate" --version "$candidate"
installed "$scratch/candidate" "$candidate"

# The archive is the one of this machine.
case $(uname -s) in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fail "no case for $(uname -s)" ;;
esac
grep -q "^# nsop $newest $os-" "$scratch/newest/nsop" ||
    fail "the installed nsop is not a build for $os: $(sed -n 2p "$scratch/newest/nsop")"

# machine <system> <machine> <directory>: installs as on that machine.
machine()
{
    mkdir -p "$scratch/uname"
    cat >"$scratch/uname/uname" <<UNAME
#!/bin/sh
case \$1 in
-s) echo $1 ;;
-m) echo $2 ;;
esac
UNAME
    chmod 755 "$scratch/uname/uname"
    PATH="$scratch/uname:$PATH" install "$site" "$3"
}
machine Linux aarch64 "$scratch/linux-arm64"
grep -q "^# nsop $newest linux-arm64$" "$scratch/linux-arm64/nsop" ||
    fail 'Linux on aarch64 did not get the linux-arm64 build'
machine Linux x86_64 "$scratch/linux-amd64"
grep -q "^# nsop $newest linux-amd64$" "$scratch/linux-amd64/nsop" ||
    fail 'Linux on x86_64 did not get the linux-amd64 build'
if machine FreeBSD amd64 "$scratch/freebsd" 2>/dev/null; then
    fail 'a system without builds was installed on'
fi
if machine Linux riscv64 "$scratch/riscv64" 2>/dev/null; then
    fail 'an architecture without builds was installed on'
fi

# An update replaces the nsop on PATH, wherever it is, and a second run leaves it.
install "$site" "$scratch/update" --version "$older"
out=$(NSOP_INSTALL_BASE_URL="file://$site" NSOP_NO_MODIFY_PATH=1 PATH="$scratch/update:$PATH" \
    sh "$site/install.sh")
installed "$scratch/update" "$newest"
case $out in
*"$older"*"$newest"*) ;;
*) fail "an update does not name both versions: $out" ;;
esac
out=$(NSOP_INSTALL_BASE_URL="file://$site" NSOP_NO_MODIFY_PATH=1 PATH="$scratch/update:$PATH" \
    sh "$site/install.sh")
case $out in
*'already installed'*) ;;
*) fail "a second run does not say the version is already installed: $out" ;;
esac
[ -z "$(find "$scratch/update" -name '.nsop.new.*')" ] || fail 'an update left its staged file behind'

# Another nsop earlier on PATH is named.
out=$(PATH="$scratch/pinned:$PATH" install "$site" "$scratch/shadowed" 2>&1)
case $out in
*"$scratch/pinned/nsop"*) ;;
*) fail "an nsop that comes first on PATH is not named: $out" ;;
esac

if install "$bad" "$scratch/bad" 2>/dev/null; then
    fail 'an archive that does not match its checksum was installed'
fi
[ -z "$(ls -A "$scratch/bad" 2>/dev/null)" ] || fail 'a refused archive left files behind'

if install "$site" "$scratch/missing" --version 9.9.9 2>/dev/null; then
    fail 'a version that was never published was installed'
fi
if install "$site" "$scratch/malformed" --version 1.2 2>/dev/null; then
    fail 'a version that is none was installed'
fi

status=0
install "$site" "$scratch/option" --no-such-option >/dev/null 2>&1 || status=$?
[ "$status" -eq 2 ] || fail "an unknown option ends with status $status, expected 2"
status=0
install "$site" "$scratch/option" --version >/dev/null 2>&1 || status=$?
[ "$status" -eq 2 ] || fail "an option without its value ends with status $status, expected 2"

# A download of the installer cut short installs nothing, wherever it is cut.
size=$(wc -c <"$site/install.sh")
for part in 4 3 2; do
    head -c $((size - size / part)) "$site/install.sh" >"$scratch/cut.sh"
    NSOP_INSTALL_BASE_URL="file://$site" NSOP_INSTALL_DIR="$scratch/cut" NSOP_NO_MODIFY_PATH=1 \
        sh "$scratch/cut.sh" >/dev/null 2>&1 || true
    [ ! -e "$scratch/cut" ] || fail 'an installer cut short installed something'
done

# A directory that is not on PATH is added to the shell's startup file, once.
mkdir "$scratch/home"
off_path()
{
    HOME="$scratch/home" SHELL=/bin/zsh NSOP_INSTALL_BASE_URL="file://$site" \
        NSOP_INSTALL_DIR="$scratch/home/bin" sh "$site/install.sh" --quiet --version "$older" 2>/dev/null
    rm "$scratch/home/bin/nsop"
}
off_path
off_path
[ "$(grep -c "$scratch/home/bin" "$scratch/home/.zshrc")" -eq 1 ] ||
    fail "the startup file names the directory $(grep -c "$scratch/home/bin" "$scratch/home/.zshrc") times, expected once"

if [ "$default_dir" -eq 1 ]; then
    if [ "$(id -u)" -eq 0 ]; then
        chosen=/usr/local/bin
    else
        chosen=$HOME/.local/bin
    fi
    NSOP_INSTALL_BASE_URL="file://$site" NSOP_NO_MODIFY_PATH=1 sh "$site/install.sh" --quiet
    installed "$chosen" "$newest"
fi

echo "installer: installs the newest release, a version, a candidate and an update"
