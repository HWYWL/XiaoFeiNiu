#!/bin/bash
# 打 fnOS 应用包：编译后端 -> 组装 payload -> fnpack build
#   ./scripts/build.sh              # 默认 arm64（飞牛设备常见架构）
#   ARCH=amd64 ./scripts/build.sh   # x86_64 设备
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

ARCH="${ARCH:-arm64}"
VERSION=$(grep -E '^version' manifest | head -1 | cut -d= -f2 | tr -d ' ')
BUILD=$(date '+%Y%m%d-%H%M')
FNPACK="${FNPACK:-fnpack}"

echo "==> 编译后端 (linux/$ARCH) v${VERSION} build ${BUILD}"
mkdir -p app/bin
cd src
CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" \
  go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.buildNum=${BUILD}" \
  -o "$ROOT/app/bin/xiaofeiniu" .
cd "$ROOT"

echo "==> 检查 payload"
chmod +x app/bin/xiaofeiniu
ls -lh app/bin/xiaofeiniu

echo "==> 打包"
if [ -x "$FNPACK" ] || command -v "$FNPACK" >/dev/null 2>&1; then
  "$FNPACK" build --nosign -d "$ROOT" || "$FNPACK" build -d "$ROOT"
  ls -lh ./*.fpk 2>/dev/null || true
else
  echo "找不到 fnpack，跳过打包（安装 fnpack 后用 FNPACK=/path/to/fnpack 重试）"
fi
