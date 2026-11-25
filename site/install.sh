#!/bin/sh
# Install asiri, then offer to add it to Rex's command palette.
#   curl -fsSL https://asiri.run/install.sh | sh
#
# Installs the release pinned below. ASIRI_VERSION=v0.1.2 picks another;
# ASIRI_VERSION=latest asks GitHub for the newest. Later: asiri update.
# ASIRI_REX=yes or ASIRI_REX=no answers the Rex question without asking.
#
# Every file is checked against the release's checksums.txt, and
# checksums.txt is checked against either the SHA-256 pinned in this script
# or the project's minisign signature (checksums.txt.minisig). So a release
# swapped out on GitHub fails here unless this script is swapped out too.
set -eu

# Release pins: `go run ./dev pin vX.Y.Z` updates these after each release.
pinned_version="v0.2.0"
# minisign public key for checksums.txt.minisig (internal/update/release.pub).
release_key=""
# known_sums VERSION: sets known to the pinned SHA-256 of that release's
# checksums.txt, or to nothing.
known_sums() {
  case "$1" in
    v0.1.0) known=5f0929f5d5440794a16c7b36f5f6c8e52dc31ccb3445cb59d13844678d4a5453 ;;
    v0.1.1) known=812bb3c7b32e5758460eb82292f3977680577805359130570e60909c3b5a069d ;;
    v0.1.2) known=1228e2aa1ca371725770e33555e2fa573be76b151d2c8b7fbc958d65d01925c0 ;;
    v0.2.0) known=b8899adcb155625311321e83c62d18aa42a052b7d7e28e68f5ec8b07b0b7f3e2 ;;
    *) known= ;;
  esac
}

repo="gingered-cat/asiri"
version="${ASIRI_VERSION:-$pinned_version}"
dest="${HOME}/.local/bin"
bin="${dest}/asiri"

say() { printf 'asiri: %s\n' "$*"; }
die() { say "$*" >&2; exit 1; }

os=$(uname -s)
case "$os" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) die "$os is not supported. Use macOS or Linux." ;;
esac

arch=$(uname -m)
case "$arch" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64) arch=amd64 ;;
  *) die "$arch is not supported." ;;
esac

if [ "$version" = latest ]; then
  version=$(curl -fsSL "https://api.github.com/repos/${repo}/releases/latest" |
    sed -n 's/.*"tag_name": *"\(v[0-9][0-9.]*\)".*/\1/p' | head -n 1) || true
  [ -n "$version" ] || die "couldn't find the latest release; leave ASIRI_VERSION unset to install ${pinned_version}"
fi
case "$version" in
  v[0-9]*.[0-9]*.[0-9]*) ;;
  *) die "version ${version}: want a tag like ${pinned_version}, or latest" ;;
esac

name="asiri-${version}-${os}-${arch}"
base="https://github.com/${repo}/releases/download/${version}"
tmpd=$(mktemp -d)
trap 'rm -rf "$tmpd"' EXIT
sums="${tmpd}/checksums.txt"

sha256() {
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    sha256sum "$1" | awk '{print $1}'
  fi
}

curl -fsSL "${base}/checksums.txt" -o "$sums" || die "couldn't download checksums for ${version}; is ${version} a released version? https://github.com/${repo}/releases"

# checksums.txt must be ours: pinned here, or signed with the release key.
known_sums "$version"
if [ -n "$known" ]; then
  [ "$(sha256 "$sums")" = "$known" ] || die "checksums.txt for ${version} doesn't match the copy pinned in this script; not installing"
  say "checksums.txt for ${version} matches the pinned copy"
elif [ -z "$release_key" ]; then
  die "${version} isn't pinned in this script; leave ASIRI_VERSION unset to install ${pinned_version}"
elif ! command -v minisign >/dev/null 2>&1; then
  die "${version} isn't pinned in this script, and checking its signature needs minisign (brew install minisign, or apt install minisign). Or install ${pinned_version} and run: asiri update --version ${version}"
else
  curl -fsSL "${base}/checksums.txt.minisig" -o "${sums}.minisig" || die "release ${version} isn't signed (no checksums.txt.minisig); not installing"
  comment=$(minisign -V -Q -P "$release_key" -m "$sums" -x "${sums}.minisig") || die "bad signature on checksums.txt for ${version}; not installing"
  case " ${comment} " in
    *" ${version} "*) ;;
    *) die "checksums.txt.minisig is for '${comment}', not ${version}; not installing" ;;
  esac
  say "checksums.txt for ${version} is signed with the asiri release key"
fi

# checksum NAME: the published SHA-256 of a release file, matched by its exact
# base name (v0.1.0 listed paths like ./darwin-arm64/asiri-...).
checksum() {
  awk -v name="$1" '{ f = $2; sub(/^\*/, "", f); n = split(f, p, "/"); if (p[n] == name) { print $1; exit } }' "$sums"
}

# install_file NAME TARGET: download a release file, verify it, move it into place.
install_file() {
  want=$(checksum "$1")
  [ -n "$want" ] || die "no checksum for $1"
  say "downloading $1"
  curl -fsSL "${base}/$1" -o "${tmpd}/file" || die "couldn't download $1"
  [ "$(sha256 "${tmpd}/file")" = "$want" ] || die "checksum mismatch for $1"
  chmod 755 "${tmpd}/file"
  mv "${tmpd}/file" "$2"
  say "installed $2"
}

mkdir -p "$dest"
install_file "$name" "$bin"

# macOS: the Touch ID helper that signs approvals (releases from v0.2.0).
helper="asiri-touchid-${version}-darwin-${arch}"
if [ "$os" = darwin ] && [ -n "$(checksum "$helper")" ]; then
  install_file "$helper" "${dest}/asiri-touchid"
fi

case ":${PATH}:" in
  *":${dest}:"*) ;;
  *) say "add ${dest} to PATH, then open a new terminal" ;;
esac

if ! command -v rex >/dev/null 2>&1; then
  say "Rex is not installed, so the palette plugin was not added."
  say "Install Rex, pair a vault, then run: asiri rex install"
  exit 0
fi

if ! "$bin" status >/dev/null 2>&1; then
  say "no paired owner profile yet. Pair the vault, then run: asiri rex install"
  exit 0
fi

# Rex is someone else's app: say what would change, and ask.
rex_config="${REX_CONFIG:-${XDG_CONFIG_HOME:-${HOME}/.config}/rex/init.lua}"
rex_plugin="$(dirname "$rex_config")/plugins/asiri/init.lua"
say "Rex is installed. asiri can add approvals to its command palette. That would:"
say "  write ${rex_plugin}"
say "  add a block marked '-- >>> asiri >>>' to ${rex_config} (nothing else in it changes)"
say "  undo with: asiri rex uninstall"
answer="${ASIRI_REX:-}"
if [ -z "$answer" ] && (: </dev/tty) 2>/dev/null; then
  printf 'asiri: add asiri to Rex now? [y/N] ' >&2
  read -r answer </dev/tty || answer=
fi
case "$answer" in
  y|Y|yes|Yes|YES)
    say "adding asiri to Rex"
    "$bin" rex install
    if [ "$os" = darwin ] && [ -x "${dest}/asiri-touchid" ]; then
      say "to make approvals need Touch ID, run: asiri touchid enroll"
    fi
    ;;
  *) say "left Rex as it was. To add asiri later, run: asiri rex install" ;;
esac
