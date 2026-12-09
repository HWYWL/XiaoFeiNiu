# 飞牛面板 · FeiNiu Panel

飞牛 fnOS 上的一站式系统管家。参考「牛管家」的信息架构与交互方式，用 Go + 原生 JS 重新实现的一套管理面板：
打开一屏能看到这台机器现在好不好，点几下能把该清的东西清掉、该看的项看明白。

- 单二进制、无外部依赖（不依赖 Python / Node / Docker），装完即用
- 全部数据取自本机 `/proc`、`/sys`、`docker`、`systemctl`、`ss`，不上传任何信息
- 前后端一体打包为 `.fpk`，走飞牛统一网关（Unix Socket + `127.0.0.1:38090`）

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
| 设备 | Docker | 容器（CPU/内存/端口/启停重启）、镜像、网络、数据卷 |
| 设备 | 快捷桌面 | 已装应用入口汇总，带图标与运行状态 |
| 设备 | 应用商店 | 读取 `/var/apps` 的 manifest，列出已安装应用 |
| 设备 | 系统清理 | 软件包缓存 / journal 日志 / 临时文件 / 日志 / Docker 悬空镜像、构建缓存、停止容器，勾选后真删 |
| 设备 | 空间分析 | `du` 逐层下钻，谁占地方一目了然；另列 200MB 以上大文件 |
| 远程访问 | 访问总览 | 状态条 + 待办条 + 五张门卡（公网 IP / 域名解析 / 证书 / 反向代理 / 内网穿透）+ 公网地址与网卡 + **今天**（请求/被拦/访客 + 24 小时柱状图 + 谁连得最多 + 热门路径，解析网关 access.log）+ 反向代理规则表 + 证书表与网关运行状态 |
| 远程访问 | 公网直连 | 三个页签：域名解析（fnOS Connect / DDNS 客户端状态 + 自建域名步骤）、证书（fnOS 证书清单、到期分级、网关绑定状态）、反向代理（conf.d 里 location + proxy_pass 的真实规则） |
| 远程访问 | 内网穿透 | FRP / Cloudflared 的安装与运行状态、配置文件位置、起停命令，以及穿透前要确认的公网地址/域名/网关端口，附暴露面提醒 |
| 系统 | 软件设置 | 刷新间隔、告警阈值、菜单显隐、数据目录 |
| 系统 | 关于产品 | 版本、构建号、主机信息、更新记录 |
| — | 监控大屏 | `#/screen` 独立大屏：四格核心指标 + CPU 柱状趋势，3 秒刷新 |

## 目录结构

```
xiaofeiniu/
├── manifest              # fnOS 应用清单
├── ICON.PNG / ICON_256.PNG
├── cmd/                  # fnOS 生命周期脚本（start/stop/status + 安装/升级回调）
├── config/               # privilege（root 运行）、resource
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
    ├── build.sh          # 编译 + fnpack 打包
    ├── make_icon.py      # 生成图标
    └── deploy_test.py    # 推到 NAS 跑临时实例（调试用）
```

## 构建

需要 Go 1.23+ 与飞牛官方打包工具 [fnpack](https://developer.fnnas.com/)（本机路径 `D:\Program Files\fnpack\fnpack`）。

```bash
bash scripts/build.sh                # 默认双架构：arm64 + amd64，打成一个包
ARCH=arm64 bash scripts/build.sh     # 只编单个架构（调试用）
```

一个 `.fpk` 里同时带 `bin/xiaofeiniu-arm64` 和 `bin/xiaofeiniu-amd64`，
启动脚本按 `uname -m` 自动挑选，arm 与 x86 设备装同一个包即可。

产物：`com.yi.xiaofeiniu.fpk`（双架构约 6.2MB）。

## 安装

飞牛桌面 → 应用中心 → 手动安装 → 选择 `com.yi.xiaofeiniu.fpk`。
安装后应用入口在桌面/应用列表里，地址为 `/app/com-yi-xiaofeiniu/`（网关），服务同时监听 `127.0.0.1:38090`。

> 网关前缀必须等于 appname 把点换成横线的结果（`com.yi.xiaofeiniu` → `/app/com-yi-xiaofeiniu`），
> 否则应用中心会记录 `has socket prefix [...] but it is not valid` 并拒绝注册路由，桌面窗口直接显示 `Not Found`。

卸载不会删除 `/vol1/@appconf` 之外的数据目录（`TRIM_PKGVAR/data`），重装后体检历史与通知还在。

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

- 应用以 root 运行（`config/privilege` 里 `run-as: root`，并加入 `disk` 组），这样才能读 SMART、访问 `docker.sock`、清理系统缓存。所有写操作都只发生在清理页，且需要用户勾选 + 确认。
- 体检在启动 2 秒后自动跑一次，之后每 30 分钟刷新一次；首页健康度因此不会空着。
- 清理页的「应用日志」默认标记为「谨慎」，不会随默认勾选一起清。
- 界面按 1440 宽度设计，<1180 收成两列，<820 走手机底栏布局。
