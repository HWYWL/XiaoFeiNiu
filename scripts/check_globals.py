#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""前端全局重名检查。

所有页面脚本都是普通 <script>，顶层 function/const/let/var 全部落在同一个全局作用域里：
后加载的脚本会静默覆盖前面同名的函数。曾经就撞过一次——storage.js 的 stLoad 被
store.js 的 stLoad 覆盖，硬盘页首屏永远停在「正在读取硬盘信息…」（数据进得来，
画面刷不出来），而且控制台一声不响。

同一类事故还有第二种形态：两个模块抢同一个 data-act。所有模块都在 document 上挂 click
委托，只按「动作名前缀」过滤。应用商店与硬盘存储一度都用 st- 前缀，于是磁盘那套监听把
商店页的页签点击当成自己的，history 改成 #/disk 并整页重绘 —— 点「应用市场」跳到硬盘存储。
这种冲突同样不报错，只是行为莫名其妙，所以在这里一起拦。

用法：python3 scripts/check_globals.py     有重名/抢动作时退出码 1
"""
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WEB = os.path.join(ROOT, "src", "web")
INDEX = os.path.join(WEB, "index.html")

DECL = re.compile(r"^(?:async\s+)?function\s+([A-Za-z_$][\w$]*)\s*\(")
ASSIGN = re.compile(r"^(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=")
# 顶层上的 window.X = ... 也算污染全局
WIN = re.compile(r"^window\.([A-Za-z_$][\w$]*)\s*=")

# 动作名前缀：startsWith('dk-') / indexOf('nd-') !== 0 两种写法都有
PREFIX = re.compile(r"(?:startsWith|indexOf)\(\s*'([a-z]{2,6}-)'")
# act === 'st-tab' / act === 'sd-scan-start'；只认「字母-小写」这种动作形状，
# 不会把 'text/plain' 之类的普通字符串算进来
ACT = re.compile(r"===\s*'([a-z]{2,6}(?:-[a-z0-9]+)+)'")


def action_owners():
    """哪些脚本在处理哪些动作：返回 ({完整的 act: [脚本]}, {前缀: [脚本]})。"""
    acts, prefixes = {}, {}
    for name in sorted(os.listdir(WEB)):
        if not name.endswith(".js") or name == "fnlink.js":
            continue
        src = open(os.path.join(WEB, name), encoding="utf-8").read()
        for m in PREFIX.finditer(src):
            prefixes.setdefault(m.group(1), []).append(name)
        for m in ACT.finditer(src):
            acts.setdefault(m.group(1), []).append(name)
    return acts, prefixes


def check_actions():
    """同一个动作被两个脚本处理 = 谁先谁后都能触发，行为不可控。"""
    acts, prefixes = action_owners()
    bad = []
    for pre, files in sorted(prefixes.items()):
        if len(set(files)) > 1:
            bad.append("前缀 %-8s 被多个脚本受理：%s" % (pre, " / ".join(sorted(set(files)))))
    for act, files in sorted(acts.items()):
        if len(set(files)) > 1:
            bad.append("动作 %-16s 被多个脚本处理：%s" % (act, " / ".join(sorted(set(files)))))
    return bad


def main():
    html = open(INDEX, encoding="utf-8").read()
    files = re.findall(r'<script[^>]*src="([^"?]+)', html)

    owners = {}
    for name in files:
        path = os.path.join(WEB, name)
        if not os.path.exists(path):
            print("缺少脚本文件：%s（index.html 里引用了它）" % name)
            return 1
        for line in open(path, encoding="utf-8"):
            m = DECL.match(line) or ASSIGN.match(line) or WIN.match(line)
            if not m:
                continue
            owners.setdefault(m.group(1), []).append(name)

    dups = {k: v for k, v in owners.items() if len(set(v)) > 1}
    if dups:
        print("发现跨脚本的全局重名（后加载的会覆盖前面的，且不报错）：")
        for name, files_ in sorted(dups.items()):
            print("  %-24s %s" % (name, " -> ".join(files_)))
        print("改掉其中一个的名字再打包。")
        return 1
    print("全局名检查通过：%d 个脚本，无重名" % len(files))

    bad = check_actions()
    if bad:
        print("发现抢动作（同一个 data-act 被多个脚本受理）：")
        for line in bad:
            print("  " + line)
        print("给其中一个模块换独立前缀再打包，否则点击会在两个页面之间乱跳。")
        return 1
    print("动作归属检查通过：每个 data-act 只有一个受理脚本")
    return 0


if __name__ == "__main__":
    sys.exit(main())
