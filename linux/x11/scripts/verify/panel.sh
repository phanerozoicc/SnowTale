#!/usr/bin/env bash
# 设置窗口的容器内验证流程（由 ../verify-in-docker.sh 以 RUN=panel.sh 调用，
# 也可手工运行）。镜像里还需要 dbus 包（会话总线），基础镜像之外的部分见
# 仓库外的一次性派生镜像构建。
#
# 流程：双屏 Xvfb + 会话总线里正常启动应用，通过 dbusmenu 点击托盘的 设置… 项
# 打开设置窗口，然后用 xdotool 真实点击滑块、开关、显示器、单选和按钮，每一步
# 核对配置文件的变化并截图留证。显示器一节验证移动出托盘菜单的显示选择：
# 关掉第二屏的雪花、再开回来、以及最后一台显示器拒绝关闭。截图输出到 /out。
set -euo pipefail

SRC=${SRC:-/src/linux/x11}
OUT=${OUT:-/out}
WORK=/tmp/snowtale-panel-verify
export HOME=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath GOFLAGS=-mod=mod CGO_ENABLED=0
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}

rm -rf "$WORK"; mkdir -p "$WORK" "$OUT"
rm -f "$OUT"/*.png
cd "$SRC"

echo "== 0. 构建"
gofmt -l . | sed 's/^/   未格式化：/'
unformatted=$(gofmt -l .)
[ -z "$unformatted" ] || { echo "gofmt 不干净" >&2; exit 1; }
go vet ./...
go build -buildvcs=false -o "$WORK/snowtale" .
go build -buildvcs=false -o "$WORK/verify" ./scripts/verify
go test -count=1 ./internal/panel/ ./internal/tray/ ./internal/x11/ | sed 's/^/   /'

echo "== 1. 双屏 Xvfb 与会话总线"
# 两个 X 屏幕：显示选择只有在多于一台显示器时才存在。
Xvfb :99 -noreset -screen 0 1280x800x24 -screen 1 1024x768x24 >"$WORK/xvfb.log" 2>&1 &
XVFB=$!
trap 'kill $XVFB 2>/dev/null || true; kill $DBUSPID 2>/dev/null || true; kill $APP 2>/dev/null || true' EXIT
sleep 1
export DISPLAY=:99
xsetroot -solid '#101418'
DISPLAY=:99.1 xsetroot -solid '#101418'

# 会话总线：托盘图标（StatusNotifierItem）需要它。dbus-daemon 直接打印地址，
# 不依赖 dbus-launch。
BUSINFO=$(dbus-daemon --session --fork --print-address=1 --print-pid=1)
export DBUS_SESSION_BUS_ADDRESS=$(echo "$BUSINFO" | sed -n 1p)
DBUSPID=$(echo "$BUSINFO" | sed -n 2p)
echo "   会话总线：$DBUS_SESSION_BUS_ADDRESS (pid $DBUSPID)"

echo "== 2. 启动应用（两台显示器）"
printf '{"intensity": 340, "garlands": true, "fps": 60}\n' >"$WORK/config.json"
"$WORK/snowtale" --idle 0 --no-save --config "$WORK/config.json" >"$WORK/app.log" 2>&1 &
APP=$!
sleep 4
if ! kill -0 $APP 2>/dev/null; then
	echo "应用启动失败：" >&2
	cat "$WORK/app.log" >&2
	exit 1
fi
grep -q '托盘' "$WORK/app.log" && echo "   托盘已注册" || echo "   （托盘行未出现，继续）"
# 双屏都必须有覆盖层。
grep -q '屏幕 0' "$WORK/app.log" && grep -q '屏幕 1' "$WORK/app.log" && echo "   两台显示器都已覆盖"

echo "== 2b. 托盘菜单已经精简"
"$WORK/verify" menutree >"$WORK/menutree.txt"
cat "$WORK/menutree.txt" | sed 's/^/   /'
IDS=$(awk -F'\t' '{printf "%s ", $1}' "$WORK/menutree.txt")
# 双屏 Xvfb：即便有两台显示器也不再有 显示器 子菜单——显示选择已搬进设置
# 窗口。核心项恰好是 暂停(1)、设置(30)、分隔(50)、统计头(51)、三条统计(52..54)、
# 分隔(60)、退出(70)。
if [ "$IDS" != "1 30 50 51 52 53 54 60 70 " ]; then
	echo "托盘菜单的根级项 = $IDS（应为 1 30 50 51 52 53 54 60 70）——精简不完整" >&2
	exit 1
fi
grep -q $'^30\tstandard\t设置…' "$WORK/menutree.txt" || { echo "菜单里没有 设置… 项" >&2; exit 1; }
grep -q '显示器' "$WORK/menutree.txt" && { echo "托盘菜单里还有 显示器 项" >&2; exit 1; }
echo "   菜单恰好是核心项：暂停 / 设置… / 统计 / 退出，没有显示器子菜单"

# winid：在窗口树里找设置窗口。没有窗口管理器时 xwininfo 拿不出 UTF-8 的
# 窗口标题（显示 conversion failure），所以用几何认它：560×706 的窗口只有
# 设置窗口一个，覆盖层是全屏尺寸。
winid() {
	xwininfo -root -tree | awk '/560x706/{print $1; exit}'
}

echo "== 3. 通过托盘点击 设置…（菜单项 30）"
"$WORK/verify" trayclick -id 30
sleep 2
WID=$(winid)
if [ -z "$WID" ]; then
	echo "设置窗口没有出现" >&2
	cat "$WORK/app.log" >&2
	exit 1
fi
echo "   设置窗口 id：$WID"
xwininfo -id "$WID" | grep -F '560x706' | sed 's/^/   几何：/'
import -window root "$OUT/01-window-open.png"
import -window "$WID" "$OUT/02-panel-full.png"

# 窗口居中：几何是确定的（没有窗口管理器，位置就是创建时的位置）。
GEO=$(xwininfo -id "$WID" | awk '/Absolute upper-left X/{x=$4} /Absolute upper-left Y/{y=$4} END{print x, y}')
WX=$(echo "$GEO" | awk '{print $1}')
WY=$(echo "$GEO" | awk '{print $2}')
echo "   窗口位置：$WX,$WY"
[ "$WX" = 360 ] && [ "$WY" = 47 ] || echo "   注意：窗口不在预期的居中位置（无窗口管理器时应为 360,47）"

# 暂停下雪，直到窗口关闭测试为止：没有合成器时覆盖层是 XShape 轮廓模式，
# 落在设置窗口上的积雪会实实在在盖住窗口顶部的滑块行（雪本来就会积在窗口
# 上——这正是程序的功能），像素级的截图对比会变成拼运气。暂停后覆盖层完全
# 透明，点击穿透和截图都确定。覆盖层窗口本身一直在，显示器开关的 xwininfo
# 计数不受影响。
kill -USR1 $APP
sleep 1
grep -q '已暂停' "$WORK/app.log" && echo "   已暂停下雪（覆盖层完全透明）"

# click <窗口内 x> <y>：把坐标换算到根窗口后真实点击。
click() {
	xdotool mousemove $((WX + $1)) $((WY + $2)) click 1
	sleep 0.3
}

# waitlog <模式> [秒]：等应用日志出现一行。配置改动要经 SIGHUP 在主循环里
# 生效，而主循环可能被声音探测之类阻塞几秒，固定 sleep 不可靠。
waitlog() {
	local pat=$1 timeout=${2:-10} n=0
	while ! grep -q "$pat" "$WORK/app.log"; do
		n=$((n + 1))
		[ $((n * 3)) -lt $((timeout * 10)) ] || return 1
		sleep 0.3
	done
}

echo "== 4. 中文字形渲染检查"
# 裁出第一行开关的标签区域：有字和无字一块对比。像素计数用 verify -count。
convert "$OUT/02-panel-full.png" -crop 240x28+20+242 "$OUT/03-cjk-labels.png"
convert "$OUT/02-panel-full.png" -crop 240x10+300+20 "$OUT/04-blank-control.png"
N1=$("$WORK/verify" -count "$OUT/03-cjk-labels.png" -bg 1e2127 | grep -oE '^[0-9]+' | head -1)
BLANK=$("$WORK/verify" -count "$OUT/04-blank-control.png" -bg 1e2127 | grep -oE '^[0-9]+' | head -1)
echo "   标签区非背景像素：${N1:-?}（空白对照：${BLANK:-0}）"
if [ -z "$N1" ] || [ "$N1" -lt 200 ]; then
	echo "中文标签区域几乎没有笔画像素——字体渲染失败" >&2
	exit 1
fi
echo "   中文字形已渲染（笔画像素 ${N1} ≥ 200）；字形区分度由 go test TestFontDistinctGlyphs 覆盖"

echo "== 5. 点击强度滑块 75% 处"
BEFORE=$(grep -o '"intensity": [0-9]*' "$WORK/config.json" || true)
# 滑块轨道：x 22..538（宽 516），y 43；75% 处 x = 22 + 387 = 409。
click 409 43
sleep 1.5
INT=$(python3 -c "import json;print(json.load(open('$WORK/config.json'))['intensity'])" 2>/dev/null || grep -o '"intensity": *[0-9]*' "$WORK/config.json" | grep -o '[0-9]*')
echo "   点击后 intensity = ${INT:-?}（之前：${BEFORE:-?}）"
if [ -z "$INT" ] || [ "$INT" -lt 672 ] || [ "$INT" -gt 762 ]; then
	echo "强度应约为 712±40，实际 ${INT:-无效}" >&2
	exit 1
fi
grep -q '配置已重新加载' "$WORK/app.log" && echo "   应用已热加载配置"
import -window "$WID" "$OUT/05-slider-moved.png"

echo "== 6. 开关：顶部彩灯 关→开"
# 彩灯是两列开关中左列第 4 行（索引 3）：行区 x 20..268，y 242..265（行高 26）。
click 100 250
sleep 1.2
G1=$(python3 -c "import json;print(json.load(open('$WORK/config.json'))['garlands'])" 2>/dev/null || echo '?')
echo "   第一次点击后 garlands = $G1（应为 False）"
[ "$G1" = False ] || { echo "彩灯开关没有生效" >&2; exit 1; }
click 100 250
sleep 1.2
G2=$(python3 -c "import json;print(json.load(open('$WORK/config.json'))['garlands'])" 2>/dev/null || echo '?')
echo "   第二次点击后 garlands = $G2（应为 True）"
[ "$G2" = True ] || { echo "彩灯开关没有恢复" >&2; exit 1; }
import -window "$WID" "$OUT/06-toggles.png"

# 显示器一节：开关区之后、单选区之前。两台显示器一行两列，
# 行区 y 332..354：左列 x 20..278 是第一台（screen），右列 x 290..548 是
# 第二台（screen#2，即 X 屏幕 1）。
DISP_ROW_Y=343
SCR2_X=380
SCR1_X=100

echo "== 7. 显示器：关掉第二屏的雪花"
import -window "$WID" "$OUT/07a-displays-before.png"
# 屏幕 1 的覆盖层先确认存在：根窗口此时只有一个 1024×768 的子窗口。
N1_BEFORE=$(DISPLAY=:99.1 xwininfo -root -children | grep -c '1024x768+0+0' || true)
echo "   屏幕 1 覆盖层（关掉前）：$N1_BEFORE 个"
[ "$N1_BEFORE" = 1 ] || { echo "屏幕 1 一开始就没有覆盖层" >&2; exit 1; }
click $SCR2_X $DISP_ROW_Y
sleep 1
DISP=$(python3 -c "import json;print(json.load(open('$WORK/config.json')).get('displays', []))" 2>/dev/null || echo '?')
echo "   点击后 displays = $DISP（应为 ['screen']）"
[ "$DISP" = "['screen']" ] || { echo "显示器开关没有写出明确的名称列表" >&2; exit 1; }
if waitlog '不再覆盖显示器 screen#2' 15; then
	echo "   日志确认：不再覆盖显示器 screen#2"
else
	echo "日志里没有 不再覆盖显示器 screen#2" >&2
	tail -8 "$WORK/app.log" >&2
	exit 1
fi
sleep 0.5
N1_AFTER=$(DISPLAY=:99.1 xwininfo -root -children | grep -c '1024x768+0+0' || true)
echo "   屏幕 1 覆盖层（关掉后）：$N1_AFTER 个（应为 0）"
[ "$N1_AFTER" = 0 ] || { echo "屏幕 1 的覆盖层没有消失" >&2; exit 1; }
import -window root "$OUT/07b-screen0-after-off.png"
DISPLAY=:99.1 import -window root "$OUT/07c-screen1-after-off.png"
import -window "$WID" "$OUT/07d-displays-off.png"

echo "== 8. 显示器：最后一台拒绝关闭"
# 现在只有 screen 还开着：点它必须是空操作（空列表在配置里是"全部"，
# 恰恰和点击的本意相反，所以最后一台不可关）。
click $SCR1_X $DISP_ROW_Y
sleep 1.5
DISP2=$(python3 -c "import json;print(json.load(open('$WORK/config.json')).get('displays', []))" 2>/dev/null || echo '?')
echo "   点击唯一开着的显示器后 displays = $DISP2（应仍为 ['screen']）"
[ "$DISP2" = "['screen']" ] || { echo "最后一台显示器的开关没有被拒绝" >&2; exit 1; }
if waitlog '至少保留一个显示器下雪' 5; then
	echo "   日志确认：拒绝关闭最后一台"
else
	echo "日志里没有拒绝最后一台的记录" >&2
	exit 1
fi

echo "== 9. 显示器：开回第二屏，回到空列表（全部）"
click $SCR2_X $DISP_ROW_Y
sleep 1
DISP3=$(python3 -c "import json;print(json.load(open('$WORK/config.json')).get('displays', []))" 2>/dev/null || echo '?')
echo "   重新打开后 displays = $DISP3（应为 [] 即全部）"
[ "$DISP3" = "[]" ] || { echo "全部选中时没有写回空列表哨兵" >&2; exit 1; }
waitlog '显示器 全部' 15 || { echo "重新打开后配置没有热加载" >&2; exit 1; }
sleep 0.5
N1_BACK=$(DISPLAY=:99.1 xwininfo -root -children | grep -c '1024x768+0+0' || true)
echo "   屏幕 1 覆盖层（恢复后）：$N1_BACK 个（应为 1）"
[ "$N1_BACK" = 1 ] || { echo "屏幕 1 的覆盖层没有恢复" >&2; exit 1; }
import -window "$WID" "$OUT/09-displays-restored.png"
DISPLAY=:99.1 import -window root "$OUT/09b-screen1-restored.png"

echo "== 10. 单选：帧率 30"
# 显示器一节一行时，帧率行（第一个单选行）y 376..404，选项从 x 170 起。
click 185 386
sleep 1.5
FPSV=$(python3 -c "import json;print(json.load(open('$WORK/config.json'))['fps'])" 2>/dev/null || echo '?')
echo "   点击后 fps = $FPSV（应为 30）"
[ "$FPSV" = 30 ] || { echo "帧率单选没有生效" >&2; exit 1; }
grep -q '配置已重新加载' "$WORK/app.log" && echo "   应用日志确认热加载"
import -window "$WID" "$OUT/10-radio-fps30.png"
# 恢复 60，免得后面的检查受影响。
click 235 386
sleep 1

echo "== 11. 动作按钮：立即铲雪"
LOGSIZE_BEFORE=$(wc -c <"$WORK/app.log")
# 按钮行 y 610..644，四个按钮等宽，第一个中心约 (80, 627)。
click 80 627
sleep 1.5
if tail -c +$((LOGSIZE_BEFORE + 1)) "$WORK/app.log" | grep -q '立即铲雪'; then
	echo "   日志出现 立即铲雪"
else
	echo "点击 立即铲雪 后日志没有对应行" >&2
	tail -5 "$WORK/app.log" >&2
	exit 1
fi
import -window "$WID" "$OUT/11-actions.png"

echo "== 12. 外部改动配置 + SIGHUP，窗口跟着刷新"
# 先把强度改回 340 并截图滑块行；再改成 900 发 SIGHUP，同一区域必须变化。
python3 - <<EOF
import json
cfg = json.load(open('$WORK/config.json'))
cfg['intensity'] = 340
json.dump(cfg, open('$WORK/config.json', 'w'))
EOF
kill -HUP $APP
waitlog '密度 340' 15 || { echo "第一次 SIGHUP 没有热加载" >&2; exit 1; }
sleep 1
import -window "$WID" "$OUT/12-panel-before-sighup.png"
convert "$OUT/12-panel-before-sighup.png" -crop 560x44+0+14 "$OUT/12-slider-row-before.png"
python3 - <<EOF
import json
cfg = json.load(open('$WORK/config.json'))
cfg['intensity'] = 900
json.dump(cfg, open('$WORK/config.json', 'w'))
EOF
kill -HUP $APP
waitlog '密度 900' 15 || { echo "第二次 SIGHUP 没有热加载" >&2; exit 1; }
sleep 1
import -window "$WID" "$OUT/13-panel-after-sighup.png"
convert "$OUT/13-panel-after-sighup.png" -crop 560x44+0+14 "$OUT/13-slider-row-after.png"
DIFFN=$("$WORK/verify" -count "$OUT/12-slider-row-before.png" -diff "$OUT/13-slider-row-after.png" | grep -oE '^[0-9]+' | head -1)
echo "   滑块行差异像素：${DIFFN:-0}"
if [ -z "$DIFFN" ] || [ "$DIFFN" -lt 50 ]; then
	echo "SIGHUP 之后滑块行画面没有变化——窗口没有刷新" >&2
	exit 1
fi
echo "   SIGHUP 之后滑块行画面已刷新（配置强度 340 → 900）"

echo "== 13. WM_DELETE_WINDOW 关闭并重新打开"
# 恢复下雪，验证暂停/继续这一路也没有坏。
kill -USR1 $APP
sleep 1
grep -q '继续下雪' "$WORK/app.log" && echo "   已恢复下雪"
"$WORK/verify" winclose -window "$WID"
for i in $(seq 1 20); do
	[ -z "$(winid)" ] && break
	sleep 0.3
done
if [ -n "$(winid)" ]; then
	echo "WM_DELETE_WINDOW 之后窗口还在" >&2
	exit 1
fi
grep -q '设置窗口已关闭' "$WORK/app.log" && echo "   日志确认窗口关闭"
import -window root "$OUT/14-after-close.png"
# 重新打开。
"$WORK/verify" trayclick -id 30
sleep 2
WID2=$(winid)
[ -n "$WID2" ] || { echo "重新打开失败" >&2; exit 1; }
echo "   重新打开成功（id $WID2）"
# 已打开时再次点击应是 raise，而不是新开一个。
"$WORK/verify" trayclick -id 30
sleep 1
COUNT=$(xwininfo -root -tree | grep -c '560x706' || true)
echo "   重复点击后设置窗口数量：$COUNT（应为 1）"
[ "$COUNT" = 1 ] || { echo "出现了多个设置窗口" >&2; exit 1; }
import -window "$WID2" "$OUT/15-reopened.png"

echo "== 14. 应用退出"
kill -TERM $APP
wait $APP 2>/dev/null || true
echo
echo "全部通过。截图保存在 $OUT："
ls -1 "$OUT" | sed 's/^/   /'
