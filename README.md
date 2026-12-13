# 小肥牛面板 · XiaoFeiNiu Panel

飞牛 fnOS 上的一站式系统管家。参考「牛管家」的信息架构与交互方式，用 Go + 原生 JS 重新实现的一套管理面板：
打开一屏能看到这台机器现在好不好，点几下能把该清的东西清掉、该看的项看明白。

- 单二进制、无外部依赖（不依赖 Python / Node / Docker），装完即用
- 全部数据取自本机 `/proc`、`/sys`、`docker`、`systemctl`、`ss`，不上传任何信息
- 前后端一体打包为 `.fpk`，走飞牛统一网关（Unix Socket；`127.0.0.1:38090` 的 TCP 监听默认关闭，调试时 `APP_TCP=1`）
- 开销小：首页总览走结果缓存 + 后台重建（响应 10ms 内），静态资源 gzip + ETag（首屏 891KB → 251KB），
  Docker / 空间分析 / 硬件三个脚本进页面再加载，标签页切到后台时轮询自动暂停
- 动效克制：切页淡入上浮、卡片按顺序轻微错开、表格行淡入、弹窗缩放入场、骨架流光；悬停与按压都有反馈，
  且只在切页时播一次，轮询刷新不会重播，系统开了「减少动态效果」就完全不动

## 界面

下面这些截图是在一台真实运行的飞牛 NAS 上截的（eMMC 单盘、Docker 跑着 3 个容器），不是设计稿。

| | |
|:---:|:---:|
| ![首页](docs/screenshots/home.png) | ![一键体检](docs/screenshots/checkup.png) |
| **首页** · 健康分、今日三件事、五格资源水位、三栏明细 | **一键体检** · 19 项检查分组评分，每项给处理办法 |
| ![硬盘与存储](docs/screenshots/disk.png) | ![威胁防护](docs/screenshots/security.png) |
| **硬盘与存储** · SMART 结论、实时读写、阵列与快照 | **威胁防护** · 安全分与门/锁/痕迹三道关卡 |
| ![Docker](docs/screenshots/docker.png) | ![系统清理](docs/screenshots/cleanup.png) |
| **Docker** · 容器/项目/镜像/构建缓存四指标与存储占用 | **系统清理** · 15 类可清项，先只读扫描再勾选清理 |
| ![监控大屏](docs/screenshots/screen.jpg) | ![应用商店](docs/screenshots/apps.png) |
| **监控大屏** · 六张指标卡 + 连接来源 / 世界地图 / 动态流 + 双环总览，5 秒刷新 | **应用商店** · 源里 193 个应用，按类型筛、一键装卸 |

## 功能

| 分组 | 页面 | 说明 |
| --- | --- | --- |
| — | 首页 | 健康度环、今日三件事、四宫格状态、五格资源水位（含迷你趋势）、远程访问五行、吃资源的程序 / Docker / 活跃连接三栏、存储空间、最近事件 |
| 看护 | 一键体检 | 10 项检查（温度/内存/存储/硬盘健康/服务/容器/SSH/防火墙/端口/更新）+ 评分 + 历史记录 |
| 看护 | 威胁防护 | 四个子页：**安全总览**（安全分 + 门/锁/痕迹三道关卡 + 待处理清单，可忽略/看命令）、**扫描与隔离**（内置 12 条特征规则扫 webshell / 勒索后缀 / 伪装扩展名，命中可隔离、可恢复）、**实时防护**（按存储空间盯新写入文件，命中自动隔离并推通知）、**变化时间线**（端口/账号/钥匙/计划任务/容器的每日核对与差异） |
| 看护 | 网络连接 | 四个页签：**活跃服务**（按本机端口聚合，先给「哪扇门开着、外面有没有人进来」的结论，可展开看每条连接，可只筛对外监听的）、**全部连接**（方向/类别/协议/本地/远端/归属地/流量/连接数/状态/进程，可点表头排序）、**疑似异常**（单 IP 摸 5 个以上端口、10 条以上连接、3 条以上半开连接，命中即标记原因，可封 1 小时/永久封禁/加白/忽略）、**威胁**（未处理与已封禁两栏，封禁直接写 iptables INPUT 链，临时封禁到期自动解封）；下方还有 24 小时连接趋势、谁在占流量、需要注意与封禁管理 |
| 看护 | 网络工具 | 七个页签：**连通性**（8 个常用站点逐个探 DNS + TCP，给「几个不通、哪几个影响日常使用」的结论，站点明细带 24 小时格子、延迟趋势曲线、解析优化写 /etc/hosts 标记块并可还原）、**带宽测速**（表盘 + 实时曲线，真去下载测速，分双向/仅下行/仅上行，记今日与累计流量、近 14 天）、**流量统计**（网卡计数器累计上下行、每小时柱状图、按进程排行）、**路由追踪**（traceroute 逐跳，超时跳单独标注）、**局域网设备**（ARP + UDP 探活扫整个网段，认 MAC、厂商、在线状态）、**抓包**（不用 tcpdump，AF_PACKET 原始套接字自己写 pcap，支持 tcp/udp/port 过滤，可下载用 Wireshark 打开）、**其他工具**（端口连通 / DNS 解析对比系统与三个公共 DNS / IPv6 与 MTU） |
| 看护 | 服务进程 | 三页签：全部进程（CPU/内存/磁盘读写/网络上下行/已运行/监听端口，可排序可搜索可看详情与结束进程）、需要关注（CPU 内存异常 / 僵尸 / IO 等待）、开机自启（systemd 单元与容器，可启停、可开关自启） |
| 看护 | 通知中心 | 五格概况（严重/警告/提示/未读/全部，点一下筛选）、通知记录（同类事件合并 ×N、标题可跳到对应页面、单条标记已处理）、通知清理（按级别/未读组合清理）、发什么发给谁（渠道/免打扰/分类/实时推送阈值） |
| 设备 | 硬盘存储 | 四页签：硬盘（盘位/类型/型号/接口/容量/温度/实时读写/通电/状态/承载，行内展开 SMART 指标与属性表、磨损寿命、自检）、存储空间（组盘方式、容量条、成员盘）、快照（按天对照、可删）、磁盘工具（坏道扫描 · 读写测速 · 文件校验） |
| 设备 | 硬件信息 | 五页签：概览（CPU 双环/内存插槽与服务板/网卡协商速率与双栈地址/风扇/传感器趋势/显卡）、系统功耗（估算或 RAPL 实测、功耗构成、电费四宫格、今日~30 天曲线、统一/阶梯/峰谷电价）、压力测试（多线程烤机、暂停继续、温度/频率/使用率曲线、降频判定与历史）、USB 设备（总线/VID:PID/块设备/扩容盘写入校验）、系统日志（内核告警分类归并 + 按服务查 journal） |
| 设备 | Docker | 七页签：概览（容器/项目/镜像/构建缓存四指标、值得看一眼、存储占用四段拆分、加速源与更新、最近操作）、容器（搜索与状态筛选、CPU/内存/实时流量、详情里的端口/挂载/环境变量/健康检查、日志、启停重启删除、按镜像新建、自动更新开关）、Compose（项目列表、编排文件在线编辑、启动/停止/重启/移除、新增项目）、镜像（本地镜像与常用仓库、拉取进度、删除与清理悬空/构建缓存）、网络（驱动/网段/网关/容器归属）、日志（操作审计）、设置（加速源增删与实测、同步到 daemon.json、自动更新时段） |
| 设备 | 快捷桌面 | 飞牛桌面图标集中管理：卡片列表（图标可换、名称与地址可改、开关控制桌面上显不显示、复制链接、容器已删除/已从桌面移除的标注与「放回桌面」）、从容器添加（选容器自动探端口并填好地址、换端口小标签）、自定义地址（协议/主机/端口/路径自动拆、内嵌或新标签打开、所有用户可见）、换图标（按网址抓 favicon / 从 NAS 选图 / 上传图片，写 64 与 256 两套 PNG）、桌面残留清单可逐个移除；直接读写飞牛 `entry` + `user_desktop_entry`，与飞牛桌面同源 |
| 设备 | 应用商店 | 多软件源应用市场：默认内置 fnOS Apps（conversun/fnos-apps），可改地址、可加多个源、可单独停用，填 github 仓库或 apps.json 地址都认；应用市场页有搜索 / 类型 / 平台筛选、分类计数、方块与列表双视图、24 条分页；已安装页做版本对比、可更新标记与一键更新（含软件源里没有的本机应用），**官方应用中心装的应用会打「官方商店」标记，点更新直接弹窗指路去应用中心**；详情弹层给出分类 / 类型 / 平台 / 端口 / 下载量 / 前往 GitHub / 项目主页；在线安装与卸载（按当前架构自动选包、下载走镜像回退、进度与结果留在那一行上），设置里可配下载代理、同步间隔、装完删包。**更新走飞牛应用中心守护进程的升级 RPC（unix socket），原地升版、数据保留、升完核对版本**；从官方商店装的应用（source_id 非空）应用中心不允许本地包覆盖，会如实提示去「应用中心」更新，不再假装成功 |
| 设备 | 系统清理 | 照牛管家复刻的清理页：**15 类**可清理项分三组（系统垃圾：APT 缓存 / 临时文件 / 旧日志 / journal / 崩溃转储；容器与镜像：悬空镜像 / 构建缓存 / 未使用镜像 / 容器日志 / 停止的容器 / 未使用卷；应用与文件：回收站 / 旧安装包 / 媒体缓存 / 卸载残留）；先只读扫描（逐类出结果、带进度），扫完给可释放总量与三组占比，按类别格子整类勾选或逐项勾选，每项都能看到具体路径、大小、风险（安全 / 需确认）和清理样例，还支持只清这一项；清理走各自的真命令（rm / docker prune / rmi / journalctl vacuum / dpkg --purge），清完自动重扫并记历史；扫描范围可选数据卷、可填排除目录 |
| 设备 | 空间分析 | 照牛管家四页签：按目录/按类型看谁占地方、能删的（重复文件/已解压压缩包/空文件/大文件，勾选移入回收站可还原）、回收站与自动维护、每周增长与涨得最快的目录 |
| 远程访问 | 访问总览 | 状态条 + 待办条 + 五张门卡（公网 IP / 域名解析 / 证书 / 反向代理 / 内网穿透）+ 公网地址与网卡 + **今天**（请求/被拦/访客 + 24 小时柱状图 + 谁连得最多 + 热门路径，解析网关 access.log）+ 反向代理规则表 + 证书表与网关运行状态 |
| 远程访问 | 公网直连 | 三个页签（域名解析 / 证书管理 / 反向代理）：公网 IP 与「立即探测」、DDNS 记录（飞牛 Connect 中转 + ddns-go 配置里的域名）、证书清单按有效/临期/过期分级、点行展开详情并导出 PEM；反向代理列出 conf.d 里全部 location → proxy_pass 规则与可复制的配置片段 |
| 远程访问 | 内网穿透 | FRP / Cloudflared 双页签：二进制与 systemd 单元状态、服务端与隧道配置解析（Token / 快速模式）、端口映射表与对外地址、journalctl 日志；未安装时给发布页与安装步骤 |
| 系统 | 软件设置 | 四页签：**通用**（左侧菜单勾选、监控大屏启用/打开方式/访问密码、事件保留条数、命中自动隔离、诊断包导出、配置迁移导出/导入）、**通知**（渠道增删改测：邮件 SMTP / 钉钉·飞书·企业微信·自定义 Webhook / Server酱 / PushPlus，事件类别 × 渠道矩阵，静默时段、每小时上限、最低级别、每日简报时间与「无异常不发」）、**AI 助手**（DeepSeek/OpenAI/Kimi/GLM/自定义，Key 只存本机、测试连通、拉模型列表、打码、每日限额，接体检「让 AI 解读」与首页「问 AI」）、**网络**（联网代理启用/HTTP·HTTPS 测试）；全部改动自动保存 |
| 系统 | 关于产品 | 版本概览与运行环境（主机 / 系统 / 内核 / 架构 / 数据目录）、完整更新记录（折叠展开）、数据与隐私说明；右上角可**检查更新**（查软件源比对版本）、复制版本与主机信息、下载诊断包 |
| — | 监控大屏 | `#/screen` 独立深色大盘：顶栏主机信息与内联指标、**六张带迷你曲线的指标卡**（采样连接 / 外部访问 / 实时流量 / 体检健康 / CPU / 内存，按水位标正常·偏高·告急）、**连接来源**（进程、对端 IP、内网/公网、入向/出向）、**全球访问地图**（点阵世界地图，按公网出口定位本机）、**动态流**（最近事件与未读）、**系统状态总览**（CPU·内存双环、负载/运行/磁盘/温度/网卡/交换、磁盘与网络速率条）、**排行 Top5**（按连接 / 按 CPU）、**硬盘状态**（盘位、容量、读写、温度）、**存储空间**与**安全告警**；5 秒刷新、1 秒走时钟，离开页面自动停，可全屏投影，可设访问密码 |

## 目录结构

```
xiaofeiniu/
├── manifest              # fnOS 应用清单
├── ICON.PNG / ICON_256.PNG
├── cmd/                  # fnOS 生命周期脚本（start/stop/status + 安装/升级回调）
├── config/               # privilege（run-as: package）、resource
├── app/                  # 安装后落到 /var/apps/com.yi.xiaofeiniu/target
│   ├── bin/xiaofeiniu-*  # 交叉编译产物：arm64 / amd64（构建时生成）
│   └── ui/               # 桌面入口配置与图标
├── src/                  # 后端源码
│   ├── main.go           # 路由、网关前缀剥离、静态资源
│   ├── sys.go            # 主机/CPU/内存/进程采样与趋势缓冲
│   ├── disks.go          # 挂载点、块设备、SMART、IO
│   ├── net.go            # 网卡、端口、连接、ping/trace
│   ├── docker.go         # 容器/镜像/网络/卷/体积
│   ├── security.go       # SSH、防火墙、账号、端口风险
│   ├── checkup.go        # 体检项与评分
│   ├── cleanup.go        # 清理扫描与执行
│   ├── space.go          # 目录体积与大文件
│   ├── apps.go           # 已装应用与图标代理
│   ├── remote.go         # 公网/证书/隧道探测
│   ├── store.go          # 设置、通知、阈值巡检
│   └── web/              # 前端（index.html / app.js / pages*.js / style.css）
└── scripts/
    ├── build.sh          # 编译 + fnpack 打包 + 包内权限修补
    ├── fix_fpk_perms.py  # 修补 fpk 内 mode（Windows 版 fnpack 会写成 0666）
    ├── deploy.py         # 一键部署到 NAS：上传 -> install-fpk -> 启动 -> 自检
    ├── make_icon.py      # 生成图标
    ├── deploy_test.py    # 推前端到 NAS 跑临时实例（只调页面时用）
    └── regression/       # 回归验收：CDP 布局/重试断言 + Go 单测（见 scripts/regression/README.md）
```

## 构建

需要 Go 1.26+ 与飞牛官方打包工具 [fnpack](https://developer.fnnas.com/)（本机路径 `D:\Program Files\fnpack\fnpack`）。
1.12.13 起 `go.mod` 里固定了 `toolchain go1.27.5`（`golang.org/x/crypto` v0.61.0 要求 Go ≥ 1.26；标准库在 1.27.5 修掉了 4 条 govulncheck 告警）。如果本机 Go 低于这个版本，`go build` 会自动下载对应工具链——网络受限时先设 `GOPROXY=https://goproxy.cn,direct`。项目直接依赖只有 `x/crypto` 一项。

```bash
bash scripts/build.sh                # 默认双架构：arm64 + amd64，打成一个包
ARCH=arm64 bash scripts/build.sh     # 只编单个架构（调试用）
```

一个 `.fpk` 里同时带 `bin/xiaofeiniu-arm64` 和 `bin/xiaofeiniu-amd64`，
启动脚本按 `uname -m` 自动挑选，arm 与 x86 设备装同一个包即可。

产物：`XiaoFeiNiu.fpk`（双架构约 9.1MB；包内 appname 仍是 `com.yi.xiaofeiniu`，只是文件名用产品名）。

### 包内权限位

Windows 版 fnpack 会把包内每个条目写成 `0666`（NTFS 没有 unix 权限位，Go 的 `os.Stat` 固定返回 `0666`）。
应用中心执行生命周期脚本时就会 `fork/exec .../cmd/install_init: permission denied`，
安装失败报 `10237`、启动失败报 `10500`，两个错误码都看不出是权限位的问题。

`build.sh` 因此会在打包后跑 `scripts/fix_fpk_perms.py` 做字节级修补：只重写 tar 头部的 mode 字段
（`cmd/*` → 0755，其余 → 0644），文件内容一个字节不动，所以 `META-INF/checksums.json` 与签名依然有效。
单独使用：`python scripts/fix_fpk_perms.py XiaoFeiNiu.fpk`。

## 本地部署

```bash
python scripts/deploy.py             # 默认 172.16.10.127 / yi
NAS_HOST=192.168.200.1 python scripts/deploy.py
python scripts/deploy.py --no-start  # 只装不启动
```

脚本做四件事：上传 fpk → `appcenter-cli install-fpk`（与应用中心「手动安装」、商店下载安装同一条路径）
→ 等 socket 就绪后启动 → 打印状态、进程身份与 `/api/perm`。

版本号没变时 `install-fpk` 只会回一句 `is installed` 而不真的重装，所以脚本会自动走
「备份 data → 卸载 → 安装 → 还原 data」，本地迭代不会丢体检历史与设置（`--no-force` 可关掉）。

> **`appcenter-cli install-local` 用不了（飞牛 1.0.2 的问题，不是包的问题）**
>
> `install-local` 会把解包目录 `/tmp/appcenter.pack.<ts>` 的属主改成包用户，**再把该目录 chmod 成 644**。
> 目录没有 `x` 位，包用户进不去，exec 前的 chdir 直接失败，最终仍报
> `10237: fork/exec /tmp/appcenter.pack.<ts>/cmd/install_init: permission denied`。
> 实测：同一份包 `install-fpk` 完全正常；把 `install_init` 换成 `/bin/true` 或 777 + 属主改成包用户
> 也照样失败；只有 `run-as: root` 的包（应用中心以 root 执行，`CAP_DAC_OVERRIDE` 无视 644）才能过。
> 该临时目录由应用中心自己创建，包内无法干预，所以本地安装统一走 `install-fpk`。

## 安装

到 [Releases](https://github.com/HWYWL/XiaoFeiNiu/releases/latest) 下载最新 `XiaoFeiNiu.fpk`，或者本地打包（见上）。

飞牛桌面 → 应用中心 → 手动安装 → 选择 `XiaoFeiNiu.fpk`。
安装后应用入口在桌面/应用列表里，地址为 `/app/com-yi-xiaofeiniu/`（网关，走 unix socket）。`127.0.0.1:38090` 的 TCP 监听默认关闭（见下方权限说明），本地调试要直连时需要 `APP_TCP=1`。

> 网关前缀必须等于 appname 把点换成横线的结果（`com.yi.xiaofeiniu` → `/app/com-yi-xiaofeiniu`），
> 否则应用中心会记录 `has socket prefix [...] but it is not valid` 并拒绝注册路由，桌面窗口直接显示 `Not Found`。

卸载不会删除 `/vol1/@appconf` 之外的数据目录（`TRIM_PKGVAR/data`），重装后体检历史与通知还在。

## 回归验收

改前端布局、改「3 秒补公网 IP」那条路径、改清理/设置/权限相关 Go 逻辑之前，先跑一遍这几条命令：

```bash
bash scripts/regression/run_all.sh      # 八档布局 + #rmBody 逐字节 + 重试行为 + go test/go vet
bash scripts/regression/go_test.sh      # 只跑 Go 单测（Windows 上会交叉编译后交给 WSL 执行）
```

`run_all.sh` 会自己起 headless Edge 和本地 fixture（`127.0.0.1:8900` / `8904`，数据是脱敏后的真实快照），
不需要连 NAS、不需要 root；缺浏览器 / 缺 node / 缺 python 时会明确跳过并给出原因（退出码 3，跳过不等于通过）。
退出码：`0` 全过、`1` 有断言失败、`3` 有步骤被跳过。

单个脚本的用法、断言清单与失败排查见 [`scripts/regression/README.md`](scripts/regression/README.md)。

## 接口

所有接口返回 `{"ok":true,"data":...}`，出错返回 `{"ok":false,"error":"..."}`。

```
GET  /api/ping              GET  /api/overview       GET  /api/checkup
POST /api/checkup/run       GET  /api/hardware       GET  /api/disk
GET  /api/docker            POST /api/docker/action  GET  /api/services
GET  /api/network           GET  /api/netdiag        GET  /api/security
GET  /api/cleanup/scan      POST /api/cleanup/run    GET  /api/space?path=
GET  /api/apps              GET  /api/appicon        GET  /api/notify
POST /api/notify/read       GET  /api/settings       POST /api/settings/save
GET  /api/remote            GET  /api/about
```

## 说明

- **应用以包用户运行**（`config/privilege` 里 `run-as: package`，用户名 `com.yi.xiaofeiniu`），加入 `disk` / `docker` / `adm` 三个组：分别用于读块设备、连 `docker.sock`、读内核日志。应用商店不允许第三方应用以 root 运行，本版按审核要求改掉了。
- **socket 只对网关开放**：`app.sock` 从 0666 收到 **0660**，再用 ACL 单独授权网关用户 `www-data`（`setfacl -m u:www-data:rw`），Accept 之后还会用 `SO_PEERCRED` 校验对端 uid，只放行 root 与 `www-data`——其它本机账号即使有 shell 也不能直连 socket 调 API。系统缺 `setfacl` 或 ACL 没生效时会自动退回 0666 并在日志里写告警（宁可放宽也不让网关连不上、UI 打不开）。飞牛的 `trimafs2` 对 `Administrators` 组账号有兜底放行，所以权限位对管理员账号不一定拦得住，真正把关的是 `SO_PEERCRED` 这层；平台以后若换代理用户，可用 `APP_SOCK_PEER_ALLOW_UID=0,712,...` 追加放行 uid，`APP_SOCK_PEER_ENFORCE=0` 则退回只记录不拦截。部署后可用 `python scripts/check_socket_guard.py` 自检权限位、ACL、直连是否被拒、网关是否 200。（TCP 反方向同理：`127.0.0.1:38090` 与 socket 是同一套 API、同样没有任何鉴权，而 TCP 拿不到对端 uid 没法做校验，所以默认**不监听**，只有显式 `APP_TCP=1` 才开，仅供本地调试。）
- 因此**系统级操作不可用**：SMART 详情、服务启停、防火墙、抓包、清理系统目录、磁盘测速、应用安装卸载、写飞牛桌面图标。这些页面/按钮保留入口，点了会直接说明「需要系统权限，请到飞牛系统的对应页面操作」，不会出现点了没反应。
- **应用商店页在非 root 下是只读的**：列表、搜索、版本对比、可更新标记、详情都正常，但「安装 / 更新 / 卸载 / 一键更新所有」不再显示——`appcenter-cli` 以应用用户运行时连 `/run/trim_app_cgi/rpcbroker` 都 `permission denied`，摆按钮只会让人点一次错一次。要装要升请到飞牛桌面「应用中心 → 已安装」。同时 `/api/appstore/installed` 会返回 `can_write: false` 与 `official_known: false`：后者是因为「官方商店装的应用」要靠 `su postgres` 查 `appcenter` 库，非 root 下做不到，所以不再用「不是官方」这个假结论去排更新列表。
- **权限分三种，别混着报**：`rootRoutes`（写 /etc、/var、systemd、应用中心、抓包、SMART 命令、btrfs scrub）、`dockerRoutes`（连不上 docker.sock）、`dataRoutes`（要读数据卷）。第三种是「应用设置 → 授权目录」的事，报「需要系统权限」会把人指去错误的页面。扫描、隔离、回收站、USB 校验都在这一类。
- **不该拦的别拦**：带宽测速是普通 TCP、路由追踪用系统 traceroute、磁盘测速只 `ReadAt` 块设备（`disk` 组可读）、压力测试是 Go 协程、各页的设置类接口只写自己的 JSON——这些在应用用户下本来就能跑，拦了等于白丢功能。
- 空间分析需要先授权：飞牛「应用设置 → 授权目录」里给本应用添加要统计的目录（只读即可），否则页面会提示未授权。
- **镜像更新检查**：`/api/docker/updates/check` 先看本地 `RepoDigests`——`docker build` / `docker import` 出来的镜像没有远端仓库，直接标「本地」不计失败；有仓库的走 registry v2 HTTP API，先试启用的加速源（`/etc/docker/daemon.json` 的 `registry-mirrors` 也参与）再试原仓库，用远端 `Docker-Content-Digest` 与本地 digest 比对得出「已是最新 / 有更新」。之所以不用 `docker manifest inspect`：它不读加速源、直连 registry-1.docker.io，国内基本上必然失败，且会把本地镜像一起算成「连不上」，看起来像「6 个镜像 0 个能连上」。
- Docker、日志、硬件信息、网络连接、存储容量、应用列表仍然完整可用（靠上面三个用户组）。
- 体检在启动 2 秒后自动跑一次，之后每 30 分钟刷新一次；首页健康度因此不会空着。
- 清理页的「应用日志」默认标记为「谨慎」，不会随默认勾选一起清。
- 界面按 1440 宽度设计，<1180 收成两列，<820 走手机底栏布局。
