#!/usr/bin/env bash
# 构建 Linux 安装包（Ubuntu 22.04 / Debian），放到 dist/（或第一个参数指定的目录）：
#
#   snowtale_<版本>_amd64.deb、snowtale_<版本>_arm64.deb   X11 程序 + 系统级 GNOME 扩展
#   SnowTale@phanerozoicc-gnome42.zip                      GNOME 扩展（GNOME Shell 42），给 gnome-extensions install 用
#   SnowTale@phanerozoicc.zip                              同上，GNOME Shell 45 及以后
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
# The extension is installed twice, once per GNOME Shell generation (42 loads classic modules,
# 45 and later ES modules); /usr/share/gnome-shell/extensions/<uuid> is a link to the one for
# the installed GNOME Shell, made by the package's postinst.
SHARE="/usr/share/snowtale/gnome-extension"
VERSION="$(sed -nE 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' "$ROOT/package.json")"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/snowtale-deb.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

[ -n "$VERSION" ] || { echo "读不到 package.json 里的版本号" >&2; exit 1; }
mkdir -p "$OUT"

echo "==> 构建 GNOME 扩展"
make -C "$ROOT/linux/gnome-extension" zip BUILD_DIR="$WORK/ext" >/dev/null
cp "$WORK/ext/$UUID-gnome42.zip" "$WORK/ext/$UUID.zip" "$OUT/"

FILES=("$UUID-gnome42.zip" "$UUID.zip")
for arch in $ARCHES; do
    pkg="$WORK/root-$arch"
    echo "==> 构建 $arch"
    mkdir -p "$pkg/DEBIAN" "$pkg/usr/bin" "$pkg$SHARE/gnome42" "$pkg$SHARE/gnome45" \
        "$pkg/usr/share/doc/snowtale" "$pkg/usr/share/applications" \
        "$pkg/usr/share/icons/hicolor/scalable/apps" "$pkg/usr/share/snowtale/audio"

    (cd "$ROOT/linux/x11" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
        go build -buildvcs=false -trimpath -ldflags "-s -w" -o "$pkg/usr/bin/snowtale" .)
    # 启动台/应用菜单入口与图标（托盘图标由程序自己在运行时用 StatusNotifierItem 提供）。
    cp "$ROOT/linux/x11/packaging/snowtale.desktop" "$pkg/usr/share/applications/"
    cp "$ROOT/linux/x11/packaging/snowtale.svg" "$pkg/usr/share/icons/hicolor/scalable/apps/"
    cp -R "$WORK/ext/stage-gnome42/$UUID" "$pkg$SHARE/gnome42/"
    cp -R "$WORK/ext/stage-gnome45/$UUID" "$pkg$SHARE/gnome45/"
    # 内置圣诞音乐（Kevin MacLeod 的 CC-BY 4.0 曲目的 Opus 转码）：GNOME 扩展
    # 和 X11 程序共用同一批文件，X11 程序从 /usr/share/snowtale/audio 读取。
    cp "$ROOT"/linux/music/*.opus "$pkg/usr/share/snowtale/audio/"
    mkdir -p "$pkg/usr/share/gnome-shell/extensions"
    # Until postinst runs, the link points at the current generation (most machines).
    ln -s "../../snowtale/gnome-extension/gnome45/$UUID" "$pkg/usr/share/gnome-shell/extensions/$UUID"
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

Files: usr/share/snowtale/audio/*.opus
Copyright: Kevin MacLeod (incompetech.com)
License: CC-BY-4.0
 We Wish you a Merry Christmas, Jingle Bells, Deck the Halls B, Silent Night
 and Dance of the Sugar Plum Fairies by Kevin MacLeod, licensed under
 Creative Commons: By Attribution 4.0
 <https://creativecommons.org/licenses/by/4.0/>.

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
  * a GNOME Shell extension for Wayland and Xorg sessions (GNOME Shell 42
    and 45 and later), installed system-wide; after logging in again,
    enable it with "gnome-extensions enable $UUID";
  * /usr/bin/snowtale, a standalone X11 program for other X11 desktops
    ("snowtale --help").
 .
 You choose the displays it snows on. Mouse clicks pass through; sound
 effects and the bundled Christmas music are off by default and can be
 switched on in the config file ("sound", "music", "soundVolume") — playback
 shells out to pw-play, paplay or aplay, whichever the system has.
CONTROL

    # The link names the build for the GNOME Shell that is installed (45 and later unless
    # gnome-shell says otherwise); upgrading from a package that had a real directory there
    # must not leave a link inside that directory.
    cat > "$pkg/DEBIAN/postinst" <<'POSTINST'
#!/bin/sh
set -e
case "$1" in
    configure|abort-upgrade|abort-remove|abort-deconfigure)
        link=/usr/share/gnome-shell/extensions/SnowTale@phanerozoicc
        target=../../snowtale/gnome-extension/gnome45/SnowTale@phanerozoicc
        major=$(gnome-shell --version 2>/dev/null | sed -nE 's/^GNOME Shell ([0-9]+).*/\1/p')
        if [ -n "$major" ] && [ "$major" -lt 45 ]; then
            target=../../snowtale/gnome-extension/gnome42/SnowTale@phanerozoicc
        fi
        if [ -d "$link" ] && [ ! -L "$link" ]; then
            rm -rf "$link"
        fi
        rm -f "$link"
        ln -s "$target" "$link"
        ;;
esac
POSTINST

    find "$pkg" -type d -exec chmod 755 {} +
    find "$pkg" -type f -exec chmod 644 {} +
    chmod 755 "$pkg/usr/bin/snowtale" "$pkg/DEBIAN/postinst"
    (cd "$pkg" && find . -type f ! -path './DEBIAN/*' -print0 | sort -z | xargs -0 md5sum \
        | sed 's|  \./|  |' > DEBIAN/md5sums)

    name="snowtale_${VERSION}_${arch}.deb"
    dpkg-deb --build --root-owner-group "$pkg" "$OUT/$name" >/dev/null
    FILES+=("$name")
done

(cd "$OUT" && sha256sum "${FILES[@]}" > SHA256SUMS)
ls -l "${FILES[@]/#/$OUT/}" "$OUT/SHA256SUMS"
