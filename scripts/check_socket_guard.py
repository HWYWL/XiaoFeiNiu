#!/usr/bin/env python3
"""部署后自检：小肥牛面板 app.sock 是否只对网关开放。

检查六项：
  1. socket 权限位是否 0660
  2. getfacl 里是否有 user:www-data:rw-（网关靠这条连进来）
  3. 普通账号（sudo -u yi）直连 socket 是否被拒（非 200）
  4. root 直连 socket 是否仍 200、网关 http://127.0.0.1:<port>/app/... 是否仍 200
  5. TCP 监听是否已关闭（127.0.0.1:38090 不监听、连不上）
  6. 旁证：nobody 直连 socket 也应被拒

用法：
    python scripts/check_socket_guard.py

环境变量（都有默认值，指向真机 172.16.10.127）：
    NAS_HOST / NAS_USER / NAS_PASS / APP_ID / GW_PORT / GW_URL / APP_INFO_LOG
    APP_TCP_PORT（默认 38090）/ EXPECT_TCP（设 1 表示这台机器故意开了 TCP 调试，此时该行改为期望 200）
"""

import os
import re
import socket
import sys
import unicodedata

import paramiko

HOST = os.environ.get("NAS_HOST", "172.16.10.127")
USER = os.environ.get("NAS_USER", "yi")
PASS = os.environ.get("NAS_PASS", "123456yi")
APP = os.environ.get("APP_ID", "com.yi.xiaofeiniu")
SOCK = os.environ.get("APP_SOCK_PATH", "/vol1/@appcenter/%s/app.sock" % APP)
INFO_LOG = os.environ.get("APP_INFO_LOG", "/vol1/@appdata/%s/info.log" % APP)
PREFIX = "/app/" + APP.replace(".", "-")
GW = os.environ.get("GW_URL", "http://127.0.0.1:%s%s/" % (os.environ.get("GW_PORT", "5666"), PREFIX))
PROBE = os.environ.get("PROBE_PATH", "/api/perm")
OTHER_USER = os.environ.get("OTHER_USER", "yi")  # 非网关的普通账号，用来验证被拒
TCP_PORT = os.environ.get("APP_TCP_PORT", "38090")
EXPECT_TCP = os.environ.get("EXPECT_TCP", "0") == "1"  # 调试机显式开 TCP 时用

REMOTE = r"""
S=%(sock)s
G=%(gw)s
P=%(probe)s
L=%(log)s
echo "MODE=$(stat -c '%%a' $S 2>/dev/null)"
echo "OWNER=$(stat -c '%%U:%%G' $S 2>/dev/null)"
echo "TYPE=$(stat -c '%%F' $S 2>/dev/null)"
echo "ACL=$(getfacl -cp $S 2>/dev/null | grep '^user:www-data:' | tr -d ' ')"
echo "ROOT_CODE=$(curl -s -m 8 -o /dev/null -w '%%{http_code}' --unix-socket $S http://localhost$P 2>/dev/null)"
SUDO_OUT=$(sudo -u %(user)s curl -s -m 8 -o /dev/null -w '%%{http_code}' --unix-socket $S http://localhost$P 2>/dev/null)
echo "USER_CODE=$SUDO_OUT"
echo "NOBODY_CODE=$(sudo -u nobody curl -s -m 8 -o /dev/null -w '%%{http_code}' --unix-socket $S http://localhost$P 2>/dev/null)"
echo "GW_CODE=$(curl -s -m 10 -o /dev/null -w '%%{http_code}' $G 2>/dev/null)"
echo "GW_BODY=$(curl -s -m 10 $G 2>/dev/null | head -c 60 | tr -d '\n')"
echo "TCP_LISTEN=$(ss -lntH 2>/dev/null | awk '$4 ~ /:%(tcpport)s$/ {print $4}' | head -1)"
echo "TCP_CODE=$(curl -s -m 5 -o /dev/null -w '%%{http_code}' http://127.0.0.1:%(tcpport)s$P 2>/dev/null)"
echo "LOG=$(grep -E '\[sock\]' $L 2>/dev/null | tail -4 | tr '\n' '~')"
""" % {"sock": SOCK, "gw": GW, "probe": PROBE, "log": INFO_LOG,
       "user": OTHER_USER, "tcpport": TCP_PORT}


def run_remote(script: str) -> str:
    c = paramiko.SSHClient()
    c.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    c.connect(HOST, username=USER, password=PASS, timeout=40, banner_timeout=40, auth_timeout=40)
    try:
        stdin, stdout, stderr = c.exec_command("sudo -S bash -s")
        stdin.write(PASS + "\n" + script)
        stdin.channel.shutdown_write()
        return stdout.read().decode(errors="replace") + stderr.read().decode(errors="replace")
    finally:
        c.close()


def parse(out: str) -> dict:
    res = {}
    for line in out.splitlines():
        m = re.match(r"^([A-Z_]+)=(.*)$", line.strip())
        if m:
            res[m.group(1)] = m.group(2).strip()
    return res


def pad(s: str, width: int) -> str:
    """按显示宽度补齐（中文算 2 列），表格才不会错位。"""
    s = str(s)
    w = sum(2 if unicodedata.east_asian_width(ch) in "WF" else 1 for ch in s)
    if w > width:
        s, w = s[: max(1, width - 1)] + "…", width
    return s + " " * (width - w)


def main() -> int:
    try:
        s = socket.create_connection((HOST, 22), timeout=8)
        s.close()
    except OSError as e:
        print("无法连接 %s:22 -> %s" % (HOST, e))
        return 2

    print("目标 %s  应用 %s" % (HOST, APP))
    data = parse(run_remote(REMOTE))
    if not data:
        print("远端没有返回任何结果，检查 sudo 密码或 SSH 是否可用")
        return 2

    mode = data.get("MODE", "")
    acl = data.get("ACL", "")
    root_code = data.get("ROOT_CODE", "")
    user_code = data.get("USER_CODE", "") or "000"
    nobody_code = data.get("NOBODY_CODE", "") or "000"
    gw_code = data.get("GW_CODE", "")
    gw_body = data.get("GW_BODY", "")
    tcp_listen = data.get("TCP_LISTEN", "")
    tcp_code = data.get("TCP_CODE", "") or "000"
    logline = data.get("LOG", "").strip("~")

    rows = [
        ("socket 权限位", "660", mode or "缺失", mode == "660"),
        ("getfacl www-data", "user:www-data:rw-", acl or "缺失", acl.startswith("user:www-data:rw")),
        ("%s 直连 socket" % OTHER_USER, "非 200", user_code, user_code != "200" and user_code != ""),
        ("root 直连 socket", "200", root_code, root_code == "200"),
        ("网关反代", "200 且非 502/504", gw_code,
         gw_code == "200" and not any(x in gw_body for x in ("502", "504", "Bad Gateway"))),
        ("TCP %s" % TCP_PORT,
         "200（调试机已开 APP_TCP）" if EXPECT_TCP else "不监听、非 200",
         "监听中" if tcp_listen else ("未监听/" + tcp_code),
         (tcp_code == "200") if EXPECT_TCP else (not tcp_listen and tcp_code != "200")),
    ]

    print("")
    print("| %s | %s | %s | %s |" % (pad("检查项", 20), pad("期望", 22), pad("实际", 22), pad("结果", 4)))
    print("|" + "-" * 22 + "|" + "-" * 24 + "|" + "-" * 24 + "|" + "-" * 6 + "|")
    for name, want, got, okpass in rows:
        print("| %s | %s | %s | %s |" % (
            pad(name, 20), pad(want, 22), pad(got, 22), pad("PASS" if okpass else "FAIL", 4)))
    print("")
    print("网关地址 %s  ->  %s" % (GW, gw_body or "无响应体"))
    if gw_body.strip() == "invalid token":
        print("说明：网关未带会话 token 时返回 invalid token 属正常，此项只证明网关与 trim_http_cgi 在线；"
              "应用本身是否活着看 root 直连那行。")
    print("旁证：TCP %s 回包码 %s%s" % (
        TCP_PORT, tcp_code, "（监听中 " + tcp_listen + "）" if tcp_listen else "（无监听，符合默认关闭）"))
    print("旁证：nobody 直连 = %s（应非 200）；socket 类型 %s 归属 %s"
          % (nobody_code or "缺失", data.get("TYPE", "?"), data.get("OWNER", "?")))
    if logline:
        for seg in logline.split("~"):
            if seg.strip():
                print("应用日志：" + seg.strip())
    else:
        print("应用日志：未找到 [sock] 记录（可能日志被轮转，或运行的是旧版本）")

    bad = [r[0] for r in rows if not r[3]]
    if bad:
        print("\n结论：未通过 -> %s" % "、".join(bad))
        print("若 660/ACL 两项 FAIL 且日志提示回退 0666，说明这台机器 setfacl 不可用，属预期降级。")
        return 1
    print("\n结论：全部通过（socket 0660 + ACL www-data，非网关账号被拒，TCP 默认关闭，网关正常）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
