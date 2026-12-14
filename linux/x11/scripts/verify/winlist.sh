#!/usr/bin/env bash
# 窗口清单（winlist）验证：在容器内的双屏 Xvfb 上跑（由 ../verify-in-docker.sh
# 用 RUN=winlist 调用）。Xvfb 不带窗口管理器，正是 winlist 的兜底路径。
set -euo pipefail

SRC=${SRC:-/src/linux/x11}
OUT=${OUT:-/out}
WORK=/tmp/snowtale-winlist
export HOME=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath GOFLAGS=-mod=mod CGO_ENABLED=0
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}

rm -rf "$WORK"; mkdir -p "$WORK"
cd "$SRC"

echo "== 1. gofmt / vet / 构建 / 单元测试"
unformatted=$(gofmt -l internal/winlist internal/x11 internal/app/app.go internal/app/overlay.go internal/app/windows_test.go scripts/verify) || { echo "gofmt 运行失败" >&2; exit 1; }
if [ -n "$unformatted" ]; then
	echo "这些文件没有用 gofmt 格式化：" >&2
	echo "$unformatted" | sed 's/^/   /' >&2
	exit 1
fi
echo "   gofmt 干净"
go vet ./internal/winlist/ ./internal/x11/ ./scripts/verify/ || exit 1
echo "   go vet（winlist/x11/verify）干净"
go test ./internal/winlist/ ./internal/app/ ./internal/x11/ | sed 's/^/   /'
go build -buildvcs=false -o "$WORK/verify" ./scripts/verify
go build -buildvcs=false -o "$WORK/snowtale" .

echo "== 2. 启动双屏 Xvfb"
Xvfb :99 -noreset -screen 0 1920x1080x24 -screen 1 1280x800x24 >"$WORK/xvfb.log" 2>&1 &
XVFB=$!
APP=
trap 'kill $XVFB 2>/dev/null || true; [ -z "$APP" ] || kill $APP 2>/dev/null || true' EXIT
sleep 2
export DISPLAY=:99

echo "== 3. live 单元测试（自建窗口的清单，SNOWTALE_LIVE_X=:99）"
SNOWTALE_LIVE_X=:99 go test -count=1 -run TestLivePoll -v ./internal/winlist/ 2>&1 | grep -E '^(=== RUN|--- |ok|FAIL|PASS)' | sed 's/^/   /'

echo "== 4. winlist 自检探针（几何、过滤、全屏、叠放顺序）"
"$WORK/verify" winlist -display :99 -screen 0 -setup | tee "$WORK/winlist-selfcheck.txt" | sed 's/^/   /'
cp "$WORK/winlist-selfcheck.txt" "$OUT/" 2>/dev/null || true

echo "== 5. 外部窗口对照：xeyes 的 xwininfo 几何 vs 清单"
xeyes -display :99.0 -geometry 200x120+700+400 >"$WORK/xeyes.log" 2>&1 &
XEYES=$!
xeyes -display :99.1 -geometry 100x80+300+200 >>"$WORK/xeyes.log" 2>&1 &
sleep 2

# xwininfo 的绝对坐标就是清单应当报告的坐标（Xvfb 没有窗口管理器，没有装饰）。
echo "   xwininfo（屏幕 0 的 xeyes）："
xwininfo -display :99.0 -root -tree | awk '/xeyes/{print $1}' | tr -d '"' | while read -r id; do
	xwininfo -display :99.0 -id "$id" | awk -F': +' '/Absolute upper-left X|Absolute upper-left Y|Width|Height/{printf "   %s: %s\n", $1, $2}'
done
echo "   清单里的 xeyes 几何："
"$WORK/verify" winlist -display :99 -screen 0 | tee "$WORK/winlist-inv0.txt" | sed 's/^/   /'
"$WORK/verify" winlist -display :99 -screen 1 | tee "$WORK/winlist-inv1.txt" | sed 's/^/   /'

# 对照：屏幕 0 上应当有一个外框（含 1px 边框）左上角 (700,400)、大小 202x122 的
# 窗口；屏幕 1 上一个 (300,200) 102x82 的。
if grep -qE '700,400  +202x122' "$WORK/winlist-inv0.txt"; then
	echo "   [通过] 屏幕 0 的 xeyes 几何与 xwininfo 一致（700,400 202x122，含 1px 边框）"
else
	echo "   [失败] 屏幕 0 的清单里没有 700,400 202x122 的窗口" >&2
	exit 1
fi
if grep -qE '300,200  +102x82' "$WORK/winlist-inv1.txt"; then
	echo "   [通过] 屏幕 1 的 xeyes 几何正确（300,200 102x82）"
else
	echo "   [失败] 屏幕 1 的清单里没有 300,200 102x82 的窗口" >&2
	exit 1
fi
cp "$WORK/winlist-inv0.txt" "$WORK/winlist-inv1.txt" "$OUT/" 2>/dev/null || true

echo "== 6. 运行中的 snowtale 也会轮询窗口清单"
printf '{"intensity": 200, "displays": ["all"]}\n' >"$WORK/config.json"
"$WORK/snowtale" --idle 0 --no-save --verbose --config "$WORK/config.json" >"$WORK/app.log" 2>&1 &
APP=$!
sleep 6
sed 's/^/   /' "$WORK/app.log" | head -20
if grep -q '窗口列表失败' "$WORK/app.log"; then
	echo "   [失败] 应用在轮询窗口清单时报错" >&2
	exit 1
fi
echo "   [通过] 应用轮询窗口清单没有报错"
kill -TERM $APP 2>/dev/null || true
wait $APP 2>/dev/null || true
APP=

import -display :99.0 -window root "$OUT/winlist-screen0.png"
import -display :99.1 -window root "$OUT/winlist-screen1.png"
echo
echo "验证通过。截图与清单输出保存在 $OUT"
