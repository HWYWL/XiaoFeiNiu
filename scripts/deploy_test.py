"""把测试构建推到 NAS 并以 0.0.0.0:38090 起一个临时实例，方便浏览器验收。

注意：面板二进制在配置了 unix socket 后默认不再监听 TCP（TCP 拿不到对端 uid、无法鉴权，
任何本机账号都能直连）。这个脚本要的正是 127.0.0.1:38090 的调试路径，所以显式带上
APP_TCP=1；生产生命周期脚本（cmd/main）不带这个变量，TCP 是关的。

凭据从环境变量读取，不要写进仓库：
    NAS_HOST=192.168.1.10 NAS_USER=admin NAS_PWD=*** python scripts/deploy_test.py
"""
import os
import sys

import paramiko

HOST = os.environ.get("NAS_HOST", "")
USER = os.environ.get("NAS_USER", "root")
PWD = os.environ.get("NAS_PWD", "")
LOCAL = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                     "app", "bin", "xiaofeiniu")

if not HOST or not PWD:
    sys.exit("请先设置 NAS_HOST / NAS_USER / NAS_PWD 环境变量")

ssh = paramiko.SSHClient()
ssh.set_missing_host_key_policy(paramiko.AutoAddPolicy())
ssh.connect(HOST, 22, USER, PWD, timeout=25)


def run(cmd, quiet=False):
    _, out, err = ssh.exec_command(cmd)
    o = out.read().decode("utf-8", "ignore")
    e = err.read().decode("utf-8", "ignore")
    if not quiet:
        print(o.strip())
        if e.strip():
            print("ERR:", e.strip()[:400])
    return o


run("pkill -x xiaofeiniu; sleep 1; ss -lnt | grep 38090 || echo port-free")
sftp = ssh.open_sftp()
sftp.put(LOCAL, "/tmp/xiaofeiniu.new")
sftp.close()
print("uploaded")
run("chmod +x /tmp/xiaofeiniu.new; mv -f /tmp/xiaofeiniu.new /tmp/xiaofeiniu; mkdir -p /tmp/xfn/data")
run("cd /tmp/xfn && APP_TCP=1 APP_LISTEN=0.0.0.0:38090 APP_DATA_DIR=/tmp/xfn/data nohup /tmp/xiaofeiniu > /tmp/xfn/out.log 2>&1 & sleep 2; ss -lnt | grep 38090; tail -4 /tmp/xfn/out.log")
