#!/usr/bin/env python3
"""scripts/regression/serve_fixture.py —— 用真数据给前端打桩的本地静态服

作用：把 src/web 原样当静态站点发出去，/api/remote/overview 返回 fixtures/remote_overview.json
（真实 NAS 数据脱敏后留存），其余 /api/* 返回最小可用的空壳。这样不装面板、不连 NAS
也能在 headless Edge 里跑布局与重试的验收。

用法：
    python3 scripts/regression/serve_fixture.py                # 默认 127.0.0.1:8900
    python3 scripts/regression/serve_fixture.py 8901           # 指定端口
    FIXTURE_PORT=8901 python3 scripts/regression/serve_fixture.py

环境变量：
    FIXTURE_PORT      端口（命令行参数优先，默认 8900）
    FIXTURE_HOST      绑定地址（默认 127.0.0.1）
    WEB_ROOT          静态目录（默认 ../../src/web）
    FIXTURE_FILE      数据文件（默认 fixtures/remote_overview.json）
    WAN_V4_AFTER=n    前 n 次 /api/remote/overview 不带 wan.v4，第 n+1 次起带上
                      —— 复现「首屏没探到公网 IP，3 秒后补上」的真实时序
    NO_WAN_V4=1       永远不带 wan.v4（用来验证重试上限 2 次后放弃）
    QUIET=1           不打访问日志

可用的辅助端点：
    GET /__reset      请求计数清零（每次跑重试用它，保证幂等）
    GET /__hits       当前计数（排查「重试次数不对」时看这个）

依赖：只要 python3 标准库。
"""

import json
import os
import pathlib
import sys
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse

HERE = pathlib.Path(__file__).resolve().parent
ROOT = pathlib.Path(os.environ.get("WEB_ROOT") or (HERE / ".." / ".." / "src" / "web")).resolve()
FIXTURE_FILE = pathlib.Path(os.environ.get("FIXTURE_FILE") or (HERE / "fixtures" / "remote_overview.json"))

FIXTURE = json.loads(FIXTURE_FILE.read_text("utf-8"))
FIXTURE_NO_WAN = json.loads(json.dumps(FIXTURE))  # 深拷贝：模拟「没探到公网 IPv4」
FIXTURE_NO_WAN["data"]["wan"].pop("v4", None)
FIXTURE_NO_WAN["data"]["wan"].pop("v4_at", None)

API = {
    "/api/settings": {"ok": True, "data": {"settings": {}, "version": "1.0.0"}},
    "/api/perm": {"ok": True, "data": {"root": True, "docker": True, "journal": True,
                                       "fnos": True, "data": True, "uid": 0, "user": "regression"}},
    "/api/remote/overview": FIXTURE,
}


class Handler(SimpleHTTPRequestHandler):
    hits = 0

    def __init__(self, *a, **kw):
        super().__init__(*a, directory=str(ROOT), **kw)

    def _json(self, obj, code=200):
        body = json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        path = urlparse(self.path).path
        if path == "/__reset":
            Handler.hits = 0
            return self._json({"ok": True, "hits": 0})
        if path == "/__hits":
            return self._json({"ok": True, "hits": Handler.hits})
        if path.startswith("/api/"):
            if path == "/api/remote/overview":
                after = int(os.environ.get("WAN_V4_AFTER") or 0)
                if after or os.environ.get("NO_WAN_V4"):
                    Handler.hits += 1
                    if os.environ.get("NO_WAN_V4") or Handler.hits <= after:
                        return self._json(FIXTURE_NO_WAN)
            return self._json(API.get(path, {"ok": True, "data": {}}))
        if path in ("/", ""):
            self.path = "/index.html"
        return SimpleHTTPRequestHandler.do_GET(self)

    def end_headers(self):
        self.send_header("Cache-Control", "no-store")
        super().end_headers()

    def log_message(self, fmt, *a):
        if not os.environ.get("QUIET"):
            sys.stderr.write("fixture %d: %s\n" % (self.server.server_port, fmt % a))


def main():
    if len(sys.argv) > 1:
        port = int(sys.argv[1])
    else:
        port = int(os.environ.get("FIXTURE_PORT") or 8900)
    host = os.environ.get("FIXTURE_HOST") or "127.0.0.1"
    if not (ROOT / "index.html").exists():
        sys.exit("静态目录里没有 index.html：%s（用 WEB_ROOT 指定）" % ROOT)
    print("serving %s on http://%s:%d  wan_v4_after=%s no_wan_v4=%s"
          % (ROOT, host, port, os.environ.get("WAN_V4_AFTER") or 0, bool(os.environ.get("NO_WAN_V4"))),
          flush=True)
    ThreadingHTTPServer((host, port), Handler).serve_forever()


if __name__ == "__main__":
    main()
