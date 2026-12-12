#!/usr/bin/env bash
# scripts/regression/run_all.sh —— 一键跑完全部验收（CDP + Go 单测）
#
# 设计：
#   · 每个 node 脚本自己起/关 headless Edge，所以这里只管 fixture 进程
#   · 退出码语义：0 = 全过；1 = 有断言失败；3 = 有步骤被跳过（缺依赖/缺浏览器），
#     跳过一定打印原因，绝不「静默通过」
#
# 用法：
#   bash scripts/regression/run_all.sh
#   EDGE_PATH="/c/Program Files/.../msedge.exe" bash scripts/regression/run_all.sh
#   SKIP_GO=1 bash scripts/regression/run_all.sh          # 只跑浏览器那几项
#   FIXTURE_PORT=8910 RETRY_PORT=8911 bash scripts/regression/run_all.sh
#
# 端口默认 8900 / 8904（8899、8897、8898 被别的验收占着；8901/8902 也常被占，别用）

set -u
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/../.." && pwd)"
OUT="${OUT_DIR:-$HERE/.out}"
FIXTURE_PORT="${FIXTURE_PORT:-8900}"
RETRY_PORT="${RETRY_PORT:-8904}"
EDGE_PATH="${EDGE_PATH:-C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe}"
export EDGE_PATH OUT_DIR="$OUT"

mkdir -p "$OUT"
FIXTURE_PIDS=""
PASS=0
FAIL=0
SKIP=0
FAILED_NAMES=""
SKIPPED_NAMES=""

cleanup() {
  for pid in $FIXTURE_PIDS; do
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  done
}
trap cleanup EXIT INT TERM

# python 在 Windows 上可能只有 python.exe
PY=""
for c in python3 python; do
  if command -v "$c" >/dev/null 2>&1; then PY="$c"; break; fi
done
NODE="$(command -v node 2>/dev/null || true)"

port_busy() { # $1 = 端口；0 表示已被占用
  "$PY" - "$1" <<'PYEOF'
import socket, sys
s = socket.socket(); s.settimeout(0.4)
sys.exit(0 if s.connect_ex(("127.0.0.1", int(sys.argv[1]))) == 0 else 1)
PYEOF
}

wait_port() { # $1 = 端口
  for _ in $(seq 1 60); do
    port_busy "$1" && return 0
    sleep 0.2
  done
  return 1
}

record() { # $1 = 名称，$2 = 退出码，$3 = 日志
  case "$2" in
    0) PASS=$((PASS + 1)); echo "  → PASS" ;;
    2) SKIP=$((SKIP + 1)); SKIPPED_NAMES="$SKIPPED_NAMES $1"; echo "  → SKIP（环境不满足，见上）" ;;
    *) FAIL=$((FAIL + 1)); FAILED_NAMES="$FAILED_NAMES $1"; echo "  → FAIL" ;;
  esac
  echo "     日志：$3"
}

echo "================ 依赖检查 ================"
if [ -z "$NODE" ]; then
  echo "node：缺失 → 三个 CDP 脚本都会跳过"
else
  echo "node：$($NODE --version 2>&1)"
fi
if [ -z "$PY" ]; then
  echo "python：缺失 → fixture 起不来，CDP 脚本跳过"
else
  echo "python：$($PY --version 2>&1)"
fi
if [ -f "$EDGE_PATH" ] || command -v "$(basename "$EDGE_PATH")" >/dev/null 2>&1; then
  echo "浏览器：$EDGE_PATH"
else
  echo "浏览器：找不到 $EDGE_PATH → CDP 脚本跳过（用 EDGE_PATH 指一个 Edge/Chrome）"
fi

# ---------------- fixture ----------------
FIXTURE_OK=0
RETRY_FIXTURE_OK=0
if [ -n "$PY" ]; then
  if port_busy "$FIXTURE_PORT"; then
    echo "!\ 端口 $FIXTURE_PORT 已被占用，不猜它是谁，跳过依赖它的步骤（换 FIXTURE_PORT 再跑）"
  else
    FIXTURE_LOG="$OUT/fixture-$FIXTURE_PORT.log"
    QUIET=1 FIXTURE_PORT="$FIXTURE_PORT" "$PY" "$HERE/serve_fixture.py" "$FIXTURE_PORT" >"$FIXTURE_LOG" 2>&1 &
    FIXTURE_PIDS="$FIXTURE_PIDS $!"
    if wait_port "$FIXTURE_PORT"; then FIXTURE_OK=1; echo "fixture 就绪：http://127.0.0.1:$FIXTURE_PORT（$FIXTURE_LOG）"
    else echo "!\ fixture 没起来，见 $FIXTURE_LOG"; fi
  fi

  if port_busy "$RETRY_PORT"; then
    echo "!\ 端口 $RETRY_PORT 已被占用，跳过重试验收（换 RETRY_PORT 再跑）"
  else
    RETRY_LOG="$OUT/fixture-$RETRY_PORT.log"
    # WAN_V4_AFTER=1：首屏没公网 IP，3 秒后补到 —— 重试路径的真实时序
    QUIET=1 WAN_V4_AFTER=1 FIXTURE_PORT="$RETRY_PORT" "$PY" "$HERE/serve_fixture.py" "$RETRY_PORT" >"$RETRY_LOG" 2>&1 &
    FIXTURE_PIDS="$FIXTURE_PIDS $!"
    if wait_port "$RETRY_PORT"; then RETRY_FIXTURE_OK=1; echo "重试 fixture 就绪：http://127.0.0.1:$RETRY_PORT（WAN_V4_AFTER=1）"
    else echo "!\ 重试 fixture 没起来，见 $RETRY_LOG"; fi
  fi
fi

echo
echo "================ 1) 布局 / 几何 ================"
if [ -n "$NODE" ] && [ "$FIXTURE_OK" = 1 ]; then
  LOG="$OUT/viewport.log"
  "$NODE" "$HERE/viewport.mjs" --url="http://127.0.0.1:$FIXTURE_PORT/#/remote" --shot --json 2>&1 | tee "$LOG"
  record "viewport" "${PIPESTATUS[0]}" "$LOG"
else
  echo "  跳过：$( [ -z "$NODE" ] && echo '没有 node' || echo "fixture 端口 $FIXTURE_PORT 不可用" )"
  SKIP=$((SKIP + 1)); SKIPPED_NAMES="$SKIPPED_NAMES viewport"
fi

echo
echo "================ 2) #rmBody 逐字节 ================"
if [ -n "$NODE" ] && [ "$FIXTURE_OK" = 1 ]; then
  LOG="$OUT/paint_identity.log"
  "$NODE" "$HERE/paint_identity.mjs" --url="http://127.0.0.1:$FIXTURE_PORT/#/remote" --runs=2 2>&1 | tee "$LOG"
  record "paint_identity" "${PIPESTATUS[0]}" "$LOG"
else
  echo "  跳过：$( [ -z "$NODE" ] && echo '没有 node' || echo "fixture 端口 $FIXTURE_PORT 不可用" )"
  SKIP=$((SKIP + 1)); SKIPPED_NAMES="$SKIPPED_NAMES paint_identity"
fi

echo
echo "================ 3) 3 秒重试行为 ================"
if [ -n "$NODE" ] && [ "$RETRY_FIXTURE_OK" = 1 ]; then
  LOG="$OUT/retry.log"
  "$NODE" "$HERE/retry.mjs" --url="http://127.0.0.1:$RETRY_PORT/#/remote" --mode=both --expect-retries=1 2>&1 | tee "$LOG"
  record "retry" "${PIPESTATUS[0]}" "$LOG"
else
  echo "  跳过：$( [ -z "$NODE" ] && echo '没有 node' || echo "重试 fixture 端口 $RETRY_PORT 不可用" )"
  SKIP=$((SKIP + 1)); SKIPPED_NAMES="$SKIPPED_NAMES retry"
fi

echo
echo "================ 4) Go 单测 + vet ================"
if [ "${SKIP_GO:-0}" = 1 ]; then
  echo "  SKIP_GO=1，跳过"
  SKIP=$((SKIP + 1)); SKIPPED_NAMES="$SKIPPED_NAMES go_test"
else
  LOG="$OUT/go_test.log"
  bash "$HERE/go_test.sh" 2>&1 | tee "$LOG"
  record "go_test" "${PIPESTATUS[0]}" "$LOG"
fi

echo
echo "================ 汇总 ================"
echo "通过 $PASS / 失败 $FAIL / 跳过 $SKIP"
[ -n "$FAILED_NAMES" ] && echo "失败：$FAILED_NAMES"
[ -n "$SKIPPED_NAMES" ] && echo "跳过：$SKIPPED_NAMES（跳过不等于通过）"
echo "日志与截图：$OUT"

if [ "$FAIL" -gt 0 ]; then exit 1; fi
if [ "$SKIP" -gt 0 ]; then exit 3; fi
exit 0
