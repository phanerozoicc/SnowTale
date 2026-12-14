#!/usr/bin/env bash
# 在真实的桌面上验证 X11 版：真实的 RandR、真实的多显示器、真实的合成器。容器里的
# Xvfb 每块屏幕只有一块名为 "screen" 的输出，查不出读错 RandR 应答这类问题（见
# internal/x11/ext_test.go）。
#
# 用法：scripts/verify-desktop.sh [snowtale 可执行文件]
#   DISPLAY       要测试的 X 显示（默认取环境变量）
#   FPS=N         验证时的帧率上限（默认 20： snow 本身会不会拖慢桌面不在这里量，
#                 正在用这台机器的人不该被测试打断；FPS=60 用默认设置）
#
# 需要 xwininfo（x11-utils）；没有给出可执行文件时用 go build 现编一个（需要 Go）。
# 屏幕上会下一分多钟的雪，鼠标和键盘照常可用。只读覆盖窗口的形状（一次 ShapeQueryExtents），
# 不抓屏、不读像素——整屏截图会让 X server 停顿，正在用桌面的人会感觉到。设置写到临时目录
# 里的配置文件，不动 ~/.config/snowtale。
#
# 检查的内容：
#   1. --list-displays 列出的是各个显示器（不是整块屏幕的 "screen-N"）。
#   2. 全部 / 第 1 个 / 按名字 / primary：每个选中的显示器上恰好一个覆盖窗口，位置和
#      大小与显示器一致，窗口上有雪花（边界形状铺开了）；没选中的显示器上没有窗口。
#   3. SIGUSR1 暂停后覆盖窗口是空的，再发一次恢复。
#   4. 第二个实例立刻退出。
#   5. --displays 的选择写进配置文件，下次不带参数启动时仍然生效。
#   6. 改配置文件后 SIGHUP：显示器选择跟着变。
#   7. SIGTERM 退出，覆盖窗口全部消失；--transparency shape（轮廓模式）单独跑一遍。
set -uo pipefail

HERE="$(cd "$(dirname "$(readlink -f "$0")")" && pwd)"
BIN="${1:-}"
FPS="${FPS:-20}"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/snowtale-desktop.XXXXXX")"
CONFIG="$WORK/config.json"
LOG="$WORK/app.log"
APP=""
FAILS=0

cleanup() {
    [ -n "$APP" ] && kill -TERM "$APP" 2>/dev/null
    wait 2>/dev/null
    rm -rf "$WORK"
}
trap cleanup EXIT

command -v xwininfo >/dev/null 2>&1 || { echo "缺少命令：xwininfo（x11-utils）" >&2; exit 2; }
[ -n "${DISPLAY:-}" ] || { echo "没有 DISPLAY：请在要测试的 X 会话里运行" >&2; exit 2; }
if [ -z "$BIN" ]; then
    command -v go >/dev/null 2>&1 || { echo "没有给出可执行文件，也没有 go" >&2; exit 2; }
    BIN="$WORK/snowtale"
    (cd "$HERE/.." && CGO_ENABLED=0 go build -buildvcs=false -o "$BIN" .) || exit 2
fi
BIN="$(readlink -f "$BIN")"
[ -x "$BIN" ] || { echo "无法执行：$BIN" >&2; exit 2; }
if pgrep -x snowtale >/dev/null 2>&1 || pgrep -x "$(basename "$BIN")" >/dev/null 2>&1; then
    echo "已经有一个 snowtale 在运行：同一时间只允许一个实例，先退出它再验证" >&2
    exit 2
fi

pass() { echo "  PASS  $*"; }
fail() { echo "  FAIL  $*"; FAILS=$((FAILS + 1)); }
step() { echo; echo "== $*"; }
finish() { echo; echo "$FAILS 项检查失败"; exit "$FAILS"; }

# overlays：覆盖窗口的 id，每行一个。
overlays() { xwininfo -root -tree | awk '/"SnowTale"/ {print $1}'; }

# info <window>：窗口的 "W H X Y"，然后是边界形状的宽和高（没有形状时为 0 0）。每一帧都把
# 边界形状设成雪花所在的矩形，ARGB 模式也一样，所以形状能说明窗口上有没有雪花。
info() {
    # 行首的空格会让 awk 的字段分隔符把它们吃掉、字段号错位，所以先把行首空格剥掉。
    xwininfo -id "$1" -shape | awk -F': *' '
        {sub(/^ +/, "")}
        /^Width:/ {w=$2} /^Height:/ {h=$2}
        /Absolute upper-left X/ {x=$2} /Absolute upper-left Y/ {y=$2}
        /Window shape extents:/ {split($2, e, /[x+]/); sw=e[1]; sh=e[2]}
        END {printf "%d %d %d %d %d %d", w, h, x, y, sw, sh}'
}

# snowing <window>：边界形状至少铺到窗口的四成见方（0 = 窗口是空的）。
snowing() {
    read -r w h _ _ sw sh <<<"$(info "$1")"
    [ "$((sw * sh))" -ge "$((w * h * 16 / 100))" ] && echo 1 || echo 0
}

# start <arguments…>：启动应用，等到第一条统计（每 5 秒一条）。
start() {
    : >"$LOG"
    "$BIN" --verbose --idle 0 --fps "$FPS" --config "$CONFIG" "$@" >"$LOG" 2>&1 &
    APP=$!
    local i
    for i in $(seq 1 40); do
        grep -q '统计' "$LOG" && return 0
        kill -0 "$APP" 2>/dev/null || return 1
        sleep 0.25
    done
    return 1
}

# stop：SIGTERM，要求应用退出并且不再有覆盖窗口。
stop() {
    local i
    kill -TERM "$APP" 2>/dev/null
    for i in $(seq 1 40); do
        kill -0 "$APP" 2>/dev/null || break
        sleep 0.25
    done
    if kill -0 "$APP" 2>/dev/null; then
        fail "收到 SIGTERM 后 10 秒内没有退出"
        kill -KILL "$APP" 2>/dev/null
    elif ! grep -q '退出' "$LOG"; then
        fail "退出时日志里没有“退出”：$(tail -n 2 "$LOG" | tr '\n' ' ')"
    fi
    wait "$APP" 2>/dev/null
    APP=""
    sleep 0.5
    local left
    left="$(overlays | wc -l)"
    [ "$left" = 0 ] || fail "退出后还留着 $left 个覆盖窗口"
}

# stat <正则，一个捕获组>：最后一条统计里的一项。
stat() { grep '统计' "$LOG" | tail -n 1 | sed -nE "s|.*$1.*|\\1|p"; }

# check_selection <label> <expected geometries…>：选中的显示器各有一个窗口，其余没有。
check_selection() {
    local label="$1"; shift
    local want=("$@") id geo w h x y sw sh found i ok=1
    local ids
    ids="$(overlays)"
    [ -n "$ids" ] || { fail "$label：没有覆盖窗口"; return; }
    for id in $ids; do
        read -r w h x y sw sh <<<"$(info "$id")"
        geo="${w}x${h}+${x}+${y}"
        found=0
        for i in "${!want[@]}"; do
            [ "${want[i]:-}" = "$geo" ] && found=1 && unset 'want[i]'
        done
        if [ "$found" = 1 ]; then
            if [ "$((sw * sh))" -ge "$((w * h * 16 / 100))" ]; then
                pass "$label：$geo 上有雪花（边界形状 ${sw}×${sh}）"
            else
                fail "$label：$geo 上没有雪花（边界形状 ${sw}×${sh}）"
            fi
        else
            fail "$label：多出一个窗口 $geo"
            ok=0
        fi
    done
    for i in "${!want[@]}"; do
        [ -n "${want[i]:-}" ] && { fail "$label：${want[i]} 上没有覆盖窗口"; ok=0; }
    done
    if grep -qE '无法在|失败|警告' "$LOG"; then
        fail "$label：日志里有问题：$(grep -E '无法在|失败|警告' "$LOG" | head -n 2 | tr '\n' ' ')"
        ok=0
    fi
    return 0
}

# all_snowing <0|1>：每个覆盖窗口上有没有雪花。
all_snowing() {
    local id
    for id in $(overlays); do
        [ "$(snowing "$id")" = "$1" ] || { echo "$id"; return; }
    done
}

# ----- 1. 显示器列表 ---------------------------------------------------------------------

step "1. --list-displays"
"$BIN" --list-displays --no-save --config "$CONFIG" | tee "$WORK/list.txt"
NAMES=() GEOS=()
while read -r mark index name rest; do
    [[ "$index" =~ ^[0-9]+:$ ]] || continue
    [[ "$rest" =~ ([0-9]+)×([0-9]+)\+([0-9]+)\+([0-9]+) ]] || continue
    NAMES+=("$name")
    GEOS+=("${BASH_REMATCH[1]}x${BASH_REMATCH[2]}+${BASH_REMATCH[3]}+${BASH_REMATCH[4]}")
done <"$WORK/list.txt"
if [ "${#NAMES[@]}" -ge 1 ] && [[ " ${NAMES[*]} " != *" screen-"* ]]; then
    pass "列出 ${#NAMES[@]} 个显示器：${NAMES[*]}"
else
    fail "只列出整块屏幕（${NAMES[*]:-无}）：RandR 应答没有被读出来"
    finish
fi
PRIMARY=""
while read -r mark index name rest; do
    [[ "$index" =~ ^[0-9]+:$ ]] && [[ "$rest" == *主显示器* ]] && PRIMARY="$name"
done <"$WORK/list.txt"
[ -n "$PRIMARY" ] && echo "  主显示器：$PRIMARY"
[ "${#NAMES[@]}" -ge 2 ] || echo "  只有一个显示器：跳过逐个选择显示器和 primary 的场景"

# ----- 2. 选择显示器 ---------------------------------------------------------------------

step "2. 全部显示器"
printf '{"displays": ["all"]}\n' >"$CONFIG"
start || { fail "启动失败：$(tail -n 3 "$LOG" | tr '\n' ' ')"; finish; }
sleep 2
check_selection "全部显示器" "${GEOS[@]}"
RATE="$(stat '统计：([0-9.]+) 帧/秒')"
if [ -n "$RATE" ] && awk -v r="$RATE" 'BEGIN {exit !(r > 10)}'; then
    pass "每秒 $RATE 帧（上限 $FPS），X 错误 $(stat 'X 错误 ([0-9]+)') 个"
else
    fail "帧率 ${RATE:-?}：$(grep '统计' "$LOG" | tail -n 1)"
fi

step "3. SIGUSR1 暂停 / 继续"
kill -USR1 "$APP"; sleep 1.5
if [ -z "$(all_snowing 0)" ]; then
    pass "暂停后覆盖窗口是空的"
else
    fail "暂停后 $(all_snowing 0) 上还有雪花"
fi
kill -USR1 "$APP"; sleep 2.5
if [ -z "$(all_snowing 1)" ]; then
    pass "再发一次 SIGUSR1，雪花恢复"
else
    fail "继续后 $(all_snowing 1) 上没有雪花"
fi

step "4. 同一时间只运行一个实例"
"$BIN" --idle 0 --no-save --config "$CONFIG" >"$WORK/second.log" 2>&1
if [ $? = 1 ] && grep -q '已经在运行' "$WORK/second.log"; then
    pass "第二个实例立刻退出：$(cat "$WORK/second.log" | cut -d' ' -f2-)"
else
    fail "第二个实例没有退出：$(cat "$WORK/second.log")"
fi
stop

if [ "${#NAMES[@]}" -ge 2 ]; then
    step "5. 只选第 2 个显示器（--displays 1）"
    printf '{"displays": ["all"]}\n' >"$CONFIG"
    start --displays 1 --no-save || fail "启动失败"
    sleep 2
    check_selection "--displays 1" "${GEOS[1]}"
    stop

    step "6. 按名字选（--displays ${NAMES[0]}），并记住这个选择"
    printf '{"displays": ["all"]}\n' >"$CONFIG"
    start --displays "${NAMES[0]}" || fail "启动失败"
    sleep 2
    check_selection "--displays ${NAMES[0]}" "${GEOS[0]}"
    stop
    if grep -q "\"${NAMES[0]}\"" "$CONFIG"; then
        pass "选择写进了配置文件：$(tr -d ' \n' <"$CONFIG" | cut -c1-60)…"
    else
        fail "配置文件里没有这个选择：$(cat "$CONFIG")"
    fi

    step "7. 不带参数启动：沿用配置文件里的选择，然后改配置文件并 SIGHUP"
    start || fail "启动失败"
    sleep 1.5
    check_selection "沿用配置文件" "${GEOS[0]}"
    printf '{"intensity": 300, "displays": ["%s"]}\n' "${NAMES[1]}" >"$CONFIG"
    kill -HUP "$APP"
    for i in $(seq 1 20); do
        grep -q '配置已重新加载' "$LOG" && break
        sleep 0.25
    done
    grep -q '配置已重新加载' "$LOG" && pass "SIGHUP 后重新读取了配置文件" || fail "SIGHUP 后没有重新加载"
    sleep 2
    check_selection "SIGHUP 之后" "${GEOS[1]}"
    stop

    if [ -n "$PRIMARY" ]; then
        step "8. --displays primary"
        printf '{"displays": ["all"]}\n' >"$CONFIG"
        start --displays primary --no-save || fail "启动失败"
        sleep 2
        i=0
        while [ "${NAMES[i]}" != "$PRIMARY" ]; do i=$((i + 1)); done
        check_selection "--displays primary" "${GEOS[i]}"
        stop
    fi
fi

step "9. --transparency shape（轮廓模式）"
printf '{"displays": ["all"]}\n' >"$CONFIG"
start --transparency shape --no-save || fail "启动失败"
sleep 2
check_selection "轮廓模式" "${GEOS[@]}"
stop

finish
