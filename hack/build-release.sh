#!/usr/bin/env bash
#
# Cross-compile frpc-txtdomain for multiple platforms and package release
# archives into dist/.
#
# Targets:
#   windows/amd64  -> .zip  (high compression)
#   linux/amd64    -> .tar.gz
#   linux/arm64    -> .tar.gz  (Raspberry Pi 4/5, ARM64 Debian/Ubuntu)
#   linux/arm/v7   -> .tar.gz  (Raspberry Pi 2/3, 32-bit Debian/Ubuntu)
#
# Usage:
#   ./hack/build-release.sh            # uses VERSION env or "dev"
#   VERSION=0.72.1 ./hack/build-release.sh
#
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

VERSION="${VERSION:-dev}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
PKG="./cmd/frpc-txtdomain"
BINARY="frpc-txtdomain"
LDFLAGS="-s -w \
  -X github.com/CoiiChan/frpc-txtdomain/cmd/frpc-txtdomain/sub.Version=${VERSION} \
  -X github.com/CoiiChan/frpc-txtdomain/cmd/frpc-txtdomain/sub.Commit=${COMMIT} \
  -X github.com/CoiiChan/frpc-txtdomain/cmd/frpc-txtdomain/sub.BuildDate=${BUILD_DATE}"

DIST="$ROOT_DIR/dist"
rm -rf "$DIST"
mkdir -p "$DIST"

# build <GOOS> <GOARCH> <GOARM> <label>
build() {
  local goos="$1" goarch="$2" goarm="$3" label="$4"
  local outdir="$DIST/$label"
  mkdir -p "$outdir"

  local binname="$BINARY"
  [ "$goos" = "windows" ] && binname="${BINARY}.exe"

  echo ">> building $label ($goos/$goarch${goarm:+/v$goarm})"
  GOOS="$goos" GOARCH="$goarch" GOARM="$goarm" CGO_ENABLED=0 \
    go build -tags noweb -trimpath -ldflags "$LDFLAGS" -o "$outdir/$binname" "$PKG"

  # Ship the example config and license with every archive.
  cp "$ROOT_DIR/conf/frpc.toml.example" "$outdir/frpc.toml.example"
  cp "$ROOT_DIR/README.md" "$outdir/README.md"
  cp "$ROOT_DIR/LICENSE" "$outdir/LICENSE"
}

# package_zip <label>
package_zip() {
  local label="$1"
  echo ">> packaging $label.zip"
  ( cd "$DIST" && zip -9 -r -q "${label}.zip" "$label" )
  rm -rf "$DIST/$label"
}

# package_targz <label>
package_targz() {
  local label="$1"
  echo ">> packaging $label.tar.gz"
  ( cd "$DIST" && tar -czf "${label}.tar.gz" "$label" )
  rm -rf "$DIST/$label"
}

echo "== frpc-txtdomain release build: version=$VERSION commit=$COMMIT =="

build windows amd64 "" "frpc-txtdomain_${VERSION}_windows_amd64"
package_zip "frpc-txtdomain_${VERSION}_windows_amd64"

build linux amd64 "" "frpc-txtdomain_${VERSION}_linux_amd64"
package_targz "frpc-txtdomain_${VERSION}_linux_amd64"

build linux arm64 "" "frpc-txtdomain_${VERSION}_linux_arm64"
package_targz "frpc-txtdomain_${VERSION}_linux_arm64"

build linux arm 7 "frpc-txtdomain_${VERSION}_linux_armv7"
package_targz "frpc-txtdomain_${VERSION}_linux_armv7"

echo ""
echo "== done. artifacts in dist/ =="
ls -lh "$DIST"

# Emit checksums for release verification.
( cd "$DIST" && sha256sum ./* > checksums.txt && echo "" && echo "== checksums.txt ==" && cat checksums.txt )
