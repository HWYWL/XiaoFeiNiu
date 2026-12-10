#!/usr/bin/env python3
"""上架前自检：对照飞牛应用开放平台文档检查包结构、manifest 与图标。

文档来源：
  /docs/core-concepts/manifest/        字段含义与取值范围
  /docs/core-concepts/icon/            包图标尺寸与设计要求
  /docs/core-concepts/app-entry/       入口 ID 前缀与 icon 占位符
  /docs/core-concepts/privilege/       运行身份
  /docs/core-concepts/gateway-registration/  统一网关最低系统版本
  /docs/cli/fnpack/                    打包检查项

用法：python scripts/preflight.py           退出码 1 表示有 FAIL
      python scripts/preflight.py --strict  警告也当失败
"""
import json
import os
import re
import struct
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

FAIL = []
WARN = []
OK = []


def fail(msg):
    FAIL.append(msg)


def warn(msg):
    WARN.append(msg)


def ok(msg):
    OK.append(msg)


def read(path):
    with open(path, encoding="utf-8") as f:
        return f.read()


def png_size(path):
    with open(path, "rb") as f:
        head = f.read(24)
    if head[:8] != b"\x89PNG\r\n\x1a\n":
        return None
    w, h = struct.unpack(">II", head[16:24])
    return w, h


# ---------- manifest ----------
MPATH = os.path.join(ROOT, "manifest")
if not os.path.exists(MPATH):
    fail("缺少 manifest 文件")
    m = {}
else:
    m = {}
    for line in read(MPATH).splitlines():
        if "=" not in line or line.lstrip().startswith("#"):
            continue
        k, v = line.split("=", 1)
        m[k.strip()] = v.strip()

REQUIRED = ["appname", "version", "display_name", "desc", "source",
            "platform", "maintainer", "maintainer_url", "os_min_version"]
for k in REQUIRED:
    if not m.get(k):
        fail("manifest 缺少必填字段 %s" % k)

appname = m.get("appname", "")
if appname:
    if not re.fullmatch(r"[A-Za-z0-9.-]{5,30}", appname):
        fail("appname 不符合「大小写字母、数字、. 或 - 分段，长度 5-30」：%s" % appname)
    else:
        ok("appname %s 合法" % appname)

ver = m.get("version", "")
if ver and not re.fullmatch(r"\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?", ver):
    fail("version 格式应为 1.0.0 或 2.1.3-beta：%s" % ver)

if m.get("source") not in (None, "thirdparty"):
    warn("source 应为 thirdparty（第三方应用），当前为 %s" % m.get("source"))

plat = m.get("platform", "")
if plat and plat not in ("x86", "arm", "all"):
    fail("platform 只能是 x86 / arm / all，当前为 %s" % plat)

# 统一网关要求 os_min_version >= 1.1.3100；低于它等于声称旧系统也能装
need_gateway = False
uicfg_path = os.path.join(ROOT, "app", "ui", "config")
if os.path.exists(uicfg_path):
    try:
        uicfg = json.loads(read(uicfg_path))
        for entry in uicfg.get(".url", {}).values():
            if entry.get("gatewayPrefix") or entry.get("gatewaySocket"):
                need_gateway = True
    except Exception as e:
        fail("app/ui/config 不是合法 JSON：%s" % e)

minver = m.get("os_min_version", "")
if need_gateway and minver:
    if not re.fullmatch(r"\d+\.\d+\.\d+", minver):
        fail("os_min_version 应写成 x.y.z 三段，当前为 %s" % minver)
    elif tuple(int(x) for x in minver.split(".")) < (1, 1, 3100):
        fail("使用了统一网关，os_min_version 应 >= 1.1.3100，当前为 %s" % minver)
    else:
        ok("os_min_version %s 满足统一网关要求" % minver)

if not m.get("changelog"):
    warn("manifest 没有 changelog：应用中心更新时会没有更新说明（上架文档要求「更新说明应在包内准备好」）")

# 端口：声明了 service_port 却把 checkport 关掉，端口被占时应用会静默启动失败
if m.get("service_port") and m.get("checkport", "").lower() == "false":
    warn("声明了 service_port 但 checkport=false：端口被占用时系统不会预检，应用启动即退出")

# ---------- 图标 ----------
for name, size in (("ICON.PNG", 64), ("ICON_256.PNG", 256)):
    p = os.path.join(ROOT, name)
    if not os.path.exists(p):
        fail("缺少包图标 %s（文档要求根目录必须有 64x64 与 256x256 两张）" % name)
        continue
    dim = png_size(p)
    if dim is None:
        fail("%s 不是 PNG" % name)
    elif dim != (size, size):
        fail("%s 应为 %dx%d，实际 %dx%d" % (name, size, size, dim[0], dim[1]))
    else:
        kb = os.path.getsize(p) / 1024.0
        if kb > 1024:
            fail("%s 超过 1024 KB（%.0f KB）" % (name, kb))
        else:
            ok("%s %dx%d %.0fKB" % (name, size, size, kb))

# ---------- 入口图标 ----------
if os.path.exists(uicfg_path):
    try:
        uicfg = json.loads(read(uicfg_path))
    except Exception:
        uicfg = {}
    for eid, entry in uicfg.get(".url", {}).items():
        if appname and not eid.lower().startswith(appname.lower()):
            fail("入口 ID %s 应以 appname 为前缀（%s）" % (eid, appname))
        icon = entry.get("icon", "")
        if "{0}" in icon:
            d = os.path.dirname(os.path.join(ROOT, "app", "ui", icon))
            for px in (64, 256):
                f = os.path.join(d, os.path.basename(icon).replace("{0}", str(px)))
                if not os.path.exists(f):
                    fail("入口图标缺失：app/ui/%s" % os.path.relpath(f, os.path.join(ROOT, "app", "ui")))
        if entry.get("type") not in (None, "iframe", "url"):
            fail("入口 %s 的 type 只能是 iframe / url" % eid)

# ---------- 目录结构 ----------
for d in ("app", "cmd", "wizard", "config"):
    if not os.path.isdir(os.path.join(ROOT, d)):
        fail("缺少目录 %s/（fnpack 打包检查要求存在）" % d)

for s in ("main", "install_init", "install_callback", "upgrade_init",
          "upgrade_callback", "uninstall_init", "uninstall_callback",
          "config_init", "config_callback"):
    p = os.path.join(ROOT, "cmd", s)
    if not os.path.exists(p):
        fail("缺少生命周期脚本 cmd/%s" % s)
    elif not read(p).startswith("#!"):
        warn("cmd/%s 没有 shebang" % s)

# ---------- 权限 ----------
pg = os.path.join(ROOT, "config", "privilege")
if not os.path.exists(pg):
    fail("缺少 config/privilege")
else:
    try:
        priv = json.loads(read(pg))
    except Exception as e:
        fail("config/privilege 不是合法 JSON：%s" % e)
        priv = {}
    runas = priv.get("defaults", {}).get("run-as")
    if runas not in ("package", "root"):
        fail("config/privilege 的 defaults.run-as 只能是 package 或 root，当前为 %s" % runas)
    elif runas == "root":
        warn("以 root 运行：文档明确不推荐，长期服务的进程应降权到包用户；提交时需要在审核说明里写清为什么必须 root")

rs = os.path.join(ROOT, "config", "resource")
if not os.path.exists(rs):
    fail("缺少 config/resource")
else:
    try:
        json.loads(read(rs))
    except Exception as e:
        fail("config/resource 不是合法 JSON：%s" % e)

# ---------- 平台与二进制 ----------
bins = []
bindir = os.path.join(ROOT, "app", "bin")
if os.path.isdir(bindir):
    bins = [f for f in os.listdir(bindir) if not f.startswith(".")]
has_arch_bin = any(re.search(r"-(amd64|arm64|arm|x86|386)$", b) for b in bins)
if plat == "all" and has_arch_bin:
    warn("platform=all 但包内含按架构拆分的二进制；文档写明 all 仅用于「不包含特定架构二进制」的包，"
         "上架更稳妥的做法是按平台各出一个包（platform=x86 / arm）")
if not bins:
    warn("app/bin 为空，包里不会带可执行文件")

# ---------- 输出 ----------
print("== 上架前自检 ==")
for line in OK:
    print("  [ok]   " + line)
for line in WARN:
    print("  [warn] " + line)
for line in FAIL:
    print("  [FAIL] " + line)

strict = "--strict" in sys.argv
if FAIL or (strict and WARN):
    print("\n结论：%d 项不通过，%d 项需确认" % (len(FAIL), len(WARN)))
    sys.exit(1)
print("\n结论：%d 项通过，%d 项需确认" % (len(OK), len(WARN)))
