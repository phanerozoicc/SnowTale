#!/usr/bin/env bash
# 在 Ubuntu 22.04 容器里构建并验证 SnowTale X11 版。
#
# 用法：scripts/verify-in-docker.sh [选项]
#   IMAGE_BUILD=build   用 docker build 构建 ubuntu:22.04 验证镜像（默认）
#   IMAGE_BUILD=commit  用 docker run + apt + docker commit 构建（无法使用
#                       docker build 的环境）
#   IMAGE_BUILD=skip    镜像已经存在，直接使用
#   IMAGE=...           镜像名（默认 snowtale-x11-verify:22.04）
#   OUT=...             截图输出目录（默认 /tmp/snowtale-verify/x11）
#   CPUS=...            验证容器的 CPU 上限（默认 2），验证不占满整台机器
#   RUN=...             在容器里运行的脚本（默认 run.sh；contention.sh 是 CPU 争用实验，
#                       另外接受 MODE=argb|shape、BASELINE、CONTEND、RECOVER）
#   RW=1                以可写方式挂载仓库，配合 RUN=fmt 用容器里的 gofmt 整理 Go 代码格式
#   CACHE=...           存放 Go 构建缓存的数据卷（默认 snowtale-x11-gocache，约 200 MB），
#                       免得每次都重新编译标准库；CACHE=none 不用缓存
#
# 容器默认以只读方式挂载仓库，不会在仓库里留下任何文件。
set -euo pipefail

case "${1:-}" in
-h | --help)
	sed -n '2,/^set -e/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'
	exit 0
	;;
"") ;;
*)
	echo "用法：scripts/verify-in-docker.sh（选项用环境变量给出，见 --help）" >&2
	exit 2
	;;
esac

cd "$(dirname "$0")/.."
IMAGE=${IMAGE:-snowtale-x11-verify:22.04}
IMAGE_BUILD=${IMAGE_BUILD:-build}
OUT=${OUT:-/tmp/snowtale-verify/x11}
CPUS=${CPUS:-2}
RUN=${RUN:-run.sh}
CACHE=${CACHE:-snowtale-x11-gocache}
case "$RUN" in
*.sh) ;;
*) RUN="$RUN.sh" ;;
esac
PACKAGES="golang-go xvfb x11-xserver-utils x11-utils x11-apps xterm imagemagick xcompmgr xdotool file qemu-user-static ca-certificates"

case "$IMAGE_BUILD" in
build)
	docker build -t "$IMAGE" - <<EOF
FROM ubuntu:22.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends $PACKAGES \
	&& rm -rf /var/lib/apt/lists/*
EOF
	;;
commit)
	NAME=snowtale-x11-imgbuild-$$
	docker rm -f "$NAME" >/dev/null 2>&1 || true
	docker run --name "$NAME" ubuntu:22.04 bash -c "
		apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends $PACKAGES \
		&& rm -rf /var/lib/apt/lists/*"
	docker commit "$NAME" "$IMAGE" >/dev/null
	docker rm -f "$NAME" >/dev/null
	;;
skip) ;;
*)
	echo "IMAGE_BUILD 必须是 build、commit 或 skip" >&2
	exit 2
	;;
esac

mkdir -p "$OUT"
CACHEVOL=()
if [ "${CACHE:-}" != none ]; then
	CACHEVOL=(-v "${CACHE:-snowtale-x11-gocache}:/tmp/gocache")
fi
RO=ro
if [ "${RW:-0}" = 1 ]; then
	RO=rw
fi
docker run --rm --name "snowtale-x11-${RUN%.sh}" --cpus "$CPUS" \
	-v "$PWD/../..:/src:$RO" -v "$OUT:/out" \
	${CACHEVOL[@]+"${CACHEVOL[@]}"} \
	-e OUT=/out -e SRC=/src/linux/x11 -e MODE -e BASELINE -e CONTEND -e RECOVER \
	"$IMAGE" bash "/src/linux/x11/scripts/verify/$RUN"
