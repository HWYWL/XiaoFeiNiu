# 回归验收（scripts/regression）

把每次改版都要手工做一遍的验收固化成可重复执行的三组断言 + 一套 Go 单测。
原来躺在 `.tmp/` 里的一次性脚本（`assert.mjs` / `retry.mjs` / `paint_identity.mjs` /
`serve_fixture.py`）是这里的来源，逻辑保持等价，只是补上了**失败即非零退出**、参数覆盖与
人可读表格。

```
scripts/regression/
├── serve_fixture.py     # 静态服 + /api 打桩（数据来自 fixtures/remote_overview.json）
├── fixtures/            # 真实 NAS 数据的脱敏快照
├── lib.mjs              # CDP 连接 / headless Edge 起停 / 断言收集（三个脚本共用）
├── viewport.mjs         # 布局：八档宽度 + 溢出 + 移动端几何 + 表格 CSS 基线
├── paint_identity.mjs   # #rmBody HTML 逐字节比对（证明「只是搬家」）
├── retry.mjs            # 3 秒补公网 IP：不整页重绘、切走不发请求
├── go_test.sh           # go test + go vet（Windows 上交叉编译后交给 WSL 跑）
├── run_all.sh           # 一把梭：起 fixture → 跑上面四项 → 汇总
└── .out/                # 日志 / 截图 / 抓下来的 HTML（已 gitignore）
```

## 依赖

| 依赖 | 版本 | 用途 | 缺了会怎样 |
| --- | --- | --- | --- |
| Node.js | 22+（需要内置 `fetch` / `WebSocket`） | 三个 CDP 脚本 | 对应步骤 **SKIP** |
| python3 | 3.x，只要标准库 | `serve_fixture.py` | 全部 CDP 步骤 **SKIP** |
| Edge 或 Chrome | 任意近期版本 | headless 跑页面 | 全部 CDP 步骤 **SKIP** |
| Go | 1.23+（`src/go.mod`） | `go_test.sh` | `go_test` 步骤 **SKIP** |
| WSL | 仅 Windows 需要 | 执行 linux 测试二进制 | `go_test` 步骤 **SKIP** |

> `paramiko` 只有 `scripts/deploy.py` / 推包到 NAS 时才需要，回归验收本身不联网、不碰 NAS。

默认浏览器路径 `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`，
换路径用 `EDGE_PATH` 或 `--edge=`。注意在 Git Bash 里传 Windows 路径要用
`"C:/Program Files (x86)/.../msedge.exe"` 这种带盘符的写法，`/opt/...` 这类 POSIX 路径
会被 MSYS 改写成 Windows 路径。

## 一把梭

```bash
bash scripts/regression/run_all.sh          # 退出码：0 全过 / 1 有失败 / 3 有跳过
SKIP_GO=1 bash scripts/regression/run_all.sh    # 只跑页面
FIXTURE_PORT=8910 RETRY_PORT=8911 bash scripts/regression/run_all.sh   # 端口冲突时换
```

它做的事：

1. 检查 node / python / 浏览器，缺什么就明说；
2. 起两个 fixture：`8900`（完整数据，布局用）、`8904`（`WAN_V4_AFTER=1`，重试用）；
3. 依次跑 `viewport` → `paint_identity` → `retry` → `go_test`；
4. 每个步骤的退出码：`0` 通过、`1` 断言失败、`2` 环境不满足 → 记为 **SKIP**；
5. 汇总 `通过 / 失败 / 跳过`，日志留在 `.out/`；
6. `trap` 收尾，fixture 进程不会残留。

**跳过不等于通过**：有跳过时退出码是 `3`，汇总里会列出跳过了哪些、为什么。

## 逐个脚本

### viewport.mjs —— 布局与几何

```bash
node scripts/regression/viewport.mjs                      # 自己起 headless Edge
node scripts/regression/viewport.mjs --json --shot        # 机器可读 + 存 1241 区域截图
node scripts/regression/viewport.mjs --widths=320,390,1241
node scripts/regression/viewport.mjs --cdp=http://127.0.0.1:8922   # 复用已开的浏览器
```

断言（默认 320/360/390/820/821/900/1240/1241 八档，每档约 50 项）：

- `documentElement.scrollWidth <= clientWidth + 1`：整页不许横向滚；
- `#view *` 里没有「自身 `scrollWidth` 溢出、`overflow-x:visible`、祖辈也没裁掉」的游离元素
  —— 表格/门卡把卡片顶破时就是这个症状；
- 移动端（≤820）：`#mtab` 是 `position:fixed`、高 58px、左 10px、贴底 8px、
  宽度 = 视口 − 20、`elementFromPoint` 命中它（没被别的层盖住）、z-index ≥ 10、
  入口 ≥ 3 个；页头 `.sf-bar` 高 56px 且不超出视口；侧栏 `display:none`；
- 桌面（>820）：`#mtab` 隐藏、侧栏可见、页头同样 56px；
- 表格 CSS 基线：820 是「表头视觉隐藏 + 行 grid + td padding 0」，821 / 1241 回到
  「真表格 + `tr:table-row` + td `10px` + th `8px 10px` + `white-space:nowrap`」。
  这条最容易在改样式时被顺手碰坏，值变更时**要有意识地**改这里的期望值。

### paint_identity.mjs —— #rmBody 逐字节

```bash
node scripts/regression/paint_identity.mjs                        # 连抓两遍，要求完全一致
node scripts/regression/paint_identity.mjs --save=after           # 存 .out/rmbody-after.html
node scripts/regression/paint_identity.mjs --baseline=.out/rmbody-before.html
```

抓 `#rmBody.innerHTML`，先把**会随时间变**的文案归一化（`同步于 12:34:56` → `同步于 <T>`、
`3 分钟前` → `<AGO>`、完整时间戳 → `<TS>`、行尾统一 LF），再逐字节比。差一个 class、
差一个属性、少一个空格都会红，并打印首个差异位置 + 两段上下文。

改版验收的标准动作：**改之前 `--save=before`，改之后 `--baseline=.out/rmbody-before.html`**。
除了逐字节，它还会校验内容不是空的（门卡 ≥3、代理表有行、证书表有行），
防止「页面根本没渲染出来」被当成「没差异」。

### retry.mjs —— 3 秒补公网 IP

```bash
node scripts/regression/retry.mjs                              # A + B 两个场景
node scripts/regression/retry.mjs --mode=A --expect-retries=1
node scripts/regression/retry.mjs --mode=B
```

背景：公网 IP 后台探测，首屏可能没有；前端 `rmRetryWan()` 3 秒后补一次，最多 2 次，
且只重画 `#rmBody`（`rmPaint`）。如果退回整页 `render()`，会 `clearInterval(S.timer)`、
`pollStopAll()`、重建 `#view` —— 用户看到闪一下、滚动位置丢失、轮询被掐掉。

- **A 留在页面**：重试拿到 v4 后，`#view` 的 childList 变更必须是 **0**、页头首子节点没换、
  `S.timer` 对象还是原来那个（脚本自己塞了哨兵 interval）、滚动位置不变、轮询计数还在涨、
  请求数 = `1 + 重试次数`、无未捕获异常、门卡仍在。
- **B 3 秒内切走**：`go('home')` 之后等 6.5 秒，`#rmBody` 已移除、没有再发 overview 请求、无异常。

红绿切换靠 fixture 的 `WAN_V4_AFTER`：`WAN_V4_AFTER=1` 是「第 1 次没有、第 2 次有」，
正好触发一次重试；`NO_WAN_V4=1` 是永远没有，用来验证「补 2 次后自动停手」
（这时用 `--expect-retries=2`）。
想证明这套断言抓得住改前的 bug：把页面换成改前的构建再跑，或加 `--expect=red`
（此时**断言失败**才算按预期工作，全过反而退出 1）。

### serve_fixture.py —— 打桩服务

```bash
python3 scripts/regression/serve_fixture.py            # 127.0.0.1:8900
python3 scripts/regression/serve_fixture.py 8910
WAN_V4_AFTER=1 python3 scripts/regression/serve_fixture.py 8904
```

把 `src/web` 当静态站点发出去，`/api/remote/overview` 返回 `fixtures/remote_overview.json`
（真实 NAS 数据，公网 IP 与域名已脱敏成 `203.0.113.9` / `demo-ht2.fnos.net`），
其余 `/api/*` 返回最小空壳。支持 `WEB_ROOT`、`FIXTURE_FILE`、`FIXTURE_HOST`、`NO_WAN_V4`、`QUIET`。

辅助端点：`GET /__reset`（把「第几次请求」清零）、`GET /__hits`（当前计数）。

### go_test.sh —— Go 单测

```bash
bash scripts/regression/go_test.sh
```

先 `GOOS=linux go vet ./...` + `gofmt -l` 检查，再跑测试：

- Linux / macOS：直接 `go test ./...`；
- Windows：`src/` 用了 `syscall.Statfs`、`syscall.ETH_P_ALL`、`os.Geteuid` 这些只在
  GOOS=linux 下存在的符号，**原生跑不起来**，所以交叉编译 linux 测试二进制，再用
  `wsl -d <发行版>` 执行（发行版可用 `WSL_DISTRO` 指定）。没有 WSL 时以 `2` 退出 = 跳过。

## 失败怎么排查

| 现象 | 先看哪里 |
| --- | --- |
| 所有 CDP 步骤都 SKIP | `EDGE_PATH` 指向的浏览器存不存在；`--headless=new` 跑不起来会直接报「启动后立即退出」 |
| `fixture 没起来` | `.out/fixture-8900.log`；多半是端口被占（`8901`/`8902` 常被别的验收占着）或 `WEB_ROOT` 找不到 `index.html` |
| 重试场景请求数不对 | `curl http://127.0.0.1:8904/__hits` 看计数；`WAN_V4_AFTER` 是「前 n 次没 v4」，**fixture 必须幂等**：每次开跑前 `retry.mjs` 会 `GET /__reset`，手工调试时也要记得清 |
| 重试拿不到 v4 也不重试 | fixture 数据里 `wan.v4` 必须有值，否则第 2 次也补不到，只会把「补 2 次」跑满；检查 `fixtures/remote_overview.json` 的 `data.wan.v4` |
| viewport 报「游离溢出元素」 | 看具体 class，一般是新加的表格/长 URL/固定宽度块；`--shot` 存了 1241 的区域截图 |
| paint_identity 报差异 | 打印的首个差异位置两侧上下文足够定位；也可 `--diff-out` 把本次结果另存后 `diff` |
| go test「编译不过」 | 是不是在 Windows 上直接 `go test`？用 `go_test.sh`，它会交叉编译 + WSL 执行 |

## 退出码

| 码 | 含义 |
| --- | --- |
| 0 | 全过 |
| 1 | 有断言失败（或 `go test` 失败） |
| 2 | 环境不满足（缺依赖 / 缺浏览器 / 缺 WSL）→ 由 `run_all.sh` 记为 SKIP |
| 3 | `run_all.sh` 专用：没有失败，但有步骤被跳过 |
