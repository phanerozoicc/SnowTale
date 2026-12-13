#!/usr/bin/env bash
# 在容器里用 gofmt 整理格式并做静态检查，给没有安装 Go 的机器用：
#
#   RW=1 RUN=fmt scripts/verify-in-docker.sh
#
# 仓库要以可写方式挂载（RW=1），gofmt 会直接改写没有格式化的文件。
set -uo pipefail

SRC=${SRC:-/src/linux/x11}
export HOME=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath GOFLAGS=-mod=mod CGO_ENABLED=0
cd "$SRC" || exit 1

changed=$(gofmt -l .) || { echo "gofmt 运行失败" >&2; exit 1; }
if [ -n "$changed" ]; then
	echo "整理格式："
	echo "$changed" | sed 's/^/   /'
	gofmt -w .
else
	echo "格式都符合 gofmt"
fi
go vet ./... || exit 1
go build -buildvcs=false -o /tmp/snowtale . || exit 1
go build -buildvcs=false -o /tmp/verify ./scripts/verify || exit 1
echo "gofmt、go vet、构建都通过"
