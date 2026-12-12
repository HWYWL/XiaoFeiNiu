#!/usr/bin/env bash
# scripts/regression/go_test.sh —— 跑 Go 单测 + vet（跨平台）
#
# 这个项目只有 Linux 一种目标：src/ 里用了 syscall.Statfs / ETH_P_ALL / os.Geteuid 等
# 只存在于 GOOS=linux 的符号，所以：
#   · 在 Linux/macOS 上直接 go test ./...
#   · 在 Windows 上交叉编译出 linux 测试二进制，再交给 WSL 执行
#     （没装 WSL 就以 2 退出 = 跳过，不假装通过）
#
# 用法：bash scripts/regression/go_test.sh
# 退出码：0 全绿；1 有失败；2 环境不满足（跳过）

set -u
HERE="$(cd "$(dirname "$0")" && pwd)"
SRC="$(cd "$HERE/../../src" && pwd)"
cd "$SRC" || exit 2

if ! command -v go >/dev/null 2>&1; then
  echo "跳过：没装 go（src/go.mod 要求 go 1.23+）"
  exit 2
fi

echo "== go vet ./...（GOOS=linux，项目的唯一目标平台）"
if ! GOOS=linux GOARCH=amd64 go vet ./... 2>&1; then
  echo "FAIL: go vet 未通过"
  exit 1
fi
echo "   vet ok"

echo "== gofmt 检查测试文件"
bad=$(gofmt -l ./*_test.go 2>/dev/null)
if [ -n "$bad" ]; then
  echo "FAIL: 这些测试文件没格式化："
  echo "$bad"
  exit 1
fi
echo "   gofmt ok"

GOOS_NATIVE="$(go env GOOS)"
BIN="$SRC/.goreg-test.bin"
rm -f "$BIN"
trap 'rm -f "$BIN"' EXIT

case "$GOOS_NATIVE" in
  linux|darwin)
    echo "== go test ./..."
    if go test ./... 2>&1; then
      echo "PASS: go test 全绿"
      exit 0
    fi
    echo "FAIL: go test 未通过"
    exit 1
    ;;
  *)
    echo "== 交叉编译 linux 测试二进制（GOOS=linux GOARCH=amd64）"
    if ! GOOS=linux GOARCH=amd64 go test -c -o "$BIN" . 2>&1; then
      echo "FAIL: 测试编译不过"
      exit 1
    fi
    if ! command -v wsl.exe >/dev/null 2>&1 && ! command -v wsl >/dev/null 2>&1; then
      echo "跳过：Windows 上只能交叉编译，但没有 WSL 可以执行 linux 测试二进制。"
      echo "      请在有 WSL 的机器上跑，或在 Linux 容器里跑 go test ./..."
      exit 2
    fi
    # wsl.exe 输出是 UTF-16LE：先剥掉 NUL 与 CR
    DISTRO="${WSL_DISTRO:-$(wsl.exe -l -q 2>/dev/null | tr -d '\000\r' | head -1 | sed 's/[[:space:]]*$//')}"
    if [ -z "${DISTRO:-}" ]; then
      echo "跳过：wsl -l -q 没有可用发行版"
      exit 2
    fi
    # Windows 路径 -> WSL 路径（/mnt/e/...）
    if ! WPATH="$(wsl.exe -d "$DISTRO" wslpath -a "$SRC" 2>/dev/null | tr -d '\r')"; then
      echo "跳过：wslpath 转换失败（$SRC）"
      exit 2
    fi
    echo "== 在 WSL($DISTRO) 里执行：$WPATH"
    if wsl.exe -d "$DISTRO" bash -lc "cd '$WPATH' && ./.goreg-test.bin" 2>&1; then
      echo "PASS: go test 全绿"
      exit 0
    fi
    echo "FAIL: go test 未通过"
    exit 1
    ;;
esac
