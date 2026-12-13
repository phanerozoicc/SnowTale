#!/usr/bin/env bash
# 在容器内执行的验证流程（由 ../verify-in-docker.sh 调用，也可手工运行）。
#
# 需要：Go 1.18+、Xvfb、ImageMagick（convert/display/import）、x11-utils、
# xcompmgr。源码只读挂载在 /src，截图输出到 /out。
set -euo pipefail

SRC=${SRC:-/src/linux/x11}
OUT=${OUT:-/out}
WORK=/tmp/snowtale-verify
export HOME=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath GOFLAGS=-mod=mod CGO_ENABLED=0
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}

rm -rf "$WORK"; mkdir -p "$WORK" "$OUT"
# 上一次运行的截图留着会和这次的混在一起（同名文件被当成结果看），先清掉。
rm -f "$OUT"/*.png
cd "$SRC"

echo "== 1. 用容器自带的 Go 构建（版本：$(go version | awk '{print $3}')）"
unformatted=$(gofmt -l .) || { echo "gofmt 运行失败" >&2; exit 1; }
if [ -n "$unformatted" ]; then
	echo "这些文件没有用 gofmt 格式化：" >&2
	echo "$unformatted" | sed 's/^/   /' >&2
	exit 1
fi
go vet ./... || exit 1
go build -buildvcs=false -o "$WORK/snowtale" .
go build -buildvcs=false -o "$WORK/verify" ./scripts/verify
for arch in amd64 arm64; do
	GOOS=linux GOARCH=$arch go build -buildvcs=false -o "$WORK/snowtale-$arch" .
done
echo "交叉编译 linux/amd64 与 linux/arm64 成功（CGO_ENABLED=0）"
file "$WORK"/snowtale-* 2>/dev/null | sed 's/^/   /' || true
# 精简镜像里没有 file：改用 go version -m 和 ldd 说明目标平台与静态链接。
if ! command -v file >/dev/null 2>&1; then
	for arch in amd64 arm64; do
		echo "   snowtale-$arch: $(go version -m "$WORK/snowtale-$arch" | grep -E 'GOARCH=|CGO_ENABLED=' | sed 's/[[:space:]]\+/ /g' | tr '\n' ' ')$(ldd "$WORK/snowtale-$arch" 2>&1 | head -1)"
	done
fi

echo "== 2. 启动带两个屏幕的 Xvfb"
# -noreset：否则最后一个客户端退出时服务器会复位，根窗口背景会变回黑色。
Xvfb :99 -noreset -screen 0 1920x1080x24 -screen 1 1280x800x24 >"$WORK/xvfb.log" 2>&1 &
XVFB=$!
trap 'kill $XVFB 2>/dev/null || true' EXIT
sleep 2
export DISPLAY=:99

# 已知颜色的背景：屏幕 0 蓝色，屏幕 1 红色。
xsetroot -display :99.0 -solid '#2060a0'
xsetroot -display :99.1 -solid '#a04020'
import -display :99.0 -window root "$OUT/00-background-0.png"
import -display :99.1 -window root "$OUT/00-background-1.png"
"$WORK/verify" -a "$OUT/00-background-0.png" -b "$OUT/00-background-0.png" -bg 2060a0 -expect none -label "屏幕 0 背景就绪"
"$WORK/verify" -a "$OUT/00-background-1.png" -b "$OUT/00-background-1.png" -bg a04020 -expect none -label "屏幕 1 背景就绪"

echo "== 2b. live 测试（SNOWTALE_LIVE_X=:99 go test ./...）"
# 没有 SNOWTALE_LIVE_X 时，live_test.go 里的测试只会 t.Skip，"ok" 不代表真的跑过。
# 这里复用上面的 :99，并要求 live 测试一个都没被跳过。
SNOWTALE_LIVE_X=:99 go test -count=1 -v ./... >"$WORK/livetest.log" 2>&1 || { cat "$WORK/livetest.log"; exit 1; }
grep -E '^(ok|FAIL|\?)' "$WORK/livetest.log" | sed 's/^/   /' || true
grep -E '^--- (PASS|SKIP|FAIL): TestLive' "$WORK/livetest.log" | sed 's/^/   /' || true
if grep -q '^--- SKIP: TestLive' "$WORK/livetest.log"; then
	echo "live 测试被跳过了（SNOWTALE_LIVE_X 没生效）" >&2
	exit 1
fi
echo "live 测试已实际运行（没有 SKIP）"

# shot <screen> <name>：截取某个屏幕的根窗口。
shot() { import -display ":99.$1" -window root "$OUT/$2.png"; }

# overlay_info：打印覆盖窗口的深度与形状信息。
overlay_info() {
	for id in $(xwininfo -display :99.0 -root -tree | awk '/snowtale|SnowTale/{print $1}' | tr -d '"'); do
		echo "   窗口 $id：$(xwininfo -display :99.0 -id "$id" | awk -F': *' '/Depth|Width|Height|Override/{printf "%s=%s  ", $1, $2}')"
		# xwininfo -shape 的实际输出是 "Window shape extents: WxH+X+Y" / "No border shape
	# defined" 这类行；原来的模式匹配不到任何行，形状信息一直是空的。
	xwininfo -display :99.0 -id "$id" -shape 2>&1 | awk '/[Ss]hape/{print "   " $0}'
	done
}

start_app() {
	# 每次启动都把配置文件复位，上一段改过的雪量和显示器不会带进来。
	printf '{"intensity": 340, "displays": ["all"]}\n' >"$WORK/config.json"
	"$WORK/snowtale" --idle 0 --no-save --config "$WORK/config.json" "$@" >"$WORK/app.log" 2>&1 &
	APP=$!
	sleep 5
}

# reload <intensity> <display>…：改配置文件并发 SIGHUP，应用据此重读配置。
reload() {
	local list="" d
	for d in "${@:2}"; do
		list="$list\"$d\","
	done
	printf '{"intensity": %s, "displays": [%s]}\n' "$1" "${list%,}" >"$WORK/config.json"
	kill -HUP "$APP"
}

# picture_checks <shot prefix>：画面正确性，XShape 和 ARGB 各跑一遍（应用在运行中）。
#  1. 稳定运行时连拍 10 张，每一张都要有雪花：雪花所在的区域每一帧都整块重画，截图
#     正好撞在重画中间也不该是空白的（撞上过: 窗口背景被 X server 当成“露出”重画了一遍，
#     一帧里有几毫秒整屏没有雪，机器一卡就是几秒）。
#  2. 三连拍里没有停在原处的雪花：X11 版没有会留在屏幕上的东西，三张图里位置和颜色
#     都没变的雪花像素只可能是上一帧的残留。
#  3. 雪量 blizzard（950）→ light（140）：SIGHUP 之后雪量不到参考图的一半。多出来的雪花
#     要落出屏幕才消失，所以最多等一分钟。
#  4. 配置文件的 displays + SIGHUP 选显示器：只选屏幕 1、只选屏幕 0、再全部。
picture_checks() {
	local p=$1 i k failed=0
	for k in 1 2 3 4 5 6 7 8 9 10; do
		shot 0 "$p-run-$k"
	done
	for k in 1 2 3 4 5 6 7 8 9 10; do
		"$WORK/verify" -a "$OUT/$p-run-$k.png" -bg 2060a0 -expect snow -label "稳定运行时连拍第 $k 张" || failed=$((failed + 1))
	done
	if [ "$failed" -gt 0 ]; then
		echo "   连拍 10 张里有 $failed 张没有雪花"
		return 1
	fi
	echo "   稳定运行时连拍 10 张，都有雪花"
	shot 0 "$p-still-a"
	sleep 1.5
	shot 0 "$p-still-b"
	sleep 1.5
	shot 0 "$p-still-c"
	"$WORK/verify" -a "$OUT/$p-still-a.png" -b "$OUT/$p-still-b.png" -c "$OUT/$p-still-c.png" -bg 2060a0 -expect snow -label "屏幕 0 三连拍没有停在原处的雪花"
	reload 950 all
	sleep 10
	shot 0 "$p-blizzard-a"
	sleep 1.5
	shot 0 "$p-blizzard-b"
	"$WORK/verify" -a "$OUT/$p-blizzard-a.png" -b "$OUT/$p-blizzard-b.png" -bg 2060a0 -expect snow -label "雪量 blizzard（950）"
	reload 140 all
	for i in 1 2 3 4 5 6 7 8 9 10 11 12; do
		sleep 5
		shot 0 "$p-light-a"
		sleep 1.5
		shot 0 "$p-light-b"
		if "$WORK/verify" -a "$OUT/$p-light-a.png" -b "$OUT/$p-light-b.png" -bg 2060a0 -expect snow -ref "$OUT/$p-blizzard-a.png" -max-pct 50 -label "雪量 light（140）不到 blizzard 的一半"; then
			echo "   SIGHUP 之后约 $((i * 5)) 秒雪量降下来"
			break
		fi
		if [ "$i" -eq 12 ]; then
			return 1
		fi
		echo "   多出来的雪花还没落完，5 秒后再看"
	done
	reload 340 1
	sleep 4
	shot 0 "$p-cfg-1-0"
	shot 1 "$p-cfg-1-1a"
	sleep 1.5
	shot 1 "$p-cfg-1-1b"
	"$WORK/verify" -a "$OUT/$p-cfg-1-0.png" -bg 2060a0 -expect none -label "配置文件只选屏幕 1：屏幕 0 没有雪花"
	"$WORK/verify" -a "$OUT/$p-cfg-1-1a.png" -b "$OUT/$p-cfg-1-1b.png" -bg a04020 -expect snow -label "配置文件只选屏幕 1：屏幕 1 有雪花"
	reload 340 0
	sleep 4
	shot 0 "$p-cfg-0-0a"
	sleep 1.5
	shot 0 "$p-cfg-0-0b"
	shot 1 "$p-cfg-0-1"
	"$WORK/verify" -a "$OUT/$p-cfg-0-0a.png" -b "$OUT/$p-cfg-0-0b.png" -bg 2060a0 -expect snow -label "配置文件只选屏幕 0：屏幕 0 有雪花"
	"$WORK/verify" -a "$OUT/$p-cfg-0-1.png" -bg a04020 -expect none -label "配置文件只选屏幕 0：屏幕 1 没有雪花"
	reload 340 all
	sleep 4
	shot 0 "$p-cfg-all-0a"
	shot 1 "$p-cfg-all-1a"
	sleep 1.5
	shot 0 "$p-cfg-all-0b"
	shot 1 "$p-cfg-all-1b"
	"$WORK/verify" -a "$OUT/$p-cfg-all-0a.png" -b "$OUT/$p-cfg-all-0b.png" -bg 2060a0 -expect snow -label "配置文件选全部显示器：屏幕 0 有雪花"
	"$WORK/verify" -a "$OUT/$p-cfg-all-1a.png" -b "$OUT/$p-cfg-all-1b.png" -bg a04020 -expect snow -label "配置文件选全部显示器：屏幕 1 有雪花"
}

# check_snow <screen> <prefix> <bg> <label>：ARGB 模式依赖合成器（这里是 Xvfb 里的
# xcompmgr），所以多给几次机会：最多重试 5 次，并把重试次数打印出来。
check_snow() {
	for i in 1 2 3 4 5; do
		shot "$1" "$2-a"; sleep 1.5; shot "$1" "$2-b"
		if "$WORK/verify" -a "$OUT/$2-a.png" -b "$OUT/$2-b.png" -bg "$3" -expect snow -label "$4"; then
			if [ "$i" -gt 1 ]; then
				echo "   （第 $i 次截图才通过）"
			fi
			return 0
		fi
		echo "   第 $i 次截图未通过，2 秒后重试"
		sleep 2
	done
	return 1
}

echo "== 3a. 没有合成器：XShape 轮廓模式，所有显示器"
start_app --transparency shape
cat "$WORK/app.log" | sed 's/^/   /'
overlay_info
shot 0 10-shape-all-0a; shot 1 10-shape-all-1a
sleep 1.5
shot 0 10-shape-all-0b; shot 1 10-shape-all-1b
"$WORK/verify" -a "$OUT/10-shape-all-0a.png" -b "$OUT/10-shape-all-0b.png" -bg 2060a0 -expect snow -label "屏幕 0（XShape，全部显示器）"
"$WORK/verify" -a "$OUT/10-shape-all-1a.png" -b "$OUT/10-shape-all-1b.png" -bg a04020 -expect snow -label "屏幕 1（XShape，全部显示器）"
echo "   CPU 占用（运行 10 秒后）："
sleep 5
ps -o pid,pcpu,rss,comm -C snowtale -C Xvfb | sed 's/^/   /'

echo "== 3b. 画面正确性（XShape）"
picture_checks 14-shape

echo "== 3c. SIGUSR1 暂停 / 继续"
kill -USR1 $APP; sleep 1.5
shot 0 11-shape-paused-0
"$WORK/verify" -a "$OUT/11-shape-paused-0.png" -b "$OUT/00-background-0.png" -bg 2060a0 -expect none -label "SIGUSR1 暂停后屏幕 0 没有雪花"
kill -USR1 $APP; sleep 3
shot 0 12-shape-resumed-0a; sleep 1.5; shot 0 12-shape-resumed-0b
"$WORK/verify" -a "$OUT/12-shape-resumed-0a.png" -b "$OUT/12-shape-resumed-0b.png" -bg 2060a0 -expect snow -label "再次 SIGUSR1 后雪花恢复"
kill -TERM $APP; wait $APP 2>/dev/null || true
sleep 1
shot 0 13-shape-exited-0
"$WORK/verify" -a "$OUT/13-shape-exited-0.png" -b "$OUT/00-background-0.png" -bg 2060a0 -expect none -label "SIGTERM 退出后屏幕 0 干净"

echo "== 3d. 只选择显示器 0（--displays 0）"
start_app --transparency shape --displays 0
shot 0 20-shape-one-0a; shot 1 20-shape-one-1a
sleep 1.5
shot 0 20-shape-one-0b; shot 1 20-shape-one-1b
"$WORK/verify" -a "$OUT/20-shape-one-0a.png" -b "$OUT/20-shape-one-0b.png" -bg 2060a0 -expect snow -label "屏幕 0（--displays 0）"
"$WORK/verify" -a "$OUT/20-shape-one-1a.png" -b "$OUT/20-shape-one-1b.png" -bg a04020 -expect none -label "屏幕 1 应该没有雪花"
kill -TERM $APP; wait $APP 2>/dev/null || true
sleep 1

echo "== 4. 有合成器（xcompmgr）：32 位 ARGB 透明窗口"
# xcompmgr does not paint the root background itself, so a real full-screen
# background window is placed under the overlay on each screen. Everything
# that shows this colour is seen *through* the transparent overlay window.
# xcompmgr manages a single screen, so run one instance per screen; it must
# be started first, because it only paints windows it saw being mapped or
# damaged. (The helper keeps running: the window dies with its connection.)
xcompmgr -d :99 >"$WORK/xcompmgr.log" 2>&1 &
xcompmgr -d :99.1 >>"$WORK/xcompmgr.log" 2>&1 &
DISPLAY=:99 "$WORK/verify" -bgwin 2060a0 &
ROOTBG0=$!
DISPLAY=:99.1 "$WORK/verify" -bgwin a04020 &
ROOTBG1=$!
# trap 里的每条命令都要 || true：set -e 在 trap 里同样生效，pkill 找不到进程返回 1
# 会让 trap 中止并把脚本的退出码变成 1（全部检查通过时也是如此）。
trap 'pkill -x xcompmgr 2>/dev/null || true; kill $ROOTBG0 $ROOTBG1 2>/dev/null || true; kill $XVFB 2>/dev/null || true' EXIT
sleep 3
shot 0 31-argb-bg-0; shot 1 31-argb-bg-1
"$WORK/verify" -a "$OUT/31-argb-bg-0.png" -b "$OUT/31-argb-bg-0.png" -bg 2060a0 -expect none -label "合成器下屏幕 0 的背景就绪"
"$WORK/verify" -a "$OUT/31-argb-bg-1.png" -b "$OUT/31-argb-bg-1.png" -bg a04020 -expect none -label "合成器下屏幕 1 的背景就绪"
start_app
cat "$WORK/app.log" | sed 's/^/   /'
overlay_info
check_snow 0 30-argb-all-0 2060a0 "屏幕 0（ARGB + xcompmgr）"
check_snow 1 30-argb-all-1 a04020 "屏幕 1（ARGB + xcompmgr）"
echo "   CPU 占用（运行 10 秒后）："
sleep 5
ps -o pid,pcpu,rss,comm -C snowtale -C Xvfb -C xcompmgr | sed 's/^/   /'

echo "== 4b. 画面正确性（ARGB + xcompmgr）"
picture_checks 32-argb
kill -TERM $APP; wait $APP 2>/dev/null || true
pkill -x xcompmgr; kill $ROOTBG0 $ROOTBG1 2>/dev/null; sleep 1

echo "== 5. amd64 二进制在 qemu-user-static 下冒烟测试（如果可用）"
if [ -x /usr/bin/qemu-x86_64-static ]; then
	/usr/bin/qemu-x86_64-static "$WORK/snowtale-amd64" --list-displays | sed 's/^/   /'
else
	echo "   未安装 qemu-user-static，跳过"
fi

echo
echo "截图保存在 $OUT："
ls -1 "$OUT" | sed 's/^/   /'
