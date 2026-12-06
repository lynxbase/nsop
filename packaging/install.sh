#!/bin/sh
# nsop installer
# https://nsop.lynxdb.org/install.sh
#
# Usage:
#   curl -fsSL https://nsop.lynxdb.org/install.sh | sh
#   curl -fsSL https://nsop.lynxdb.org/install.sh | sh -s -- --version 0.1.0
#   curl -fsSL https://nsop.lynxdb.org/install.sh | NSOP_INSTALL_DIR=/opt/nsop/bin sh
#
# Installs the newest release, or the one named, and replaces an older nsop it
# finds: running it again is how nsop is updated.
#
# Platforms and the archive each one gets:
#   Linux  x86_64          nsop-<version>-linux-amd64.tar.gz
#   Linux  aarch64, arm64  nsop-<version>-linux-arm64.tar.gz
#   macOS  x86_64          nsop-<version>-darwin-amd64.tar.gz
#   macOS  arm64           nsop-<version>-darwin-arm64.tar.gz
#
# Environment variables:
#   NSOP_INSTALL_DIR       - Installation directory (default: where nsop already is,
#                            else /usr/local/bin or ~/.local/bin)
#   NSOP_INSTALL_VERSION   - Specific version to install (default: the newest release)
#   NSOP_INSTALL_BASE_URL  - Override download base URL
#   NSOP_NO_MODIFY_PATH    - If set, skip PATH modification
#
# This script is designed to be:
#   - POSIX sh compatible (no bash-isms)
#   - Simple and auditable
#   - Safe to pipe from curl

set -eu

DEFAULT_BASE_URL="https://nsop.lynxdb.org"
RELEASES_URL="https://github.com/lynxbase/nsop/releases"

setup_colors() {
    if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
        BOLD="$(tput bold 2>/dev/null || printf '')"
        DIM="$(tput dim 2>/dev/null || printf '')"
        UNDERLINE="$(tput smul 2>/dev/null || printf '')"
        RED="$(tput setaf 1 2>/dev/null || printf '')"
        GREEN="$(tput setaf 2 2>/dev/null || printf '')"
        YELLOW="$(tput setaf 3 2>/dev/null || printf '')"
        MAGENTA="$(tput setaf 5 2>/dev/null || printf '')"
        CYAN="$(tput setaf 6 2>/dev/null || printf '')"
        RESET="$(tput sgr0 2>/dev/null || printf '')"
    else
        BOLD="" DIM="" UNDERLINE=""
        RED="" GREEN="" YELLOW="" MAGENTA="" CYAN="" RESET=""
    fi
}

info()    { [ -n "${QUIET:-}" ] || printf '%s\n' "${BOLD}${CYAN}▸${RESET} $*"; }
success() { [ -n "${QUIET:-}" ] || printf '%s\n' "${GREEN}✔${RESET} $*"; }
warn()    { printf '%s\n' "${YELLOW}!${RESET} $*" >&2; }
error()   { printf '%s\n' "${RED}✖${RESET} $*" >&2; }
debug()   { [ -z "${VERBOSE:-}" ] || printf '%s\n' "${DIM}  $*${RESET}"; }

has() { command -v "$1" >/dev/null 2>&1; }

detect_http_client() {
    if has curl; then
        HTTP_CLIENT="curl"
    elif has wget; then
        HTTP_CLIENT="wget"
    else
        error "Neither 'curl' nor 'wget' found."
        error "Please install one of them and try again."
        exit 1
    fi
    debug "HTTP client: $HTTP_CLIENT"
}

# HTTP GET to stdout
http_get() {
    case "$HTTP_CLIENT" in
        curl) curl -fsSL "$1" ;;
        wget) wget -qO- "$1" ;;
    esac
}

# HTTP GET to a file, with a progress bar on a terminal
http_download() {
    case "$HTTP_CLIENT" in
        curl)
            if [ -t 1 ] && [ -z "${QUIET:-}" ]; then
                curl -fSL --progress-bar -o "$2" "$1"
            else
                curl -fsSL -o "$2" "$1"
            fi
            ;;
        # BusyBox wget has no progress option that other wgets share.
        wget) wget -qO "$2" "$1" ;;
    esac
}

unsupported_platform() {
    error "$1"
    error "nsop is built for Linux and macOS on x86_64 (amd64) and arm64."
    error "On another platform, build it from source: ${RELEASES_URL%/releases}"
    exit 1
}

detect_os() {
    os="$(uname -s)"
    case "$os" in
        Linux)  OS="linux" ;;
        Darwin) OS="darwin" ;;
        *)      unsupported_platform "Unsupported operating system: $os" ;;
    esac
    debug "Detected OS: $OS"
}

detect_arch() {
    arch="$(uname -m)"
    case "$arch" in
        x86_64|amd64)  ARCH="amd64" ;;
        aarch64|arm64) ARCH="arm64" ;;
        *)             unsupported_platform "Unsupported architecture: $arch" ;;
    esac

    # uname can report a 64-bit machine under a 32-bit system.
    if [ "$ARCH" = "amd64" ] && has getconf; then
        if [ "$(getconf LONG_BIT 2>/dev/null)" = "32" ]; then
            unsupported_platform "A 32-bit system is not supported."
        fi
    fi

    # A shell that runs under Rosetta reports x86_64 on an Apple silicon Mac.
    if [ "$OS" = "darwin" ] && [ "$ARCH" = "amd64" ]; then
        if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = "1" ]; then
            ARCH="arm64"
        fi
    fi

    debug "Detected architecture: $ARCH"
}

# The newest release, unless a version was asked for. A release tag, v0.1.0,
# is accepted in place of its version.
resolve_version() {
    if [ -n "${VERSION:-}" ]; then
        VERSION="${VERSION#v}"
        debug "Using specified version: $VERSION"
    else
        info "Resolving the newest version..."
        if ! VERSION="$(http_get "${BASE_URL}/latest" 2>/dev/null)"; then
            error "Could not read ${BASE_URL}/latest."
            error "nsop has no release yet, or the download site cannot be reached."
            error "Please specify a version manually: --version 0.1.0"
            exit 1
        fi
        debug "Newest version: $VERSION"
    fi

    if ! printf '%s\n' "$VERSION" |
        grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$'; then
        error "Not an nsop version: ${VERSION}"
        error "A version reads MAJOR.MINOR.PATCH, for example 0.1.0, and a candidate 0.2.0-rc.1."
        exit 1
    fi
    TAG="v${VERSION}"
}

# Where an nsop on PATH is, so that an update replaces it; empty without one.
existing_dir() {
    existing="$(command -v nsop 2>/dev/null || true)"
    case "$existing" in
        /*) dirname "$existing" ;;
    esac
}

resolve_install_dir() {
    if [ -n "${INSTALL_DIR:-}" ]; then
        BIN_DIR="$INSTALL_DIR"
    else
        BIN_DIR="$(existing_dir)"
    fi

    # Default: /usr/local/bin if writable, else ~/.local/bin
    if [ -z "$BIN_DIR" ]; then
        if [ -d "/usr/local/bin" ] && [ -w "/usr/local/bin" ]; then
            BIN_DIR="/usr/local/bin"
        elif [ "$(id -u)" = "0" ]; then
            BIN_DIR="/usr/local/bin"
        else
            BIN_DIR="$HOME/.local/bin"
        fi
    fi

    BIN_DIR="${BIN_DIR%/}"
    debug "Install directory: $BIN_DIR"
}

check_existing_installation() {
    [ -x "${BIN_DIR}/nsop" ] || return 0

    existing_version="$("${BIN_DIR}/nsop" version --short 2>/dev/null || echo 'unknown')"
    if [ "$existing_version" = "$VERSION" ]; then
        success "nsop ${VERSION} is already installed at ${BIN_DIR}/nsop"
        exit 0
    fi

    info "Updating nsop: ${DIM}${existing_version}${RESET} → ${GREEN}${VERSION}${RESET}"
}

create_tmp_dir() {
    TMP_DIR="$(mktemp -d 2>/dev/null || mktemp -d -t nsop-install)"
    debug "Temp directory: $TMP_DIR"

    # shellcheck disable=SC2064
    trap "rm -rf \"$TMP_DIR\"" EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM
}

sha256_of() {
    if has sha256sum; then
        sha256sum "$1" | cut -d' ' -f1
    else
        shasum -a 256 "$1" | cut -d' ' -f1
    fi
}

download_and_verify() {
    name="nsop-${VERSION}-${OS}-${ARCH}"
    artifact="${name}.tar.gz"
    download_url="${BASE_URL}/dist/${TAG}/${artifact}"
    checksum_url="${BASE_URL}/dist/${TAG}/SHA256SUMS"
    archive_path="${TMP_DIR}/${artifact}"
    checksum_path="${TMP_DIR}/SHA256SUMS"

    if ! has sha256sum && ! has shasum; then
        error "Neither 'sha256sum' nor 'shasum' found, so the download cannot be verified."
        error "Please install one of them and try again."
        exit 1
    fi

    # The checksums come first: a version without them was never published.
    if ! http_get "$checksum_url" > "$checksum_path" 2>/dev/null; then
        error "Version ${VERSION} is not published, or the download site cannot be reached."
        error "Releases: ${UNDERLINE}${RELEASES_URL}${RESET}"
        exit 1
    fi

    expected_hash="$(awk -v name="$artifact" '$2 == name { print $1 }' "$checksum_path")"
    if [ -z "$expected_hash" ]; then
        error "nsop ${VERSION} has no build for ${OS}/${ARCH}."
        error "Builds of this release: ${UNDERLINE}${RELEASES_URL}/tag/${TAG}${RESET}"
        exit 1
    fi

    info "Downloading ${BOLD}nsop ${VERSION}${RESET} for ${OS}/${ARCH}..."
    debug "Download URL: $download_url"
    if ! http_download "$download_url" "$archive_path"; then
        error "Could not download ${download_url}."
        exit 1
    fi

    actual_hash="$(sha256_of "$archive_path")"
    if [ "$actual_hash" != "$expected_hash" ]; then
        error "Checksum verification FAILED!"
        error "  Expected: ${expected_hash}"
        error "  Actual:   ${actual_hash}"
        error ""
        error "The downloaded file may be corrupted or tampered with."
        error "Please try again or download manually from ${RELEASES_URL}."
        exit 1
    fi

    short_hash="$(printf '%.16s' "$actual_hash")"
    success "Checksum verified ${DIM}(sha256: ${short_hash}...)${RESET}"
}

extract_and_install() {
    info "Installing to ${BOLD}${BIN_DIR}${RESET}..."

    SUDO=""
    if [ ! -d "$BIN_DIR" ]; then
        if ! mkdir -p "$BIN_DIR" 2>/dev/null; then
            if has sudo; then
                SUDO="sudo"
                $SUDO mkdir -p "$BIN_DIR"
            else
                error "Cannot create directory: $BIN_DIR"
                error "Run as root or specify a writable directory with --dir."
                exit 1
            fi
        fi
    elif [ ! -w "$BIN_DIR" ]; then
        if has sudo; then
            SUDO="sudo"
        else
            error "Cannot write to $BIN_DIR and sudo is not available."
            error "Run as root or specify a writable directory with --dir."
            exit 1
        fi
    fi

    extract_dir="${TMP_DIR}/extract"
    mkdir -p "$extract_dir"
    tar -xzf "$archive_path" -C "$extract_dir"

    # The archive holds one directory, named after itself.
    binary_path="${extract_dir}/${name}/nsop"
    if [ ! -f "$binary_path" ]; then
        error "Could not find nsop in the archive."
        exit 1
    fi

    # The new binary is renamed over the old one: a running nsop keeps the file
    # it started from, and no moment is left without a complete binary.
    staged="${BIN_DIR}/.nsop.new.$$"
    if ! { $SUDO cp "$binary_path" "$staged" &&
        $SUDO chmod 755 "$staged" &&
        $SUDO mv -f "$staged" "${BIN_DIR}/nsop"; }; then
        $SUDO rm -f "$staged"
        error "Could not install to ${BIN_DIR}/nsop."
        exit 1
    fi

    installed_version="$("${BIN_DIR}/nsop" version --short 2>/dev/null || true)"
    if [ "$installed_version" != "$VERSION" ]; then
        error "${BIN_DIR}/nsop does not run on this machine, or reports another version: '${installed_version}'."
        exit 1
    fi

    success "Installed ${BOLD}nsop${RESET} to ${GREEN}${BIN_DIR}/nsop${RESET}"
}

warn_if_shadowed() {
    first="$(command -v nsop 2>/dev/null || true)"
    case "$first" in
        "${BIN_DIR}/nsop"|'') ;;
        /*)
            warn "Another nsop comes first in your \$PATH: ${first}"
            warn "Remove it, or install over it: --dir $(dirname "$first")"
            ;;
    esac
}

ensure_in_path() {
    if [ -n "${NSOP_NO_MODIFY_PATH:-}" ]; then
        return
    fi

    case ":${PATH}:" in
        *":${BIN_DIR}:"*) return ;;
    esac

    warn "${BIN_DIR} is not in your \$PATH"

    shell_name="$(basename "${SHELL:-/bin/sh}")"
    path_line="export PATH=\"${BIN_DIR}:\$PATH\""

    case "$shell_name" in
        bash)
            if [ -f "$HOME/.bashrc" ]; then
                config_file="$HOME/.bashrc"
            elif [ -f "$HOME/.bash_profile" ]; then
                config_file="$HOME/.bash_profile"
            else
                config_file="$HOME/.bashrc"
            fi
            ;;
        zsh)
            config_file="${ZDOTDIR:-$HOME}/.zshrc"
            ;;
        fish)
            config_file="${XDG_CONFIG_HOME:-$HOME/.config}/fish/config.fish"
            path_line="fish_add_path ${BIN_DIR}"
            ;;
        *)
            config_file="$HOME/.profile"
            ;;
    esac

    # On a terminal, ask; otherwise add the line.
    if [ -t 0 ] && [ -t 1 ] && [ -z "${FORCE:-}" ]; then
        printf "  %s Add %s to PATH in %s? %s " \
            "${MAGENTA}?${RESET}" \
            "${BOLD}${BIN_DIR}${RESET}" \
            "${BOLD}${config_file}${RESET}" \
            "${BOLD}[Y/n]${RESET}"

        read -r yn </dev/tty 2>/dev/null || yn="y"
        case "$yn" in
            [nN]*)
                info "Skipped. To add it manually, run:"
                printf '    %s\n' "$path_line"
                return
                ;;
        esac
    fi

    # fish keeps its configuration in a directory that may not exist yet.
    config_dir="$(dirname "$config_file")"
    [ -d "$config_dir" ] || mkdir -p "$config_dir"

    if [ -f "$config_file" ] && grep -qF "$BIN_DIR" "$config_file" 2>/dev/null; then
        debug "PATH entry already exists in $config_file"
        return
    fi

    printf '\n# Added by the nsop installer\n%s\n' "$path_line" >> "$config_file"
    success "Added ${BIN_DIR} to PATH in ${config_file}"
    info "Restart your shell or run: ${BOLD}${path_line}${RESET}"
}

print_banner() {
    if [ -t 1 ] && [ -z "${QUIET:-}" ]; then
        printf '\n'
        printf '  %s\n' "${BOLD}${CYAN}nsop installer${RESET}"
        printf '  %s\n' "${DIM}Go benchmarks of every version, compared${RESET}"
        printf '\n'
    fi
}

print_summary() {
    [ -z "${QUIET:-}" ] || return 0
    info "${BOLD}Version${RESET}:     ${GREEN}${VERSION}${RESET}"
    info "${BOLD}Platform${RESET}:    ${GREEN}${OS}/${ARCH}${RESET}"
    info "${BOLD}Install dir${RESET}: ${GREEN}${BIN_DIR}${RESET}"
    case "$VERSION" in
        *-rc.*) warn "You are installing a release candidate." ;;
    esac
}

# What a person or an agent that has just installed nsop needs to start.
print_completion() {
    [ -z "${QUIET:-}" ] || return 0
    printf '\n'
    success "${BOLD}nsop ${VERSION} is installed.${RESET}"
    cat <<EOF

  nsop runs the Go benchmarks of a repository and serves a site and an API
  with the results of every version, their comparisons and their profiles.

  ${UNDERLINE}Get started${RESET}
    ${CYAN}nsop run --repo <path or URL> --ref <tag, branch or commit> --data ./data${RESET}
    ${CYAN}nsop serve --data ./data${RESET}    ${DIM}# the site and the API on http://localhost:8080${RESET}

    Run nsop run again with another --ref to have two runs to compare.
    It needs git and the Go toolchain the repository builds with.

  ${UNDERLINE}Commands${RESET}
    run, import, serve, sync, suite, env, version
    ${CYAN}nsop -h${RESET} describes them and ${CYAN}nsop <command> -h${RESET} lists the flags of one.

  ${UNDERLINE}For AI agents and scripts${RESET}
    A server answers /llms.txt with what the numbers mean, the API calls
    that answer common questions and the downloads, and /api/v1/openapi.yaml
    with every endpoint. The same files of this version, without a server:
    https://raw.githubusercontent.com/lynxbase/nsop/${TAG}/llms.txt
    https://raw.githubusercontent.com/lynxbase/nsop/${TAG}/openapi.yaml

  ${UNDERLINE}Docs${RESET}
    ${RELEASES_URL%/releases}#readme
    To update, run this installer again.

EOF
}

usage() {
    cat <<EOF
${BOLD}nsop installer${RESET}

${UNDERLINE}Usage${RESET}
  curl -fsSL https://nsop.lynxdb.org/install.sh | sh
  curl -fsSL https://nsop.lynxdb.org/install.sh | sh -s -- [OPTIONS]

Installs the newest release of nsop. Run it again to update.

${UNDERLINE}Options${RESET}
  -v, --version VERSION   Install a specific version (e.g. 0.1.0)
  -d, --dir DIRECTORY     Custom installation directory
  -f, --force             Skip confirmation prompts
  -V, --verbose           Enable verbose output
  -q, --quiet             Print warnings and errors only
      --no-modify-path    Don't add to PATH
  -h, --help              Show this help message

${UNDERLINE}Platforms${RESET}
  Linux and macOS on x86_64 (amd64) and arm64

${UNDERLINE}Environment Variables${RESET}
  NSOP_INSTALL_DIR        Installation directory
  NSOP_INSTALL_VERSION    Version to install
  NSOP_INSTALL_BASE_URL   Override download base URL
  NSOP_NO_MODIFY_PATH     Skip PATH modification

${UNDERLINE}Examples${RESET}
  # Install the newest release, or update to it
  curl -fsSL https://nsop.lynxdb.org/install.sh | sh

  # Install a specific version
  curl -fsSL https://nsop.lynxdb.org/install.sh | sh -s -- --version 0.1.0

  # Install to a custom directory
  curl -fsSL https://nsop.lynxdb.org/install.sh | NSOP_INSTALL_DIR=~/bin sh

EOF
}

# value <option> <arguments left>: stops when an option that takes a value ends the line.
value() {
    if [ "$2" -lt 2 ]; then
        error "Option $1 needs a value."
        exit 2
    fi
}

parse_args() {
    VERSION="${NSOP_INSTALL_VERSION:-}"
    INSTALL_DIR="${NSOP_INSTALL_DIR:-}"
    BASE_URL="${NSOP_INSTALL_BASE_URL:-$DEFAULT_BASE_URL}"
    BASE_URL="${BASE_URL%/}"
    VERBOSE=""
    QUIET=""
    FORCE=""

    while [ "$#" -gt 0 ]; do
        case "$1" in
            -v|--version)     value "$1" "$#"; VERSION="$2"; shift 2 ;;
            --version=*)      VERSION="${1#*=}"; shift ;;
            -d|--dir)         value "$1" "$#"; INSTALL_DIR="$2"; shift 2 ;;
            --dir=*)          INSTALL_DIR="${1#*=}"; shift ;;
            -f|--force)       FORCE=1; shift ;;
            -V|--verbose)     VERBOSE=1; shift ;;
            -q|--quiet)       QUIET=1; shift ;;
            --no-modify-path) NSOP_NO_MODIFY_PATH=1; shift ;;
            -h|--help)        usage; exit 0 ;;
            *)
                error "Unknown option: $1"
                printf '\n' >&2
                usage >&2
                exit 2
                ;;
        esac
    done
}

main() {
    setup_colors
    parse_args "$@"
    print_banner
    detect_http_client
    detect_os
    detect_arch
    resolve_version
    resolve_install_dir
    check_existing_installation
    print_summary
    create_tmp_dir
    download_and_verify
    extract_and_install
    warn_if_shadowed
    ensure_in_path
    print_completion
}

# The last line runs everything, so a download cut short runs nothing.
main "$@"
