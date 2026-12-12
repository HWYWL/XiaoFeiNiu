#!/usr/bin/env python3
"""把当前目录的 fpk 部署到飞牛 NAS：上传 -> install-fpk -> start -> 自检。

为什么不用 appcenter-cli install-local：
    飞牛 1.0.2 的 install-local 会把解包目录 /tmp/appcenter.pack.<ts> 的属主改成包用户、
    再把该目录 chmod 成 644。目录没有 x 位，包用户无法进入，exec 前 chdir 失败，最终报
    `10237: fork/exec /tmp/appcenter.pack.<ts>/cmd/install_init: permission denied`。
    该目录由应用中心自己创建，包内无法干预；只有 run-as: root 的包才会以 root 执行而"正常"。
    同一份 fpk 用 install-fpk 安装（也就是应用中心 UI 的手动安装、商店下载安装走的路径）
    则完全正常。所以本地迭代统一走 install-fpk。

用法：
    python scripts/deploy.py                     # 默认 172.16.10.127
    NAS_HOST=192.168.200.1 python scripts/deploy.py
    python scripts/deploy.py --no-start          # 只装不启动
"""
import os
import sys
import time

try:
    import paramiko
except ImportError:
    print("需要 paramiko：pip install paramiko")
    sys.exit(2)

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FPK = os.path.join(ROOT, "XiaoFeiNiu.fpk")
HOST = os.environ.get("NAS_HOST", "172.16.10.127")
USER = os.environ.get("NAS_USER", "yi")
PWD = os.environ.get("NAS_PASS", "123456yi")
REMOTE = "/tmp/xiaofeiniu-deploy.fpk"
APP = "com.yi.xiaofeiniu"


def sh(c, script, timeout=600):
    stdin, stdout, stderr = c.exec_command("sudo -S bash -s", timeout=timeout)
    stdin.write(PWD + "\n" + script)
    stdin.channel.shutdown_write()
    out = stdout.read().decode(errors="replace")
    err = stderr.read().decode(errors="replace")
    return out + err


def clean(text):
    """去掉 appcenter-cli 的转圈动画行。"""
    lines = []
    for line in text.replace("\r", "\n").splitlines():
        s = line.strip()
        if not s:
            continue
        if s and s[0] in "\\|/-.":
            continue
        lines.append(s)
    return "\n".join(lines)


def main():
    if not os.path.isfile(FPK):
        print("找不到 %s，先跑 scripts/build.sh" % FPK)
        return 2
    no_start = "--no-start" in sys.argv

    c = paramiko.SSHClient()
    c.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    print("连接 %s ..." % HOST)
    c.connect(HOST, username=USER, password=PWD, timeout=30)
    try:
        size = os.path.getsize(FPK)
        print("上传 XiaoFeiNiu.fpk（%.2f MB）..." % (size / 1048576.0))
        sftp = c.open_sftp()
        sftp.put(FPK, REMOTE)
        sftp.close()

        print("安装中（install-fpk，与应用中心手动安装同一路径）...")
        t0 = time.time()
        off = sh(c, "wc -l < /var/log/trim_app_center/error.log").strip().splitlines()
        off = off[0].strip() if off else "0"
        out = clean(sh(c, "appcenter-cli install-fpk %s 2>&1" % REMOTE))
        print(out)
        ok_words = ("installation complete", "is installed", "install success", "upgrade success")
        if not any(w in out.lower() for w in ok_words):
            print("!! 安装未报告成功，下面是本次新增的应用中心错误日志：")
            print(clean(sh(c, "tail -n +%d /var/log/trim_app_center/error.log | grep -A3 'install error' | head -20" % (int(off) + 1))))
            return 1

        # 版本号没变时 install-fpk 只会回一句 "is installed"，不做任何事；
        # 本地迭代必须真正重装，所以走「备份数据 -> 卸载 -> 安装 -> 还原数据」。
        if "is installed" in out.lower() and "--no-force" not in sys.argv:
            print("版本未变化，强制重装（先备份 data，装完还原）...")
            print(clean(sh(c, r"""
kill $(cat /vol1/@appdata/%s/app.pid 2>/dev/null) 2>/dev/null
appcenter-cli stop %s > /dev/null 2>&1
rm -rf /tmp/xfn-data-backup
if [ -d /vol1/@appdata/%s/data ]; then cp -a /vol1/@appdata/%s/data /tmp/xfn-data-backup && echo "data 已备份"; fi
appcenter-cli uninstall %s 2>&1 | tail -2
sleep 1
appcenter-cli install-fpk %s 2>&1 | tr '\r' '\n' | grep -vE '^[\\|/.-]+ ' | tail -4
if [ -d /tmp/xfn-data-backup ]; then
  mkdir -p /vol1/@appdata/%s/data
  cp -a /tmp/xfn-data-backup/. /vol1/@appdata/%s/data/
  chown -R %s:%s /vol1/@appdata/%s/data 2>/dev/null
  echo "data 已还原"
fi
""" % (APP, APP, APP, APP, APP, REMOTE, APP, APP, APP, APP, APP))))

        if not no_start:
            # 安装刚结束时应用中心还没准备好 socket，此时立刻 start 会返回 10500，
            # 但进程往往几秒后就自己起来了。所以先等 socket，再 start，失败就重试。
            print("等待应用就绪...")
            for _ in range(20):
                if "app.sock" in sh(c, "ls /vol1/@appcenter/%s/app.sock 2>/dev/null" % APP):
                    break
                time.sleep(0.5)
            for i in range(4):
                out = clean(sh(c, "appcenter-cli start %s 2>&1" % APP))
                if "10500" not in out and "Error" not in out:
                    print(out.strip() or "已启动")
                    break
                if i == 3:
                    print(out)
                time.sleep(3)
            time.sleep(2)

        report = sh(c, r"""
appcenter-cli list 2>&1 | grep -E 'xiaofeiniu|NAME'
echo "--- 进程身份 ---"
ps -eo user:14,pid,args 2>/dev/null | grep '[x]iaofeiniu-arm64' || ps -eo user:14,pid,args 2>/dev/null | grep '[x]iaofeiniu-amd64' || echo "未找到进程"
echo "--- 权限自检 ---"
curl -s --unix-socket /vol1/@appcenter/%s/app.sock http://localhost/api/perm 2>/dev/null
echo
""" % APP)
        print(clean(report))
        print("耗时 %.1fs" % (time.time() - t0))
        return 0
    finally:
        c.close()


if __name__ == "__main__":
    sys.exit(main())
