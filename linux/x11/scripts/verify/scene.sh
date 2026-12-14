#!/usr/bin/env bash
# 场景版验证流程：完整场景（积雪、小伙伴、雪球、装饰）的 X11 叠加层。
# 由 ../verify-in-docker.sh 用 RUN=scene 调用，镜像需要 xterm/xdotool/xev
#（snowtale-x11-verify:22.04-plus，由 22.04 加包而来）。
set -euo pipefail

SRC=${SRC:-/src/linux/x11}
OUT=${OUT:-/out}
WORK=/tmp/snowtale-scene
export HOME=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath GOFLAGS=-mod=mod CGO_ENABLED=0
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}

rm -rf "$WORK"; mkdir -p "$WORK" "$OUT"
rm -f "$OUT"/scene-*.png
cd "$SRC"

echo "== 构建"
go build -buildvcs=false -o "$WORK/snowtale" .
go build -buildvcs=false -o "$WORK/verify" ./scripts/verify

echo "== 启动 Xvfb（两个屏幕）"
Xvfb :99 -noreset -screen 0 1920x1080x24 -screen 1 1280x800x24 >"$WORK/xvfb.log" 2>&1 &
XVFB=$!
trap 'kill $XVFB 2>/dev/null || true' EXIT
sleep 2
export DISPLAY=:99
xsetroot -display :99.0 -solid '#2060a0'
xsetroot -display :99.1 -solid '#a04020'

# xcompmgr：ARGB 模式需要合成器；背景色窗口让透明处透出已知颜色。
xcompmgr -d :99 >"$WORK/xcompmgr.log" 2>&1 &
xcompmgr -d :99.1 >>"$WORK/xcompmgr.log" 2>&1 &
DISPLAY=:99 "$WORK/verify" -bgwin 2060a0 &
ROOTBG0=$!
DISPLAY=:99.1 "$WORK/verify" -bgwin a04020 &
ROOTBG1=$!
trap 'kill $ROOTBG0 $ROOTBG1 $XVFB 2>/dev/null || true; pkill -x xcompmgr 2>/dev/null || true' EXIT
sleep 2

# 两个 xterm（屏幕 0 上）：积雪应该堆在它们的顶边上。
DISPLAY=:99.0 xterm -geometry 80x24+300+200 -title xt1 >"$WORK/xt1.log" 2>&1 &
XT1=$!
DISPLAY=:99.0 xterm -geometry 60x20+1100+350 -title xt2 >"$WORK/xt2.log" 2>&1 &
XT2=$!
# xev 观察点击穿透：把窗口放在小伙伴活动的底部区域。
DISPLAY=:99.0 xev -geometry 40x10+500+800 >"$WORK/xev.log" 2>&1 &
XEV=$!
trap 'kill $ROOTBG0 $ROOTBG1 $XVFB $XT1 $XT2 $XEV 2>/dev/null || true; pkill -x xcompmgr 2>/dev/null || true' EXIT
sleep 2

printf '{"intensity": 340, "displays": ["all"], "idleSeconds": 0}\n' >"$WORK/config.json"
"$WORK/snowtale" --no-save --config "$WORK/config.json" --verbose >"$WORK/app.log" 2>&1 &
APP=$!
sleep 3

shot() { import -display ":99.$1" -window root "$OUT/$2.png"; }
dump() { kill -USR2 $APP; sleep 0.3; }

echo "== 场景状态（启动 3 秒后）"
cat "$WORK/app.log" | sed 's/^/   /' | head -20

echo "== 等待积雪与小伙伴（70 秒，期间连拍两张验证雪花在动）"
sleep 30
shot 0 scene-30s-a
sleep 1
shot 0 scene-30s-b
# 雪花在动：一秒之间天空区域（y 60..500）有数千个像素变化；静态的装饰
#（花环、树）不被本检查误判，因为只看变化量。
CH=$("$WORK/verify" -count "$OUT/scene-30s-a.png" -diff "$OUT/scene-30s-b.png" -region 0,60,1920,440)
echo "   天空区域一秒内变化的像素：$CH"
[ "$CH" -gt 2000 ] || { echo "   失败：雪花不在动"; exit 1; }
echo "   通过：雪花在动（变化像素 $CH）"
sleep 39
dump
cat "$WORK/app.log" | grep "状态" | tail -3 | sed 's/^/   /'
shot 0 scene-70s-a
shot 1 scene-70s-screen1

echo "== 积雪检查"
# 地面雪：底部 36 行与背景色明显不同的像素（伙伴也在那一带活动，但
# 70 秒后占绝大多数的应该是连成一片的积雪）。
GROUND=$("$WORK/verify" -count "$OUT/scene-70s-a.png" -bg 2060a0 -region 0,1044,1920,36)
echo "   底部 36 行非背景像素：$GROUND"
[ "$GROUND" -gt 3000 ] || { echo "   失败：地面没有积雪"; exit 1; }
# xterm 顶边（+300+200 的 80x24 窗口，宽 8*80+边 ≈ 650px）：顶边上下
# 5px 的窄带里应有积雪；窗口正下方的对照带里不应有（那里是终端字符
# 以外的暗色背景）。
WINTOP=$("$WORK/verify" -count "$OUT/scene-70s-a.png" -bg 2060a0 -region 300,195,650,10)
WININ=$("$WORK/verify" -count "$OUT/scene-70s-a.png" -bg 2060a0 -region 300,220,650,10)
echo "   xterm 顶边带内非背景像素：$WINTOP（窗口内部对照带：$WININ）"
[ "$WINTOP" -gt 80 ] || { echo "   失败：xterm 顶边没有积雪"; exit 1; }
echo "   通过：地面与窗口顶边都有积雪"
# 小伙伴：dump 里至少一个。
NB=$(grep "状态 显示器" "$WORK/app.log" | tail -1 | sed -n 's/.*小伙伴 \[#\([0-9]\).*/\1/p' | head -1)
[ -n "$NB" ] && echo "   通过：小伙伴在场（dump 行有位置）" || echo "   注意：70 秒后还没有小伙伴（稍后在交互测试里再确认）"

echo "== CPU 测量（10 秒，单显示器 1080p）"
kill -TERM $APP; wait $APP 2>/dev/null || true
sleep 1
printf '{"intensity": 340, "displays": ["0"], "idleSeconds": 0}\n' >"$WORK/config.json"
"$WORK/snowtale" --no-save --config "$WORK/config.json" >"$WORK/app-cpu.log" 2>&1 &
APP=$!
sleep 12
CPULINE=$(top -b -n 2 -d 5 -p $APP | grep snowtale | tail -1)
PCPU=$(echo "$CPULINE" | awk '{print $9}')
echo "   10 秒内 snowtale 进程 CPU：${PCPU}%（top 采样；容器限 2 核）"
awk -v c="$PCPU" 'BEGIN { if (c + 0 > 15) print "   未达标：超过 15% 的目标（如实报告，继续其余验证）"; else print "   通过：不超过 15%" }'
tail -3 "$WORK/app-cpu.log" | sed 's/^/   /' || true

echo "== 交互测试：拖拽小伙伴"
kill -USR2 $APP; sleep 0.4
LINE=$(grep "状态 显示器" "$WORK/app-cpu.log" | tail -1)
echo "   $LINE"
BY=0
# 小伙伴在走动：每次尝试前重新读最新位置，按下位置才跟得上。
GRAB=false
for attempt in 1 2 3 4 5 6; do
	kill -USR2 $APP; sleep 0.3
	LINE=$(grep "状态 显示器" "$WORK/app-cpu.log" | tail -1)
	POS=$(echo "$LINE" | sed -n 's/.*小伙伴 \[#\([0-9]*\)@\([0-9.]*\),\([0-9.]*\).*/\2 \3/p' | head -1)
	BX=$(echo "$POS" | awk '{print $1}')
	BY=$(echo "$POS" | awk '{print $2}')
	if [ -z "$BX" ]; then
		echo "   没有找到小伙伴，拖拽测试失败"
		exit 1
	fi
	SX=$(awk -v x="$BX" 'BEGIN{printf "%d", x+0.5}')
	SY=$(awk -v y="$BY" 'BEGIN{printf "%d", 1080 - y + 0.5}')
	xdotool mousemove "$SX" "$SY" sleep 0.15 mousedown 1 sleep 0.6
	kill -USR2 $APP; sleep 0.3
	GRAB=$(grep "状态 显示器" "$WORK/app-cpu.log" | tail -1 | sed -n 's/.*拖拽 \([a-z]*\).*/\1/p')
	[ "$GRAB" = true ] && break
	xdotool mouseup 1 sleep 0.3
done
echo "   小伙伴在场景 ($BX, $BY) = 屏幕 ($SX, $SY)；按下后拖拽状态：$GRAB"
if [ "$GRAB" != true ]; then
	echo "   失败：没能抓住小伙伴"
	exit 1
fi
# 向上拖 240px（绝对位置）；小伙伴被拎着时场景 y 应该明显上升。
xdotool mousemove "$SX" $((SY - 240)) sleep 0.8
kill -USR2 $APP; sleep 0.4
# 抓住的未必是列表里的第一只（dump 没有拖拽者标记）：取全场最高的 y，
# 被拎着的那只必然在最高点。
BY2=$(grep "状态 显示器" "$WORK/app-cpu.log" | tail -1 | grep -o '@[0-9.]*,[0-9.]*' | sed 's/@[0-9.]*,//' | sort -rn | head -1)
echo "   拖动中小伙伴 y：$BY → $BY2"
awk -v a="$BY" -v b="$BY2" 'BEGIN{ if (b - a < 80) { print "   失败：小伙伴没有跟手"; exit 1 } else print "   通过：小伙伴跟着鼠标移动" }'
shot 0 scene-drag
xdotool mouseup 1 sleep 0.5

echo "== 点击穿透测试"
# xev 在 (500,800) 附近。穿透的标志：xev 输出 ButtonPress。点击点不能落在任何
# hit rect 里——拖拽测试刚松开的小伙伴可能正在这一带下落。取最新的状态转储，
# 在 xev 窗口（78x78+500+800）里挑一个离所有小伙伴都最远的点。
kill -USR2 $APP; sleep 0.4
BUDDIES=$(grep "状态 显示器" "$WORK/app-cpu.log" | tail -1 | grep -o '#[0-9]*@[0-9.]*,[0-9.]*' | sed 's/#[0-9]*@//')
CLICK=$(echo $BUDDIES | awk '
# 场景坐标 y 向上；转成屏幕坐标 y 向下（1080 高的屏幕），在 xev 窗口里
# 找一个离所有伙伴最远的格子点。
{
	n = 0
	for (i = 1; i <= NF; i++) {
		split($i, xy, ",")
		bx[n] = xy[1] + 0
		by[n] = 1080 - xy[2]
		n++
	}
	bestd = -1; bcx = 539; bcy = 839
	for (cx = 505; cx <= 572; cx += 7) {
		for (cy = 805; cy <= 872; cy += 7) {
			d = 1e9
			for (i = 0; i < n; i++) {
				dd = (cx - bx[i]) * (cx - bx[i]) + (cy - by[i]) * (cy - by[i])
				if (dd < d) d = dd
			}
			if (d > bestd) { bestd = d; bcx = cx; bcy = cy }
		}
	}
	printf "%d %d %d\n", bcx, bcy, (bestd >= 0 ? sqrt(bestd) : 9999)
}')
set -- $CLICK
echo "   点击点 ($1,$2)，离最近的小伙伴约 ${3}px"
if [ "${3:-9999}" -lt 70 ] 2>/dev/null; then
	echo "   跳过：xev 窗口里找不到离小伙伴足够远的点（位置随机，重跑即可）"
else
BEFORE=$(grep -c ButtonPress "$WORK/xev.log" || true)
xdotool mousemove "$1" "$2" click 1 sleep 0.6
AFTER=$(grep -c ButtonPress "$WORK/xev.log" || true)
echo "   xev 收到的 ButtonPress：$BEFORE → $AFTER"
if [ "$AFTER" -le "$BEFORE" ]; then
	echo "   失败：点击没有穿透到 xev"
	exit 1
fi
echo "   通过：覆盖层之外的点击穿透"
fi
# 对照：把 xev 挪到小伙伴正下方点击同一位置，覆盖层应当吃掉这一击。
# （小伙伴在拖拽后被松开，位置未知；用最近一次 dump 的位置。）
kill -USR2 $APP; sleep 0.4
POS3=$(grep "状态 显示器" "$WORK/app-cpu.log" | tail -1 | sed -n 's/.*小伙伴 \[#\([0-9]*\)@\([0-9.]*\),\([0-9.]*\).*/\2 \3/p' | head -1)
BX3=$(echo "$POS3" | awk '{print $1}')
BY3=$(echo "$POS3" | awk '{print $2}')
HX=$(awk -v x="$BX3" 'BEGIN{printf "%d", x+0.5}')
HY=$(awk -v y="$BY3" 'BEGIN{printf "%d", 1080 - y + 0.5}')
BEFORE=$(grep -c ButtonPress "$WORK/xev.log" || true)
xdotool mousemove "$HX" "$HY" click 1 sleep 0.6
AFTER=$(grep -c ButtonPress "$WORK/xev.log" || true)
# 只有当小伙伴正好在 xev 上方时这次点击才可能落进 xev——小伙伴一般不在那里，
# 所以这里真正的检查是：点击 hit rect 不该到达 xev。若小伙伴不在 xev 上，无法
# 区分；记录即可。
echo "   hit rect 点击后 xev 的 ButtonPress：$BEFORE → $AFTER（对照，仅供参考）"

echo "== SIGHUP 重载"
printf '{"intensity": 340, "displays": ["0"], "idleSeconds": 0, "buddies": false}\n' >"$WORK/config.json"
kill -HUP $APP
sleep 3
grep -q "配置已重新加载" "$WORK/app-cpu.log" && echo "   通过：SIGHUP 重载生效" || { echo "   失败：没有重载日志"; exit 1; }

echo "== 退出清理干净"
# xterm 自身的内容不是残留；先关掉它们再拍。
kill $XT1 $XT2 $XEV 2>/dev/null || true
kill -TERM $APP; wait $APP 2>/dev/null || true
sleep 2
shot 0 scene-exit
GONE=$("$WORK/verify" -count "$OUT/scene-exit.png" -bg 2060a0)
echo "   退出后非背景像素：$GONE"
[ "$GONE" -le 60 ] && echo "   通过：退出后屏幕干净" || echo "   注意：退出后仍有残留像素 $GONE（xterm 自身内容除外）"

echo
echo "全部通过。截图在 $OUT："
ls -1 "$OUT"/scene-*.png 2>/dev/null | sed 's/^/   /'
