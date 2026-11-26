#!/bin/sh
# bluemang installer
#   curl -fsSL https://raw.githubusercontent.com/smegasberla/bluemang/main/install.sh | sh
#
# Installs the prebuilt binary from the latest GitHub release. If no release
# binary is available it falls back to building from source with Go.

set -eu

REPO="smegasberla/bluemang"
BIN="bluemang"
PREFIX="${PREFIX:-$HOME/.local}"

info() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

need() {
  command -v "$1" >/dev/null 2>&1 || die "$1 is required but was not found"
}

detect_arch() {
  arch=$(uname -m)
  case "$arch" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    armv7l|armv6l) echo "armv6" ;;
    *) die "unsupported architecture: $arch" ;;
  esac
}

need uname
command -v curl >/dev/null 2>&1 || die "curl is required but was not found"
command -v tar >/dev/null 2>&1 || die "tar is required but was not found"

OS=$(uname -s)
[ "$OS" = "Linux" ] || die "bluemang only runs on Linux (found $OS)"
ARCH=$(detect_arch)

BINDIR="$PREFIX/bin"
mkdir -p "$BINDIR"

TMPDIR=$(mktemp -d)
trap 'rm -rf "$TMPDIR"' EXIT

info "bluemang installer"
info "  platform: linux/$ARCH"
info "  target:   $BINDIR/$BIN"
info ""

installed=0

# "releases/latest" is a redirect served from a CDN edge, which keeps handing
# out the previous release for a while after a new one is published. Asking the
# API for the tag and downloading from that tag gets the current build.
latest_tag() {
  json=$(curl -fsSL --max-time 30 "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null) || return 0
  printf '%s' "$json" | grep -o '"tag_name":[[:space:]]*"[^"]*"' | head -n 1 |
    sed 's/.*"\([^"]*\)"$/\1/'
}

TAG=$(latest_tag)
if [ -n "$TAG" ]; then
  info "Latest release: $TAG"
  URL="https://github.com/$REPO/releases/download/$TAG/${BIN}_linux_${ARCH}.tar.gz"
else
  URL="https://github.com/$REPO/releases/latest/download/${BIN}_linux_${ARCH}.tar.gz"
fi

info "Downloading $URL"
if curl -fsSL --max-time 120 -o "$TMPDIR/pkg.tar.gz" "$URL"; then
  if tar -xzf "$TMPDIR/pkg.tar.gz" -C "$TMPDIR" 2>/dev/null; then
    # A tarball for the wrong architecture or a truncated download is worse than
    # no install, so the binary has to run before it replaces anything.
    if [ -f "$TMPDIR/$BIN" ] && "$TMPDIR/$BIN" version >/dev/null 2>&1; then
      install -m 0755 "$TMPDIR/$BIN" "$BINDIR/$BIN"
      installed=1
    else
      info "The downloaded binary does not run on this machine, falling back to source."
    fi
  fi
else
  info "No prebuilt release found, falling back to source."
fi

if [ "$installed" -eq 0 ]; then
  SRC_URL="https://codeload.github.com/$REPO/tar.gz/refs/heads/main"
  info "Downloading source from $SRC_URL"
  if curl -fsSL --max-time 120 -o "$TMPDIR/src.tar.gz" "$SRC_URL" &&
     tar -xzf "$TMPDIR/src.tar.gz" -C "$TMPDIR" 2>/dev/null; then
    SRC_DIR=$(find "$TMPDIR" -maxdepth 1 -type d -name 'bluemang-*' | head -n 1)
    if [ -n "$SRC_DIR" ] && command -v go >/dev/null 2>&1; then
      info "Building with $(go version)"
      if (cd "$SRC_DIR" && go build -trimpath -ldflags="-s -w" -o "$TMPDIR/$BIN" .); then
        install -m 0755 "$TMPDIR/$BIN" "$BINDIR/$BIN"
        installed=1
      fi
    else
      info "Source downloaded but Go is missing, cannot build."
    fi
  fi
fi

if [ "$installed" -eq 0 ]; then
  die "could not install automatically. Grab a binary from https://github.com/$REPO/releases, or clone the repo and run: go build -o $BIN ."
fi

info ""
info "Installed $BINDIR/$BIN"
case ":$PATH:" in
  *":$BINDIR:"*) ;;
  *)
    info ""
    info "Add $BINDIR to your PATH:"
    info "  echo 'export PATH=\"$BINDIR:\$PATH\"' >> ~/.bashrc"
    ;;
esac
info ""
info "Try it:"
info "  $BIN            # show controller and paired devices"
info "  $BIN menu       # interactive picker"
