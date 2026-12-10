#!/bin/bash
# 打 fnOS 应用包：编译后端（默认 arm64 + amd64 双架构）-> 组装 payload -> fnpack build
#   ./scripts/build.sh                    # 双架构，一个包装两套二进制
#   ARCH=arm64 ./scripts/build.sh         # 只编单架构（调试用）
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

ARCHS="${ARCH:-arm64 amd64}"
VERSION=$(grep -E '^version' manifest | head -1 | cut -d= -f2 | tr -d ' ')
BUILD=$(date '+%Y%m%d-%H%M')
FNPACK="${FNPACK:-fnpack}"

# 前端脚本都是普通 <script>，顶层同名函数会被后加载的静默覆盖（硬盘页就栽在这上面），
# 打包前先查一遍，撞了直接停
echo "==> 检查前端全局重名"
PY=$(command -v python3 || command -v python || true)
if [ -n "$PY" ]; then
  "$PY" scripts/check_globals.py
else
  echo "    没有 python，跳过（该检查只影响命名冲突的排查）"
fi

mkdir -p app/bin
for ARCH in $ARCHS; do
  echo "==> 编译后端 (linux/$ARCH) v${VERSION} build ${BUILD}"
  (
    cd src
    CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" \
      go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.buildNum=${BUILD}" \
      -o "$ROOT/app/bin/xiaofeiniu-${ARCH}" .
  )
  chmod +x "$ROOT/app/bin/xiaofeiniu-${ARCH}"
  ls -lh "$ROOT/app/bin/xiaofeiniu-${ARCH}"
done

echo "==> 打包"
# 清掉历史单架构产物，避免混进包里
rm -f app/bin/xiaofeiniu
ls -lh app/bin/
if [ -x "$FNPACK" ] || command -v "$FNPACK" >/dev/null 2>&1; then
  "$FNPACK" build --nosign -d "$ROOT" || "$FNPACK" build -d "$ROOT"
  # fnpack 固定按 appname 命名（com.yi.xiaofeiniu.fpk），交付前改成产品名
  if [ -f "$ROOT/com.yi.xiaofeiniu.fpk" ]; then
    mv -f "$ROOT/com.yi.xiaofeiniu.fpk" "$ROOT/XiaoFeiNiu.fpk"
  fi
  ls -lh "$ROOT"/*.fpk 2>/dev/null || true
else
  echo "找不到 fnpack，跳过打包（安装 fnpack 后用 FNPACK=/path/to/fnpack 重试）"
fi
