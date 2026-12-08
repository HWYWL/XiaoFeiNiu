"""把测试构建推到 NAS 并以 0.0.0.0:38090 起一个临时实例，方便浏览器验收。"""
import sys

import paramiko

HOST, USER, PWD = "172.16.10.127", "yi", "REDACTED"
LOCAL = r"E:\GitHub\xiaofeiniu\app\bin\xiaofeiniu"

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
run("cd /tmp/xfn && APP_LISTEN=0.0.0.0:38090 APP_DATA_DIR=/tmp/xfn/data nohup /tmp/xiaofeiniu > /tmp/xfn/out.log 2>&1 & sleep 2; ss -lnt | grep 38090; tail -4 /tmp/xfn/out.log")
