#!/bin/sh
# Installs the dissonauro binary from a GitHub release and runs its install,
# which writes the Lua launcher into Rex's config (docs/distribution.md).
#
#   curl -fsSL https://github.com/lthiagol/dissonauro/releases/latest/download/install.sh | sh
#
# DZ_VERSION   a tag to install (default: the latest release)
# DZ_BIN_DIR   where the binary goes (default: ~/.local/bin)
# DZ_CONFIG_DIR, DZ_NO_RELOAD=1   passed to install as --config-dir, --no-reload
# DZ_BASE_URL  another releases tree; only tests set it
set -eu

die() { echo "dissonauro install.sh: $*" >&2; exit 1; }

base=${DZ_BASE_URL:-https://github.com/lthiagol/dissonauro/releases}
bin_dir=${DZ_BIN_DIR:-$HOME/.local/bin}

case $(uname -s) in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "unsupported OS: $(uname -s) (linux and darwin only)" ;;
esac
case $(uname -m) in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) die "unsupported architecture: $(uname -m) (amd64 and arm64 only)" ;;
esac
asset=dissonauro-$os-$arch

if [ -n "${DZ_VERSION:-}" ]; then
  url=$base/download/$DZ_VERSION
else
  url=$base/latest/download
fi

if command -v curl >/dev/null 2>&1; then
  fetch() { curl -fsSL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
  fetch() { wget -q -O "$2" "$1"; }
else
  die "needs curl or wget"
fi
if command -v sha256sum >/dev/null 2>&1; then
  sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
  sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
  die "needs sha256sum or shasum"
fi

tmp=$(mktemp -d)
new=
trap 'rm -rf "$tmp"; [ -z "$new" ] || rm -f "$new"' EXIT INT TERM

echo "downloading $asset ${DZ_VERSION:-(latest)}"
fetch "$url/$asset" "$tmp/$asset" || die "download failed: $url/$asset"
fetch "$url/checksums.txt" "$tmp/checksums.txt" || die "download failed: $url/checksums.txt"

want=$(awk -v n="$asset" '$2 == n || $2 == "*" n { print $1 }' "$tmp/checksums.txt")
[ -n "$want" ] || die "checksums.txt has no entry for $asset"
got=$(sha256 "$tmp/$asset")
[ "$got" = "$want" ] || die "checksum mismatch for $asset: got $got, want $want"

mkdir -p "$bin_dir" || die "cannot create $bin_dir"
chmod 755 "$tmp/$asset"
# A unique temp name in bin_dir: two installs at once do not share it, and the
# trap removes it if the copy fails. mktemp makes it 0600, so chmod it.
new=$(mktemp "$bin_dir/.dissonauro.XXXXXX") || die "cannot write to $bin_dir"
# Move within bin_dir so a running dissonauro is replaced, not half-written.
{ cp "$tmp/$asset" "$new" && chmod 755 "$new" && mv -f "$new" "$bin_dir/dissonauro"; } ||
  die "cannot write $bin_dir/dissonauro"
echo "installed $bin_dir/dissonauro ($("$bin_dir/dissonauro" version))"

set -- install
[ -z "${DZ_CONFIG_DIR:-}" ] || set -- "$@" --config-dir "$DZ_CONFIG_DIR"
[ "${DZ_NO_RELOAD:-}" != 1 ] || set -- "$@" --no-reload
"$bin_dir/dissonauro" "$@" || die "dissonauro install failed"

# The overlay runs through the login shell, so that PATH is what matters.
# shellcheck disable=SC2016 # $PATH expands in the login shell
login_path=$("${SHELL:-/bin/sh}" -lc 'printf %s "$PATH"' 2>/dev/null || printf %s "$PATH")
case ":$login_path:" in
  *":$bin_dir:"*) ;;
  *) echo "warning: $bin_dir is not on your login PATH; add it (e.g. in ~/.profile) so Rex can start dissonauro" >&2 ;;
esac
