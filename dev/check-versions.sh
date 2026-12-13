#!/usr/bin/env bash
# 检查各处的版本号一致：package.json 是唯一的来源，macOS 的 make-app.sh 从它读取版本，
# Linux 的 X11 程序自己保存了一份（linux/x11/main.go 的 Version）。发版前和 CI 里用。
#
# 用法：bash dev/check-versions.sh [期望的版本]        默认拿 package.json 的版本来比
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

package="$(sed -nE 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' "$ROOT/package.json")"
x11="$(sed -nE 's/^const Version = "([^"]+)".*/\1/p' "$ROOT/linux/x11/main.go")"
want="${1:-$package}"

[ -n "$want" ] || { echo "读不到 package.json 里的版本号" >&2; exit 1; }
for pair in "package.json=$package" "linux/x11/main.go=$x11"; do
    name="${pair%%=*}"
    value="${pair#*=}"
    if [ "$value" != "$want" ]; then
        echo "版本号不一致：$name 里是 \"$value\"，期望 \"$want\"" >&2
        exit 1
    fi
done
echo "版本号一致：$want"
