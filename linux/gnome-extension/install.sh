#!/usr/bin/env bash
# SnowTale（GNOME Shell 扩展）安装 / 卸载脚本。
#
#   ./install.sh                构建并安装，然后启用扩展
#   ./install.sh --no-enable    只安装，不启用
#   ./install.sh --skip-build   不重新构建（使用 _build/ 里已有的 zip）
#   ./install.sh --uninstall    禁用并删除扩展
#
# Wayland 下安装或升级后需要注销并重新登录，扩展才会被 GNOME Shell 加载。

set -euo pipefail

cd "$(dirname "$(readlink -f "$0")")"

UUID="SnowTale@phanerozoicc"
ZIP="_build/${UUID}.zip"
EXT_DIR="${HOME:?}/.local/share/gnome-shell/extensions/${UUID}"

ENABLE=1
BUILD=1
UNINSTALL=0
for arg in "$@"; do
    case "$arg" in
        --no-enable) ENABLE=0 ;;
        --skip-build) BUILD=0 ;;
        --uninstall) UNINSTALL=1 ;;
        -h|--help)
            sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'
            exit 0 ;;
        *)
            echo "未知参数：$arg（可用：--no-enable --skip-build --uninstall）" >&2
            exit 2 ;;
    esac
done

need() {
    if ! command -v "$1" >/dev/null 2>&1; then
        echo "缺少命令：$1 —— 请先安装：sudo apt install $2" >&2
        exit 1
    fi
}

if [ "$UNINSTALL" = 1 ]; then
    if command -v gnome-extensions >/dev/null 2>&1 && [ -d "$EXT_DIR" ]; then
        gnome-extensions disable "$UUID" 2>/dev/null || true
    fi
    case "$EXT_DIR" in
        */gnome-shell/extensions/"$UUID") rm -rf -- "$EXT_DIR" ;;
        *) echo "拒绝删除意外的路径：$EXT_DIR" >&2; exit 1 ;;
    esac
    echo "已卸载 SnowTale。"
    exit 0
fi

need make "make"
need zip "zip"
need glib-compile-schemas "libglib2.0-bin"
need msgfmt "gettext"

if [ "$BUILD" = 1 ]; then
    make zip
elif [ ! -f "$ZIP" ]; then
    echo "找不到 $ZIP —— 请去掉 --skip-build，或先运行 make。" >&2
    exit 1
fi

need gnome-extensions "gnome-shell"
gnome-extensions install --force "$ZIP"
echo "已安装到 $EXT_DIR"

if [ "$ENABLE" = 1 ]; then
    # 在 Wayland 会话里，新安装的扩展要重新登录后才被 Shell 认识，所以启用失败不算错误。
    if gnome-extensions enable "$UUID" 2>/dev/null; then
        echo "已启用 SnowTale。"
    else
        echo "请在重新登录后启用："
        echo "    gnome-extensions enable $UUID"
    fi
fi

echo
echo "Wayland：注销并重新登录后生效。"
echo "Xorg：按 Alt+F2，输入 r 并回车（或重新登录）。"
echo "顶栏会出现雪花图标 ❄，点击即可开关下雪、选择显示器、打开偏好设置。"
