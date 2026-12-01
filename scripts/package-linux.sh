#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:?version}"
ARCH="${2:?arch (amd64|arm64)}"
APP=arii
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="$ROOT/build/bin/$APP"
DIST="$ROOT/dist"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

[[ -x "$BIN" ]] || { echo "missing $BIN; run make linux-$ARCH first" >&2; exit 1; }
mkdir -p "$DIST"

TARDIR="$WORK/$APP-$VERSION-linux-$ARCH"
mkdir -p "$TARDIR"
install -m 0755 "$BIN" "$TARDIR/$APP"
install -m 0644 "$ROOT/build/linux/arii.desktop" "$TARDIR/"
install -m 0644 "$ROOT/build/linux/arii.png" "$TARDIR/"
install -m 0644 "$ROOT/LICENSE" "$ROOT/README.md" "$TARDIR/"
install -Dm 0644 "$ROOT/docs/guide/README.md" "$TARDIR/docs/guide/README.md"
tar -C "$WORK" -czf "$DIST/$APP-$VERSION-linux-$ARCH.tar.gz" "$(basename "$TARDIR")"

PKG="$WORK/deb"
install -Dm 0755 "$BIN" "$PKG/usr/bin/$APP"
install -Dm 0644 "$ROOT/build/linux/arii.desktop" "$PKG/usr/share/applications/arii.desktop"
install -Dm 0644 "$ROOT/build/linux/arii.png" "$PKG/usr/share/icons/hicolor/512x512/apps/arii.png"
install -Dm 0644 "$ROOT/LICENSE" "$PKG/usr/share/doc/$APP/copyright"
mkdir -p "$PKG/DEBIAN"
SIZE_KB="$(du -sk "$PKG/usr" | cut -f1)"
cat > "$PKG/DEBIAN/control" <<CONTROL
Package: $APP
Version: $VERSION
Section: games
Priority: optional
Architecture: $ARCH
Installed-Size: $SIZE_KB
Depends: libgtk-4-1, libwebkitgtk-6.0-4
Maintainer: arii contributors <noreply@github.com>
Homepage: https://github.com/${GITHUB_REPOSITORY:-arii/arii}
Description: Actually, Random Is Impossible - tabletop dice roller
 Desktop dice roller that mixes OS CSPRNG entropy with the public drand
 randomness beacon (XOR + SHA-256) and samples dice with Lemire's unbiased
 rejection method.
CONTROL
dpkg-deb -Zxz --root-owner-group --build "$PKG" "$DIST/${APP}_${VERSION}_${ARCH}.deb"

ls -la "$DIST"
