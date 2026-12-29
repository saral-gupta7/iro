#!/bin/sh
# Options (env): IRO_VERSION=v0.2.0  IRO_INSTALL_DIR=/usr/local/bin
set -eu

REPO="saral-gupta7/iro"
VERSION="${IRO_VERSION:-latest}"
DIR="${IRO_INSTALL_DIR:-$HOME/.local/bin}"

say() { printf '%s\n' "$1"; }
info() { printf '  \033[38;2;217;101;63m●\033[0m %s\n' "$1"; }
fail() { printf '  \033[31m✕\033[0m %s\n' "$1" >&2; exit 1; }

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  darwin|linux) ;;
  *) fail "unsupported OS '$os': grab a build from https://github.com/$REPO/releases" ;;
esac
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "unsupported architecture '$arch'" ;;
esac

asset="iro_${os}_${arch}.tar.gz"
if [ "$VERSION" = latest ]; then
  url="https://github.com/$REPO/releases/latest/download/$asset"
else
  url="https://github.com/$REPO/releases/download/$VERSION/$asset"
fi

say "Installing iro ($os/$arch)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
info "downloading $url"
curl -fsSL "$url" -o "$tmp/$asset" || fail "download failed"
tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$DIR"
install -m 0755 "$tmp/iro" "$DIR/iro" 2>/dev/null || { cp "$tmp/iro" "$DIR/iro"; chmod 0755 "$DIR/iro"; }
info "installed to $DIR/iro"

case ":$PATH:" in
  *":$DIR:"*) ;;
  *) info "add $DIR to your PATH:  export PATH=\"$DIR:\$PATH\"" ;;
esac

missing=""
command -v ffmpeg >/dev/null 2>&1 || missing="ffmpeg"
command -v magick >/dev/null 2>&1 || missing="$missing imagemagick"
if [ -n "$missing" ]; then
  if command -v brew >/dev/null 2>&1; then
    info "iro works with ffmpeg and ImageMagick 7: brew install $(echo $missing)"
  else
    info "iro works with ffmpeg (ffmpeg.org) and ImageMagick 7 (imagemagick.org); still missing: $(echo $missing)"
  fi
fi
say "Done. Run: iro"
