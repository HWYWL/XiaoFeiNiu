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

# 生命周期脚本必须是 LF：Windows 上编辑过一遍就会变成 CRLF，
# 飞牛那边 bash 会报 "$'\r': command not found"，表现为「应用启动失败 code 10500」、
# 安装时则是 code 10237，两个错误码都看不出是换行符的问题。
echo "==> 统一生命周期脚本换行符"
for f in cmd/* manifest; do
  [ -f "$f" ] || continue
  if grep -q $'\r' "$f" 2>/dev/null; then
    sed -i 's/\r$//' "$f"
    echo "    $f 已转为 LF"
  fi
  chmod 755 "$f" 2>/dev/null || true
done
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
if ! { [ -x "$FNPACK" ] || command -v "$FNPACK" >/dev/null 2>&1; }; then
  echo "找不到 fnpack，跳过打包（安装 fnpack 后用 FNPACK=/path/to/fnpack 重试）"
  exit 0
fi

echo "==> 上架前自检"
if [ -n "$PY" ]; then
  # 有 FAIL 就停；只有警告时继续，但会打印出来
  "$PY" scripts/preflight.py
fi

# 签名策略：有证书就签名（上架唯一认可的包），没证书才退回 --nosign，
# 并且明确提示这个包不能提交。NOSIGN=1 可强制打调试包。
SIGN_ARGS=""
if [ "${NOSIGN:-0}" = "1" ]; then
  SIGN_ARGS="--nosign"
  echo "    ! NOSIGN=1：跳过签名，仅可用于本地调试，开发者中心不接受"
elif "$FNPACK" cert status 2>/dev/null | grep -qi "not configured"; then
  SIGN_ARGS="--nosign"
  echo "    ! 本地没有开发者证书：本次产物是未签名调试包，不能提交上架"
  echo "      申请证书后执行 fnpack cert import -key developer.key -crt developer.crt"
else
  echo "    使用本地开发者证书签名"
fi

"$FNPACK" build $SIGN_ARGS -d "$ROOT"
# fnpack 固定按 appname 命名（com.yi.xiaofeiniu.fpk），交付前改成产品名
if [ -f "$ROOT/com.yi.xiaofeiniu.fpk" ]; then
  mv -f "$ROOT/com.yi.xiaofeiniu.fpk" "$ROOT/XiaoFeiNiu.fpk"
fi

# Windows 版 fnpack 把每个条目都写成 0666（NTFS 没有 unix 权限位），
# 应用中心执行生命周期脚本时直接 "fork/exec .../cmd/install_init: permission denied"，
# 安装报 10237、启动报 10500。这里做字节级修补，只改 tar 头 mode 不动内容，
# 因此 checksums.json 与签名仍然有效。
if [ -f "$ROOT/XiaoFeiNiu.fpk" ]; then
  echo "==> 修正包内权限位"
  if [ -n "$PY" ]; then
    "$PY" scripts/fix_fpk_perms.py "$ROOT/XiaoFeiNiu.fpk"
  else
    echo "    没有 python，跳过：包内 cmd/* 会是 0666，安装必然报 10237"
  fi
fi

if tar -tzf "$ROOT/XiaoFeiNiu.fpk" 2>/dev/null | grep -q "^META-INF/"; then
  echo "    包类型：已签名（META-INF 完整，可提交上架）"
else
  echo "    包类型：未签名（无 META-INF，只能本地调试，不能提交上架）"
fi
ls -lh "$ROOT"/*.fpk 2>/dev/null || true
