#!/usr/bin/env bash
# 构建 Linux 安装包（Ubuntu 22.04 / Debian），放到 dist/（或第一个参数指定的目录）：
#
#   snowtale_<版本>_amd64.deb、snowtale_<版本>_arm64.deb   X11 程序 + 系统级 GNOME 扩展
#   SnowTale@phanerozoicc.zip                              GNOME 扩展，给 gnome-extensions install 用
#   SHA256SUMS
#
# 用法：bash linux/scripts/build-deb.sh [输出目录]        ARCHES="amd64" 只构建一个架构
# 需要 go、make、glib-compile-schemas（libglib2.0-bin）、msgfmt（gettext）、zip、dpkg-deb。
# 在 Ubuntu 22.04 上构建；X11 程序是静态链接的，装包的机器不需要再装别的依赖。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
OUT="${1:-$ROOT/dist}"
ARCHES="${ARCHES:-amd64 arm64}"
UUID="SnowTale@phanerozoicc"
EXT_DIR="/usr/share/gnome-shell/extensions/$UUID"
VERSION="$(sed -nE 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' "$ROOT/package.json")"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/snowtale-deb.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

[ -n "$VERSION" ] || { echo "读不到 package.json 里的版本号" >&2; exit 1; }
mkdir -p "$OUT"

echo "==> 构建 GNOME 扩展"
make -C "$ROOT/linux/gnome-extension" zip BUILD_DIR="$WORK/ext" >/dev/null
cp "$WORK/ext/$UUID.zip" "$OUT/$UUID.zip"

FILES=("$UUID.zip")
for arch in $ARCHES; do
    pkg="$WORK/root-$arch"
    echo "==> 构建 $arch"
    mkdir -p "$pkg/DEBIAN" "$pkg/usr/bin" "$pkg$EXT_DIR" "$pkg/usr/share/doc/snowtale"

    (cd "$ROOT/linux/x11" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
        go build -buildvcs=false -trimpath -ldflags "-s -w" -o "$pkg/usr/bin/snowtale" .)
    cp -R "$WORK/ext/$UUID/." "$pkg$EXT_DIR/"
    cp "$ROOT/linux/README.md" "$pkg/usr/share/doc/snowtale/README.md"

    cat > "$pkg/usr/share/doc/snowtale/copyright" <<'COPYRIGHT'
Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/
Upstream-Name: SnowTale
Source: https://github.com/phanerozoicc/SnowTale

Files: *
Copyright: 2026 Shi Yike
           2026 SnowTale Contributors
           2026 phanerozoicc (multi-display and Linux edition)
License: MIT

License: MIT
 Permission is hereby granted, free of charge, to any person obtaining a copy
 of this software and associated documentation files (the "Software"), to deal
 in the Software without restriction, including without limitation the rights
 to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
 copies of the Software, and to permit persons to whom the Software is
 furnished to do so, subject to the following conditions:
 .
 The above copyright notice and this permission notice shall be included in all
 copies or substantial portions of the Software.
 .
 THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
 IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
 FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
 AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
 LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
 OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
 SOFTWARE.
COPYRIGHT

    cat > "$pkg/DEBIAN/control" <<CONTROL
Package: snowtale
Version: $VERSION
Architecture: $arch
Maintainer: phanerozoicc <phanerozoicc@users.noreply.github.com>
Installed-Size: $(du -sk --exclude=DEBIAN "$pkg" | cut -f1)
Section: x11
Priority: optional
Enhances: gnome-shell
Homepage: https://github.com/phanerozoicc/SnowTale
Description: Falling snow over the desktop (GNOME Shell extension and X11 app)
 SnowTale draws falling snow over the whole desktop. One package, two programs:
 .
  * a GNOME Shell 42 extension for Wayland and Xorg sessions, installed
    system-wide; after logging in again, enable it with
    "gnome-extensions enable $UUID";
  * /usr/bin/snowtale, a standalone X11 program for other X11 desktops
    ("snowtale --help").
 .
 You choose the displays it snows on. Mouse clicks pass through; there is
 no sound and no music.
CONTROL

    find "$pkg" -type d -exec chmod 755 {} +
    find "$pkg" -type f -exec chmod 644 {} +
    chmod 755 "$pkg/usr/bin/snowtale"
    (cd "$pkg" && find . -type f ! -path './DEBIAN/*' -print0 | sort -z | xargs -0 md5sum \
        | sed 's|  \./|  |' > DEBIAN/md5sums)

    name="snowtale_${VERSION}_${arch}.deb"
    dpkg-deb --build --root-owner-group "$pkg" "$OUT/$name" >/dev/null
    FILES+=("$name")
done

(cd "$OUT" && sha256sum "${FILES[@]}" > SHA256SUMS)
ls -l "${FILES[@]/#/$OUT/}" "$OUT/SHA256SUMS"
