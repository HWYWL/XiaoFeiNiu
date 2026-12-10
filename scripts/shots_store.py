# -*- coding: utf-8 -*-
"""截飞牛应用商店上架用的 8 张图：固定 1920x1080 PNG，单张控制在 5MB 内。

    python scripts/shots_store.py http://172.16.10.127:38097/ docs/store

面板在 1920 宽下多数页能一屏放下；放不下的（空间分析、应用商店）先量出内容高度，
按比例放大视口再缩小输出，等价于整页等比缩到 1920x1080，不会把卡片切一半。
依赖 Edge（headless + CDP），路径见 EDGE。
"""
import base64, json, os, subprocess, sys, time, urllib.request
import websocket

EDGE = r"C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"
PORT = 9222
OW, OH = 1920, 1080
BASE = r"http://172.16.10.127:38097/"
OUT = r"E:/GitHub/xiaofeiniu/docs/store"

args = [a for a in sys.argv[1:] if not a.startswith("-")]
if len(args) > 0:
    BASE = args[0] if args[0].startswith("http") else BASE
if len(args) > 1:
    OUT = args[1]

# 顺序即商店里的展示顺序：(文件名, hash, 是否允许缩放适配)
PAGES = [
    ("01-home", "#/home", False),
    ("02-checkup", "#/checkup", False),
    ("03-space", "#/space", True),
    ("04-apps", "#/apps", True),
    ("05-docker", "#/docker", False),
    ("06-security", "#/security", False),
    ("07-netdiag", "#/netdiag", False),
    ("08-cleanup", "#/cleanup", False),
]

READY_JS = """(()=>{
  const v=document.getElementById('view'); if(!v) return false;
  if(document.querySelector('.skel')) return false;
  const tx=v.textContent||'';
  if(/正在读取|正在加载|加载中|请稍候/.test(tx)) return false;
  return v.children.length>0;
})()"""

NEED_JS = """(()=>{const v=document.getElementById('view');
  return v?Math.max(...[...v.children].map(e=>Math.round(e.getBoundingClientRect().bottom))):0;})()"""

# 商店图是公开的：把公网 IPv4 换成文档用地址（RFC 5737），内网段、回环和公共 DNS 保留
SCRUB_JS = """(()=>{
  const re=/\\b(?!10\\.)(?!127\\.)(?!169\\.254\\.)(?!172\\.(?:1[6-9]|2\\d|3[01])\\.)(?!192\\.168\\.)(?:\\d{1,3}\\.){3}\\d{1,3}\\b/g;
  const to='203.0.113.45';
  const keep=new Set(['1.1.1.1','8.8.8.8','8.8.4.4','9.9.9.9','114.114.114.114',
                      '223.5.5.5','223.6.6.6','119.29.29.29','180.76.76.76']);
  let n=0;
  const w=document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT,null), list=[];
  while(w.nextNode()) list.push(w.currentNode);
  list.forEach(t=>{
    const before=t.nodeValue;
    const after=before.replace(re,(m)=>{ if(keep.has(m)) return m; n++; return to; });
    if(after!==before) t.nodeValue=after;
  });
  return n;
})()"""


def http(path):
    with urllib.request.urlopen("http://127.0.0.1:%d%s" % (PORT, path), timeout=5) as r:
        return json.loads(r.read().decode())


def start_edge():
    try:
        http("/json/version"); return
    except Exception:
        pass
    subprocess.Popen([EDGE, "--headless=new", "--disable-gpu", "--hide-scrollbars",
                      "--remote-debugging-port=%d" % PORT,
                      "--user-data-dir=" + os.path.join(os.environ.get("TEMP", "/tmp"), "edgecdp"),
                      "--window-size=1920,1080", "about:blank"],
                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(40):
        time.sleep(0.5)
        try:
            http("/json/version"); return
        except Exception:
            continue
    raise SystemExit("Edge 启动失败，检查 EDGE 路径")


class Tab:
    def __init__(self):
        start_edge()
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

    def viewport(self, w, h):
        self.cmd("Emulation.setDeviceMetricsOverride", width=w, height=h,
                 deviceScaleFactor=1, mobile=False)

    def shot(self, path, vw, vh, scale):
        r = self.cmd("Page.captureScreenshot", format="png", captureBeyondViewport=False,
                     clip={"x": 0, "y": 0, "width": vw, "height": vh, "scale": scale})
        open(path, "wb").write(base64.b64decode(r["data"]))

    def open(self, hash_):
        self.cmd("Page.navigate", url=BASE + hash_)


t = Tab()
t.cmd("Runtime.enable"); t.cmd("Page.enable")
os.makedirs(OUT, exist_ok=True)

# 先跑一次体检：首页健康环和体检页都要有真实分数，否则是空的
t.viewport(OW, OH)
t.open("#/checkup")
time.sleep(3)
t.js("(()=>{const b=document.getElementById('ckRun'); if(b&&!b.disabled){b.click(); return 1;} return 0;})()")
for _ in range(45):
    time.sleep(1)
    if t.js("(()=>{const b=document.getElementById('ckRun'); return b && !b.disabled && /开始体检|重新体检/.test(b.textContent) && !document.querySelector('.skel');})()"):
        break
print("体检完成")

rows = []
for name, hash_, fit in PAGES:
    t.viewport(OW, OH)
    t.open(hash_)
    time.sleep(2.4)
    for _ in range(40):
        if t.js(READY_JS):
            break
        time.sleep(0.6)
    time.sleep(1.2)

    scrubbed = t.js(SCRUB_JS)
    need = t.js(NEED_JS) or 0
    vw, vh, scale = OW, OH, 1.0
    note = "1:1"
    if need > OH - 4:
        # 内容比视口高：放大视口排版，再整体缩回 1920x1080，宽高按 16:9 同比放大
        for _ in range(3):
            vh = int(need) + 18
            vw = int(round(OW * vh / float(OH)))
            t.viewport(vw, vh)
            time.sleep(1.0)
            for _ in range(20):
                if t.js(READY_JS):
                    break
                time.sleep(0.5)
            need2 = t.js(NEED_JS) or 0
            if need2 <= vh - 4 or need2 >= need:
                need = max(need, need2)
                break
            need = need2
        scale = OW / float(vw)
        note = "放大视口 %sx%s 后缩 %.3f" % (vw, vh, scale)

    p = os.path.join(OUT, name + ".png")
    t.shot(p, vw, vh, scale)
    rows.append((name, need, os.path.getsize(p), note + (" 脱敏 %d 处" % scrubbed if scrubbed else "")))

for name, need, size, note in rows:
    print("%-12s 内容高 %-5d %4d KB  %s" % (name, need, size // 1024, note))
t.ws.close()
