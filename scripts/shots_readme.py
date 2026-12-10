# -*- coding: utf-8 -*-
"""给 README 批量截小肥牛面板各页面（开发用）。

需要一台能访问到的实例，且 Chromium 系浏览器装在默认位置：
    python scripts/shots_readme.py http://127.0.0.1:38090/ docs/screenshots
会先跑一次体检（让首页健康环有真实分数），再逐页截图；内容超一屏的页面按块底边收口，
避免把卡片切一半。Windows 下 Edge 路径见 EDGE 常量，别的平台改一下即可。
"""
import base64, json, os, subprocess, sys, time, urllib.request
import websocket

EDGE = r"C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"
PORT = 9222
BASE = sys.argv[1] if len(sys.argv) > 1 else "http://172.16.10.127:38096/"
OUT = sys.argv[2] if len(sys.argv) > 2 else r"E:/GitHub/xiaofeiniu/docs/screenshots"
W = 1400
TARGET = 860   # 期望高度，最终会吸附到某个块的底边
PAGES = [
    ("home", "#/home"),
    ("checkup", "#/checkup"),
    ("disk", "#/disk"),
    ("network", "#/network"),
    ("docker", "#/docker"),
    ("cleanup", "#/cleanup"),
    ("space", "#/space"),
    ("hardware", "#/hardware"),
    ("netdiag", "#/netdiag"),
    ("security", "#/security"),
    ("services", "#/services"),
    ("apps", "#/apps"),
]
SNAP_JS = """(()=>{
  const v=document.getElementById('view'); if(!v) return null;
  const top=v.getBoundingClientRect().top + window.scrollY;
  const m=document.querySelector('.main');
  const kids=[...v.children].map(e=>{
     const r=e.getBoundingClientRect();
     return {cls:e.className||e.tagName, b:Math.round(r.bottom)};
  }).filter(x=>x.b>200 && x.b<2000);
  return kids;
})()"""


def http(path):
    with urllib.request.urlopen("http://127.0.0.1:%d%s" % (PORT, path), timeout=5) as r:
        return json.loads(r.read().decode())


def start():
    try:
        http("/json/version"); return
    except Exception:
        pass
    subprocess.Popen([EDGE, "--headless=new", "--disable-gpu", "--hide-scrollbars",
                      "--remote-debugging-port=%d" % PORT,
                      "--user-data-dir=" + os.path.join(os.environ.get("TEMP", "/tmp"), "edgecdp"),
                      "--window-size=1440,1100", "about:blank"],
                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(40):
        time.sleep(0.5)
        try:
            http("/json/version"); return
        except Exception:
            continue
    raise SystemExit("edge 启动失败")


class Tab:
    def __init__(self):
        start()
        try:
            t = http("/json/new?about:blank")
        except Exception:
            req = urllib.request.Request("http://127.0.0.1:%d/json/new?about:blank" % PORT, method="PUT")
            t = json.loads(urllib.request.urlopen(req, timeout=5).read().decode())
        self.ws = websocket.create_connection(t["webSocketDebuggerUrl"], timeout=120)
        self.i = 0

    def cmd(self, method, **params):
        self.i += 1
        self.ws.send(json.dumps({"id": self.i, "method": method, "params": params}))
        while True:
            m = json.loads(self.ws.recv())
            if m.get("id") == self.i:
                return m.get("result", {})

    def js(self, expr):
        r = self.cmd("Runtime.evaluate", expression=expr, returnByValue=True, awaitPromise=True)
        return r.get("result", {}).get("value")

    def metrics(self, h):
        self.cmd("Emulation.setDeviceMetricsOverride", width=W, height=h, deviceScaleFactor=1, mobile=False)

    def shot(self, path):
        r = self.cmd("Page.captureScreenshot", format="png", captureBeyondViewport=False)
        open(path, "wb").write(base64.b64decode(r["data"]))


t = Tab()
t.cmd("Runtime.enable"); t.cmd("Page.enable")
os.makedirs(OUT, exist_ok=True)

# 先跑一次体检，让首页健康环有真实分数（也是体检页的截图素材）
t.metrics(TARGET)
t.cmd("Page.navigate", url=BASE + "#/checkup")
time.sleep(3)
print("run checkup:", t.js("(()=>{const b=document.getElementById('ckRun'); if(!b) return 'no button'; b.click(); return 'clicked';})()"))
for _ in range(40):
    time.sleep(1)
    done = t.js("(()=>{const b=document.getElementById('ckRun'); return b && !b.disabled && /开始体检|重新体检/.test(b.textContent) && !document.querySelector('.skel');})()")
    if done:
        break
print("checkup done:", t.js("(document.querySelector('#view .ck-score, .ck-ring, .ck-hero')||{}).textContent"))

for name, hash_ in PAGES:
    t.metrics(TARGET)
    t.cmd("Page.navigate", url=BASE + hash_)
    time.sleep(2.4)
    for _ in range(30):
        ok = t.js("(()=>{const v=document.getElementById('view');if(!v)return false;"
                  "if(document.querySelector('.skel'))return false;"
                  "const tx=v.textContent||'';"
                  "return !/正在读取|正在加载|加载中|请稍候/.test(tx)&&v.children.length>0;})()")
        if ok:
            break
        time.sleep(0.6)
    time.sleep(1.0)
    # 面板内容不滚动（.main 撑满），直接量出全部块的底边，按整页高度拍，卡片不会被切一半
    t.metrics(1240)
    time.sleep(0.8)
    bots = t.js("(()=>{const v=document.getElementById('view');if(!v)return [];"
                 "return [...v.children].map(e=>Math.round(e.getBoundingClientRect().bottom));})()") or []
    top = max(bots) if bots else 0
    if top + 26 <= 1080:
        h = max(660, int(top) + 26)
    else:
        # 内容超一屏：退到某个块的底边收口，别把卡片切一半
        fits = [b for b in bots if 560 <= b <= 1040]
        h = (max(fits) + 26) if fits else 1080
    t.metrics(h)
    time.sleep(0.7)
    path = os.path.join(OUT, name + ".png")
    t.shot(path)
    print("%-10s %-12s h=%-5d %3d KB" % (name, hash_, h, os.path.getsize(path) // 1024))
t.ws.close()
