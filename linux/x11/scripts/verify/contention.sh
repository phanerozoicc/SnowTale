#!/usr/bin/env bash
# 在容器里制造 CPU 争用，看雪花会不会从屏幕上消失（由 ../verify-in-docker.sh RUN=contention 调用）。
#
# 流程：基线 → 争用两档（忙循环分别是容器 CPU 配额的 2 倍和 8 倍）→ 撤掉负载。期间 verify
# probe 每 300 ms 分别读一次覆盖窗口自身和根窗口并数雪花像素；读到整幅空白就立刻补拍一次，
# 补拍仍空白才记作空白（只是 X server 一时忙不过来的不算）。
#
# 环境变量：MODE=argb（默认：xcompmgr + 32 位窗口）或 shape；BASELINE、CONTEND、RECOVER 是
# 各阶段的秒数（默认 60、120、60）。
#
# 只能在有 CPU 配额的容器里跑（../verify-in-docker.sh 会传 --cpus）：这里的忙循环是为了
# 抢 CPU，没有配额的话会拖垮整台机器。
set -uo pipefail

SRC=${SRC:-/src/linux/x11}
OUT=${OUT:-/out}
WORK=/tmp/snowtale-contention
MODE=${MODE:-argb}
BASELINE=${BASELINE:-60}
CONTEND=${CONTEND:-120}
RECOVER=${RECOVER:-60}
export HOME=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath GOFLAGS=-mod=mod CGO_ENABLED=0
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}

# cpu_quota：容器的 CPU 配额（向上取整）。没有配额时返回 0。
cpu_quota() {
	local q p
	if [ -r /sys/fs/cgroup/cpu.max ]; then
		read -r q p </sys/fs/cgroup/cpu.max
		if [ "$q" != max ]; then
			echo $(((q + p - 1) / p))
			return
		fi
	elif [ -r /sys/fs/cgroup/cpu/cpu.cfs_quota_us ] && [ -r /sys/fs/cgroup/cpu/cpu.cfs_period_us ]; then
		read -r q </sys/fs/cgroup/cpu/cpu.cfs_quota_us
		read -r p </sys/fs/cgroup/cpu/cpu.cfs_period_us
		if [ "$q" -gt 0 ]; then
			echo $(((q + p - 1) / p))
			return
		fi
	fi
	echo 0
}
QUOTA=$(cpu_quota)
if [ "$QUOTA" -eq 0 ]; then
	echo "这个容器没有 CPU 配额，忙循环会占满整台机器：不运行。请用 scripts/verify-in-docker.sh RUN=contention（它传 --cpus）。" >&2
	exit 2
fi

rm -rf "$WORK"
mkdir -p "$WORK" "$OUT"
cd "$SRC" || exit 1
go build -buildvcs=false -o "$WORK/snowtale" . || exit 1
go build -buildvcs=false -o "$WORK/verify" ./scripts/verify || exit 1

Xvfb :99 -noreset -screen 0 1920x1080x24 -screen 1 1280x800x24 >"$WORK/xvfb.log" 2>&1 &
XVFB=$!
APP=()
BG=()
BUSY=()
PROBE=()

# busy <n>：启动 n 个忙循环（每个占满一个核）。
busy() {
	local i
	for i in $(seq "$1"); do
		(while :; do :; done) &
		BUSY+=($!)
	done
}
unbusy() {
	# 不带参数的 wait 会等所有后台任务（Xvfb、应用……），数组为空时必须跳过。
	if [ ${#BUSY[@]} -gt 0 ]; then
		kill "${BUSY[@]}" 2>/dev/null
		wait "${BUSY[@]}" 2>/dev/null
		BUSY=()
	fi
}

trap 'unbusy; kill "${PROBE[@]}" "${BG[@]}" "${APP[@]}" 2>/dev/null; pkill -x xcompmgr 2>/dev/null; kill $XVFB 2>/dev/null' EXIT
sleep 2
export DISPLAY=:99
xsetroot -display :99.0 -solid '#2060a0'
xsetroot -display :99.1 -solid '#a04020'
if [ "$MODE" = argb ]; then
	# 与 run.sh 第 4 节相同：xcompmgr 不画根窗口背景，每块屏幕垫一个纯色窗口。
	xcompmgr -d :99 >"$WORK/xcompmgr.log" 2>&1 &
	xcompmgr -d :99.1 >>"$WORK/xcompmgr.log" 2>&1 &
	DISPLAY=:99 "$WORK/verify" -bgwin 2060a0 &
	BG+=($!)
	DISPLAY=:99.1 "$WORK/verify" -bgwin a04020 &
	BG+=($!)
	sleep 3
fi
if [ "$MODE" = shape ]; then
	"$WORK/snowtale" --idle 0 --no-save --verbose --transparency shape >"$WORK/app.log" 2>&1 &
else
	"$WORK/snowtale" --idle 0 --no-save --verbose >"$WORK/app.log" 2>&1 &
fi
APP+=($!)
sleep 5

# overlay <screen>：这块屏幕上覆盖窗口的 id。
overlay() { xwininfo -display ":99.$1" -root -tree | awk '/snowtale|SnowTale/{print $1}' | tr -d '"' | head -1; }
W0=$(overlay 0)
W1=$(overlay 1)
echo "== 设置：模式 $MODE，容器 CPU 配额 $QUOTA，覆盖窗口 屏幕 0 = $W0，屏幕 1 = $W1"
if [ -z "$W0" ] || [ -z "$W1" ]; then
	echo "没有找到覆盖窗口：" >&2
	cat "$WORK/app.log" >&2
	exit 1
fi

TOTAL=$((BASELINE + 2 * CONTEND + RECOVER + 30))
DISPLAY=:99 "$WORK/verify" probe -display :99.0 -window "$W0" -bg 2060a0 -seconds "$TOTAL" -out "$WORK/probe-0.csv" >"$WORK/probe-0.log" 2>&1 &
PROBE+=($!)
DISPLAY=:99 "$WORK/verify" probe -display :99.1 -window "$W1" -bg a04020 -seconds "$TOTAL" -out "$WORK/probe-1.csv" >"$WORK/probe-1.log" 2>&1 &
PROBE+=($!)
T0=$(date +%s)

echo "== 基线（${BASELINE} 秒）"
sleep "$BASELINE"
T1=$(( $(date +%s) - T0 ))
A=$((2 * QUOTA))
echo "== 争用 A（${CONTEND} 秒）：$A 个忙循环"
busy "$A"
sleep "$CONTEND"
unbusy
T2=$(( $(date +%s) - T0 ))
B=$((8 * QUOTA))
echo "== 争用 B（${CONTEND} 秒）：$B 个忙循环"
busy "$B"
sleep "$CONTEND"
unbusy
T3=$(( $(date +%s) - T0 ))
echo "== 恢复（${RECOVER} 秒）"
sleep "$RECOVER"
kill "${PROBE[@]}" 2>/dev/null
wait "${PROBE[@]}" 2>/dev/null

echo "== 结果（loadavg $(cut -d' ' -f1-3 /proc/loadavg)）"
for s in 0 1; do
	echo "屏幕 $s：$(sed -n 1p "$WORK/probe-$s.log")"
done

# blanks <csv>：按阶段统计两次读数都低于 minSnow 的采样。
blanks() {
	awk -F, -v t1="$T1" -v t2="$T2" -v t3="$T3" -v min=60 -v s="${1##*/}" '
		BEGIN { sub(/\.csv$/, "", s) }
		NR > 1 {
			t = $1 / 1000
			p = t < t1 ? "基线" : t < t2 ? "争用A" : t < t3 ? "争用B" : "恢复"
			n[p]++
			if ($3 >= 0 && $3 < min) { w[p]++; if ($4 >= 0 && $4 < min) { wk[p]++; WK++ } else if ($4 < 0) wf[p]++ }
			if ($6 >= 0 && $6 < min) { r[p]++; if ($7 >= 0 && $7 < min) { rk[p]++; RK++ } else if ($7 < 0) rf[p]++ }
			if ($8 > rt[p]) rt[p] = $8
			if ($3 > wx[p]) wx[p] = $3
			if ($6 > rx[p]) rx[p] = $6
		}
		END {
			split("基线 争用A 争用B 恢复", o, " ")
			for (i = 1; i <= 4; i++) {
				p = o[i]
				if (!n[p]) continue
				printf "   %-6s 采样 %3d：覆盖窗口空白 %3d（补拍仍空白 %3d，补拍失败 %d），根窗口空白 %3d（补拍仍空白 %3d，补拍失败 %d）；最多雪花像素 窗口 %d / 根窗口 %d；服务器往返最慢 %.0f ms\n", p, n[p], w[p], wk[p], wf[p], r[p], rk[p], rf[p], wx[p], rx[p], rt[p]
			}
			printf "   合计补拍仍空白：覆盖窗口 %d，根窗口 %d\n", WK, RK
			if (WK > 0) exit 1
		}' "$1"
}
STATUS=0
for s in 0 1; do
	echo "屏幕 $s："
	blanks "$WORK/probe-$s.csv" || STATUS=1
done
echo "== 应用日志（统计与异常）"
grep -E '统计|超时|放弃|机器比较忙|负载恢复|X 错误|不再' "$WORK/app.log" | tail -40 | sed 's/^/   /'
if [ -f "$WORK/xcompmgr.log" ]; then
	echo "xcompmgr 日志 $(wc -l <"$WORK/xcompmgr.log") 行"
fi
cp "$WORK"/probe-*.csv "$WORK"/app.log "$OUT"/ 2>/dev/null
if [ "$STATUS" -eq 0 ]; then
	echo "结论：没有出现补拍仍空白的覆盖窗口。"
else
	echo "结论：出现过补拍仍空白的覆盖窗口，见上面的阶段统计。"
fi
exit $STATUS
