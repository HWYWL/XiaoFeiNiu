/* 小肥牛面板 · 页面（续）：Docker / 应用 / 清理 / 空间 / 远程 / 设置 */
'use strict';

/* 应用商店：见 store.js（多软件源，应用市场 + 已安装） */

/* 系统清理：见 cleanup2.js（照牛管家清理页复刻） */

/* 空间分析：见 space2.js（照牛管家空间分析页复刻：谁占地方 / 能删的 / 回收站 / 增长） */

/* 软件设置：见 settings2.js（照牛管家「软件设置」四页签复刻） */

/* ---------------- 关于 ---------------- */
/* 更新记录：新版本往数组头部加，页面只展示前 6 条，其余折叠 */
const AB_LOG = [
  ['1.12.15', '2026-12-15', '按应用商店审核要求移除「记住宿主机终端密码」：SSH 终端不再保存宿主机密码与私钥口令。主机簿只记地址、端口、用户名、认证方式与私钥路径；在主机表单里填的只有这些，点「连接」或「试连」时当场弹框输入密码，只用于这一通连接（经一次性、60 秒有效的内存票据交给后端），不写盘、不写日志。升级后首次启动会把旧数据文件里存过的明文密码与口令抹掉。界面上的卡片改为「密码 · 每次输入」，删掉了表单里的密码与私钥口令两栏；其余功能与页面不变。'],
  ['1.12.14', '2026-12-14', '修好应用商店点一下就跳到硬盘存储页：两个页面的动作名都用了 st- 前缀，又都挂在全局点击监听上，硬盘存储那套把商店页的页签点击当成自己的，改了地址并整页重绘——点「应用市场」「已安装」「刷新清单」都会落到硬盘存储页。现在硬盘存储统一改成 sd- 前缀，两边各加一道「只在自己这一屏响应」的判断；打包流程也加了检查，同一个动作名被两个脚本受理时直接报错，不再静默复发。功能与界面无变化，商店页签、刷新清单、硬盘四页签与重新检测均已复验。'],
  ['1.12.13', '2026-12-13', '依赖安全升级：SSH 终端用的加密库 golang.org/x/crypto 从 v0.39.0 升到 v0.61.0（跨了 22 个小版本），构建工具链固定到 Go 1.27.5（标准库在 1.27.5 修掉了 net/http、encoding/json 的几条告警），并清掉四个从没被引用过的残留依赖。升级后全量漏洞扫描结果为 0。功能、界面、接口都没有变化，已复验登录、SSH 终端连接与命令执行、密钥登录、终端 PTY。'],
  ['1.12.12', '2026-12-13', '权限复核（两遍）：一遍收按钮，一遍放功能。非 root 时不再显示点了必然失败的入口——清理页的「清理选中 / 清理这一项」、存储页的「硬盘自检 / 删除快照 / 开始校验」、网络工具的 ping、抓包与写 hosts、服务页的启停 / 开机自启 / 结束进程、连接页的封禁与加白，都改成一句「去哪儿做」。反过来修掉一批误拦：磁盘测速（只 ReadAt 块设备，disk 组够）、带宽测速（普通 TCP）、路由追踪（traceroute 实测能跑）、压力测试（Go 协程，不 exec）、自动维护设置、流量统计开关、回收站移入 / 还原 / 清空都恢复可用；威胁扫描与隔离其实是「授权目录」的事而不是 root，现在单独归类，没授权时提示去「应用设置 → 授权目录」，不再误导到「飞牛系统页面」。'],
  ['1.12.11', '2026-12-13', '应用商店页不再摆点了必然失败的按钮：面板以应用用户运行，安装 / 更新 / 卸载都要写飞牛应用中心（应用用户连 appcenter 的 rpcbroker 都连不上），但列表里以前仍显示「更新」「卸载」和「一键更新所有」，点了只弹一句「需要系统权限」。现在非 root 时这些按钮整体收起，页头和已安装页顶部直接说明到飞牛「应用中心」操作，可更新的行标注「到应用中心更新」，版本对比照常可用。同时修掉来源判定失效：非 root 下读不到 appcenter 库，「官方商店」标签曾全部丢失、官方应用还被混进「可一键更新」，现在如实返回「来源未判定」，不再拿假结论排序。'],
  ['1.12.10', '2026-12-13', '镜像更新检查不再「0 个能连上仓库」：原来的检查用 docker manifest，既不读加速源，又把本地 build / import 的镜像当成失败。现在先按本地 RepoDigest 分流——没有远端仓库的直接标「本地」，不再算失败；有仓库的走 registry v2 接口，先试启用的加速源再试原仓库，拿远端 digest 与本地比对，能真正判断「已是最新 / 有更新」。镜像列表每行加状态标签（最新 / 有更新 / 本地 / 连不上 / 需登录），页头显示上次检查的汇总，点标签能看到原因；顺带把镜像表在手机上的横向溢出收掉（收起容器与创建时间两列，标签并到名字下方）。'],
  ['1.12.9', '2026-12-12', '安全与体验加固：应用 socket 改为只授权网关（0660 + 对端身份校验），TCP 监听默认关闭，本机其它账号无法再绕过登录直接调用接口；清理页修掉四处真问题——系统目录可能被当作「卸载残留」整棵删除、journal 已用空间解析失败导致该项永远扫不出、镜像 ID 只校验前缀、扫描范围可被 ../ 带出数据卷；硬盘页补齐 eMMC/MMC 的型号、序列号、寿命与预判（smartctl 无 MMC 通道，SMART 属性如实说明并给出去处）；需要系统权限的页面改成可一键跳转飞牛对应页面；网络连接、存储、监控大屏的轮询改为增量更新，不再每 2 秒重建整块 DOM，选中文字与滚动位置不再丢失。'],
  ['1.12.8', '2026-12-12', '修好安装与启动失败（应用中心报 10237 安装失败、10500 启动失败）：打包时启动脚本丢了可执行权限，装完应用起不来。现在安装、升级都一次成功，运行身份与权限范围不变'],
  ['1.12.2', '2026-12-12', '按飞牛应用商店审核要求改为非 root 运行：应用声明改用 run-as: package，套接字与进程都以应用用户（com.yi.xiaofeiniu）启动，不再需要 root 权限。Docker、日志、硬件、网络连接、存储、应用列表等功能通过 docker / disk / adm 用户组照常可用；SMART 详情、服务启停、防火墙、抓包、清理系统目录、磁盘测速、应用安装卸载、桌面图标这些需要系统权限的操作，保留入口并直接说明原因与该去飞牛系统哪里做。同时移除内置「本机终端」（它以前拿到的是 root shell）。'],
  ['1.12.1', '2026-12-11', 'SSH 终端新增内置「本机」：不用填地址密码，点连接直接在面板所在设备上开 shell（面板以 root 运行，即 root 权限），关掉只是关这条终端；标题栏与主机卡片分开、不再贴在一起；连不上的提示改成中文，直接说清是密码被拒、端口不通、超时还是主机指纹变了'],
  ['1.12.0', '2026-12-11', '远程访问新增 SSH 终端（访问总览与公网直连之间）：填地址、账号和密码或私钥路径就能在面板里开远端 shell，窗口缩放会自动把行列数同步给远端，支持复制选中、多主机管理、一键试连，同时最多 8 个会话；凭据只存本机 ssh_hosts.json（0600，仅 root 可读），浏览器永远拿不到明文，首次连接登记主机指纹、指纹变化直接拒绝。xterm.js 按需加载，不进首屏'],
  ['1.11.7', '2026-12-10', '应用中心详情页的「开发者」「发布者」两个名字现在都指向项目开源地址 github.com/HWYWL/XiaoFeiNiu（此前是个人主页 github.com/HWYWL，点开看不到源码与发版记录）。功能同 1.11.6'],
  ['1.11.6', '2026-12-10', '检查更新不再被 GitHub 限流卡住：GitHub 对未登录的接口调用按出口 IP 限流每小时 60 次，同网共用出口或连点几次就返回 403，界面只显示「连不上 GitHub」。现在主通道被限流时自动改走 Releases 订阅页（普通网页，不吃限流额度），照样比对出版本；两条都不通才提示暂时无法比对，并去掉绕去软件源那步无意义的重试'],
  ['1.11.5', '2026-12-10', '修好检查更新不走代理：设置里打开「联网代理」后，检查 GitHub 新版本原先仍是直连，在必须过代理才能出网的环境里会一直提示检查失败；现在这条通道也按设置里的代理走，与软件源、AI 助手保持一致'],
  ['1.11.4', '2026-12-10', '手机端底部导航改成悬浮胶囊：不再是贴着屏幕底边的通栏，而是一条圆角玻璃条浮在内容之上——背景半透明加 22px 模糊，细亮边配柔和投影，两侧各让出 10px；页面因此能从顶端一直滚到底，最后一屏不再被通栏切掉。选中项只把图标和文字变成蓝色、图标略加粗，不铺底色块；「更多」换成四宫格图标，五个条目视觉重量对齐。底栏离屏幕底边 8px 并留安全区，避开 iPhone 的横条。桌面端底栏照旧隐藏。'],
  ['1.11.3', '2026-12-10', '手机端新增「更多」入口：底部导航第 5 项，点开是自下而上的抽屉，按分组列出全部 19 个页面并高亮当前页，支持点遮罩、Esc、下拉三种关闭；手机端首页健康卡三条提示不再压成省略号，改为换行完整显示，底栏与内容区补安全区内边距'],
  ['1.11.2', '2026-12-10', '上架飞牛 fnOS 应用商店：安装包改用开发者证书签名，补齐应用清单必填字段，打包前自动校验图标尺寸、入口前缀与运行时依赖，界面与功能同 1.11.1'],
  ['1.11.1', '2026-12-10', '视觉收尾：监控大屏的专色并成一套作用域变量，霓虹观感不变但改主题只需动一处；圆角立起阶梯——卡片 12、卡内面板 8、微块 6、标签 4、胶囊，卡内面板不再和卡片同圆角，嵌套层级分得开；清掉旧版大屏的残留样式与样式表里重复的声明'],
  ['1.11.0', '2026-12-10', '监控大屏按牛管家版式重做：顶栏内联指标与秒级时钟、六张带迷你曲线的指标卡、连接来源 / 全球访问地图（点阵世界地图 + 本机定位）/ 动态流、系统状态双环与速率条、排行 Top5、硬盘状态、存储空间与安全告警；连接来源能显示占用进程，外部访问只统计入向；采样新增连接数、外部连接与体检分'],
  ['1.10.0', '2026-12-10', '监控大屏重做：深色全屏大盘——主机信息与时钟、CPU/内存/存储/网络四张指标卡、CPU·内存与网络吞吐双趋势图、吃资源的程序 / Docker / 网卡三块明细，3 秒刷新、点一下全屏，离开页面自动停'],
  ['1.9.1', '2026-12-10', '修复硬盘与存储页一直卡在「正在读取硬盘信息…」：页面脚本里两个同名函数被应用中心脚本覆盖，导致数据取到了但画面不刷新；打包流程加入前端全局重名检查，避免同类问题再出现'],
  ['1.9.0', '2026-12-10', '动效：切页整体淡入上浮、卡片与数据块按顺序轻微错开、表格行淡入、弹窗缩放、骨架改成流光；按钮/磁贴/页签/输入框统一悬停与按压反馈，并尊重系统「减少动态效果」；首页轮询恢复 5 秒（标签页切后台仍自动跳过）'],
  ['1.8.0', '2026-12-10', '性能：首页总览响应从约 1 秒降到 10 毫秒内（结果缓存 + 后台重建 + 采集摊分），静态资源启用 gzip 与 ETag（首屏 891KB → 251KB），Docker / 空间分析 / 硬件脚本进页面再加载，各页轮询统一并在标签页切后台时暂停；检查更新改查 GitHub Releases'],
  ['1.7.1', '2026-12-10', '改名小肥牛面板：应用显示名、桌面图标与窗口标题、页头品牌、关于页全部统一；关于页新增开源项目地址入口；安装包改名为 XiaoFeiNiu.fpk'],
  ['1.7.0', '2026-12-09', '公网直连与内网穿透：三页签（域名解析 / 证书 / 反向代理）与 FRP / Cloudflared 双页签，证书导出、公网 IP 立即探测、配置与日志真实读取'],
  ['1.6.0', '2026-12-09', '关于产品：重做页面——版本概览、运行环境、完整更新记录与隐私说明，新增检查更新 / 复制信息 / 诊断包'],
  ['1.5.0', '2026-12-09', '软件设置：四页签（通用 / 通知 / AI 助手 / 网络）、通知渠道与推送策略、每日简报、配置迁移、诊断包'],
  ['1.4.1', '2026-12-09', '空间分析：目录页与全卷大文件表都补上完整路径列'],
  ['1.4.0', '2026-12-09', '空间分析：按目录 / 按类型看占用、重复文件与已解压包清理、回收站与自动维护、每周增长'],
  ['1.3.0', '2026-12-09', '系统清理：15 类清理项分三组、只读扫描、整类或逐项勾选、真命令清理、历史与扫描范围'],
  ['1.2.9', '2026-12-09', '应用商店：官方商店安装的应用打标，点更新时直接指路去应用中心'],
  ['1.2.8', '2026-12-09', '应用商店：更新改走应用中心升级 RPC，原地升版、数据保留并核对版本'],
  ['1.2.7', '2026-12-09', '应用商店：多软件源应用市场，索引聚合、在线安装、图标本地缓存'],
  ['1.2.6', '2026-12-09', '快捷桌面：桌面图标集中管理，可添加、改名、换图标、开关显隐、清理残留'],
  ['1.2.5', '2026-12-09', 'Docker：七页签（概览 / 容器 / Compose / 镜像 / 网络 / 日志 / 设置）'],
  ['1.2.3', '2026-12-09', '硬件信息：五页签（概览 / 系统功耗 / 压力测试 / USB 设备 / 系统日志）'],
  ['1.2.2', '2026-12-09', '硬盘存储：四页签（硬盘 / 存储空间 / 快照 / 磁盘工具）'],
  ['1.2.1', '2026-12-09', '通知中心：五格概况、通知记录、推送规则'],
  ['1.2.0', '2026-12-09', '服务进程：全部进程 / 需要关注 / 开机自启'],
  ['1.1.8', '2026-12-08', '网络工具：七个页签（连通性 / 带宽测速 / 流量统计 / 路由追踪 / 局域网设备 / 抓包 / 其他）'],
  ['1.0.40', '2026-12-08', '网络连接：四页签（活跃服务 / 全部连接 / 疑似异常 / 威胁）'],
  ['1.0.24', '2026-12-08', '威胁防护：安全总览 / 扫描与隔离 / 实时防护 / 变化时间线'],
  ['1.0.18', '2026-12-08', '双架构单包（arm64 + amd64），一键体检按参考应用重做'],
  ['1.0.0', '2026-12-08', '首个版本：首页、体检、威胁防护、网络、进程、通知、存储、硬件、Docker、应用、清理、空间、远程、设置'],
];
const AB = { d: null, all: false, checking: false };

/* 系统名去掉括号里的版本代号，卡片里放得下；要全名看下面的运行环境表 */
const abOs = (s) => String(s || '').replace(/\s*\([^)]*\)\s*$/, '');

function abVerCmp(a, b) {
  const pa = String(a || '').split(/[.\-+]/).map((n) => parseInt(n, 10) || 0);
  const pb = String(b || '').split(/[.\-+]/).map((n) => parseInt(n, 10) || 0);
  for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
    const x = pa[i] || 0, y = pb[i] || 0;
    if (x !== y) return x > y ? 1 : -1;
  }
  return 0;
}

async function abCopy(text) {
  try { await navigator.clipboard.writeText(text); return true; } catch (e) { /* 内嵌窗口可能拒绝剪贴板权限 */ }
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.style.cssText = 'position:fixed;top:0;left:0;opacity:0;pointer-events:none';
  document.body.appendChild(ta);
  ta.select();
  let ok2 = false;
  try { ok2 = document.execCommand('copy'); } catch (e) { ok2 = false; }
  ta.remove();
  return ok2;
}

function abNote(cls, html) {
  const n = $('#abNote');
  if (!n) return;
  n.className = 'ab-note show ' + cls;
  n.innerHTML = html;
}

PAGES.about = async (view) => {
  const d = await api('/api/about');
  AB.d = d;
  AB.all = false;
  const fact = (k, ic, v, s, title) => `<div class="ab-fact">
      <div class="k">${ico(ic, 13)}${esc(k)}</div>
      <div class="v" title="${esc(title || v)}">${esc(v)}</div>
      <div class="s" title="${esc(s)}">${esc(s)}</div>
    </div>`;

  view.innerHTML = pageHead('关于产品', '小肥牛面板 · 飞牛 fnOS 系统管家 · v' + d.version, '') + `
    <div class="panel ab-top">
      <div class="ab-hero">
        <img class="ab-logo" src="assets/logo.png" alt="小肥牛面板">
        <div class="ab-main">
          <div class="ab-name">小肥牛面板<span class="ab-ver">v${esc(d.version)}</span></div>
          <div class="ab-tag">飞牛 fnOS 上的一站式系统管家</div>
          <div class="ab-desc">
            把这台机器的温度、内存、存储、进程、Docker、端口收在一屏里，体检、清理、空间分析这些「平时想不起来做」的事也能一键完成。
            全部数据读自本机，没有账号、没有云端、没有埋点。
          </div>
          <div class="ab-meta">
            <span>${ico('terminal', 12)}Go 1.22</span>
            <span>${ico('server', 12)}${esc(d.arch)}</span>
            <span>${ico('layers', 12)}构建 ${esc(d.build)}</span>
            <a class="ab-meta-link" href="https://github.com/HWYWL/XiaoFeiNiu" target="_blank" rel="noopener" title="打开开源项目地址">${ico('link', 12)}github.com/HWYWL/XiaoFeiNiu${ico('external', 11)}</a>
            <span>${ico('shield', 12)}MIT 许可</span>
          </div>
        </div>
        <div class="ab-acts">
          <button class="btn btn-primary btn-sm" data-act="ab-check" id="abCheck">${ico('refresh', 13)}检查更新</button>
          <button class="btn btn-sm" data-act="ab-copy" id="abCopy">${ico('copy', 13)}复制信息</button>
          <button class="btn btn-sm" data-act="ab-diag" id="abDiag">${ico('download', 13)}诊断包</button>
        </div>
      </div>
      <div class="ab-note" id="abNote"></div>
    </div>

    <div class="ab-facts">
      ${fact('版本', 'info', 'v' + d.version, '构建 ' + d.build)}
      ${fact('运行时长', 'clock', d.uptime || '—', '安装于 ' + (d.installed || '—'))}
      ${fact('硬件', 'cpu', d.cores + ' 核 · ' + d.mem, d.arch)}
      ${fact('系统', 'server', abOs(d.os) || '—', '内核 ' + (d.kernel || '—'), d.os + ' · 内核 ' + d.kernel)}
    </div>

    <div class="ab-cols">
      <div class="card">
        <div class="card-head"><b>运行环境</b><span class="card-sub">${esc(d.host)}</span></div>
        ${kvRow('应用 ID', '<span class="mono">com.yi.xiaofeiniu</span>')}
        ${kvRow('版本', 'v' + esc(d.version))}
        ${kvRow('构建', '<span class="mono">' + esc(d.build) + '</span>')}
        ${kvRow('安装时间', esc(d.installed || '—'))}
        ${kvRow('主机名', esc(d.host))}
        ${kvRow('系统', esc(d.os))}
        ${kvRow('内核', '<span class="mono">' + esc(d.kernel) + '</span>')}
        ${kvRow('架构', esc(d.arch))}
        ${kvRow('运行时', 'Go ' + '1.22')}
        ${kvRow('数据目录', '<span class="mono tiny">' + esc(d.data_dir) + '</span>')}
      </div>

      <div class="card">
        <div class="card-head"><b>更新记录</b><span class="card-sub">共 ${AB_LOG.length} 个版本</span></div>
        <div class="ab-log${AB.all ? ' all' : ''}" id="abLog"><div class="ab-log-in">
          ${AB_LOG.map((x, i) => `<div class="ab-item${i === 0 ? ' cur' : ''}${i > 5 ? ' ab-old' : ''}">
              <div class="ab-v">v${esc(x[0])}<span class="d">${esc(x[1])}</span>${i === 0 ? '<span class="chip brand">当前</span>' : ''}</div>
              <div class="ab-t">${esc(x[2])}</div>
            </div>`).join('')}
        </div></div>
        <button class="ab-more" data-act="ab-more" id="abMore">
          <span id="abMoreTxt">展开全部 ${AB_LOG.length} 个版本</span>${ico('down', 12)}
        </button>
      </div>
    </div>

    <div class="card">
      <div class="card-head"><b>数据与隐私</b><span class="card-sub">面板本身不产生任何对外请求</span></div>
      <div class="ab-priv">
        <div class="ab-priv-i"><div class="ab-priv-ico">${ico('database', 15)}</div><div>
          <div class="ab-priv-t">读自本机</div>
          <div class="ab-priv-d">指标来自 /proc、/sys、docker、systemctl、ss 等本机接口，不依赖任何云端账号。</div>
        </div></div>
        <div class="ab-priv-i"><div class="ab-priv-ico">${ico('shield', 15)}</div><div>
          <div class="ab-priv-t">零上报零埋点</div>
          <div class="ab-priv-d">没有统计、没有用量回传；只有你自己配置的通知渠道会收到消息。</div>
        </div></div>
        <div class="ab-priv-i"><div class="ab-priv-ico">${ico('key', 15)}</div><div>
          <div class="ab-priv-t">密钥只存本机</div>
          <div class="ab-priv-d">Webhook、邮箱密码、AI Key 存在本机 0600 文件里，界面只回显尾号。</div>
        </div></div>
      </div>
    </div>

    <div class="ab-foot">
      <div class="ab-links">
        <a href="https://github.com/HWYWL/XiaoFeiNiu" target="_blank" rel="noopener">${ico('external', 13)}项目主页</a>
        <a href="https://github.com/HWYWL/XiaoFeiNiu/issues" target="_blank" rel="noopener">${ico('info', 13)}问题反馈</a>
        <span>MIT License</span>
      </div>
      <div>小肥牛面板 · 一叶秋枫 · 2026</div>
    </div>`;
};

/* ---------------- 事件 ---------------- */
document.addEventListener('click', async (e) => {
  const t = e.target.closest('[data-act]');
  if (!t) return;
  const act = t.dataset.act;

  if (act === 'ab-copy') {
    const d = AB.d;
    if (!d) return;
    const txt = [
      '小肥牛面板 v' + d.version + '（构建 ' + d.build + '）',
      '主机：' + d.host + ' · ' + d.arch,
      '系统：' + d.os + ' · 内核 ' + d.kernel,
      '硬件：' + d.cores + ' 核 · ' + d.mem + ' 内存',
      '运行时长：' + d.uptime,
      '数据目录：' + d.data_dir,
    ].join('\n');
    const okCopy = await abCopy(txt);
    if (okCopy) {
      abNote('ok', '版本与主机信息已复制到剪贴板');
    } else {
      // 内网 http 页面拿不到剪贴板权限时，至少让信息能手动选中
      abNote('warn', '浏览器没给剪贴板权限，下面是全部信息，可手动选中复制：' +
        '<textarea class="ab-copybox" readonly onclick="this.select()">' + esc(txt) + '</textarea>');
    }
    toast(okCopy ? '已复制' : '已展开信息，可手动复制');
    return;
  }
  if (act === 'ab-diag') {
    const btn = $('#abDiag');
    if (btn) btn.disabled = true;
    const a = document.createElement('a');
    a.href = API_BASE + '/api/diag/export';
    a.download = '';
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => { if (btn) btn.disabled = false; }, 1500);
    toast('诊断包已开始下载');
    return;
  }
  if (act === 'ab-more') {
    AB.all = !AB.all;
    const log = $('#abLog');
    const txt = $('#abMoreTxt');
    const more = $('#abMore');
    if (log) log.classList.toggle('all', AB.all);
    if (txt) txt.textContent = AB.all ? '收起' : '展开全部 ' + AB_LOG.length + ' 个版本';
    if (more) {
      const svg = more.querySelector('svg');
      if (svg) svg.style.transform = AB.all ? 'rotate(180deg)' : '';
    }
    return;
  }
  if (act === 'ab-check') {
    if (AB.checking || !AB.d) return;
    AB.checking = true;
    const btn = $('#abCheck');
    const old = btn ? btn.innerHTML : '';
    if (btn) { btn.disabled = true; btn.innerHTML = ico('refresh', 13) + '检查中…'; }
    abNote('warn', '正在向 GitHub Releases 确认最新版本…');
    const cur = AB.d.version;
    try {
      // 首选 GitHub Releases：软件源收录不了第三方包，只有 Releases 才知道真实最新版
      const up = await api('/api/update/check').catch(() => null);
      if (up && up.ok) {
        const rel = esc(up.url || 'https://github.com/HWYWL/XiaoFeiNiu/releases');
        if (up.newer) {
          abNote('warn', '发现新版本 v' + esc(up.latest) + '（当前 v' + esc(cur) + '，' +
            esc(up.published || '') + ' 发布）' +
            `<a class="btn btn-sm" style="margin-left:8px" href="${rel}" target="_blank" rel="noopener">去下载</a>`);
        } else {
          abNote('ok', '已是最新版本 v' + esc(cur) + '（GitHub 最新 v' + esc(up.latest) + '）');
        }
      } else {
        // 两条通道都没通（断网 / 被墙 / 代理不可用）：第三方包不会进软件源，比对没意义，直接给 Releases
        const why = (up && up.error) ? up.error : 'GitHub 不可达';
        abNote('info', '暂时没法在线比对版本（' + esc(why) + '）。不影响本地使用，' +
          '新版本都在 <a href="https://github.com/HWYWL/XiaoFeiNiu/releases" target="_blank" rel="noopener">Releases</a>。');
      }
    } catch (err) {
      abNote('err', '检查更新失败：' + esc(err.message) + '。不影响本地使用，也可以直接看' +
        '<a href="https://github.com/HWYWL/XiaoFeiNiu/releases" target="_blank" rel="noopener">Releases</a>');
    } finally {
      AB.checking = false;
      if (btn) { btn.disabled = false; btn.innerHTML = old; }
    }
    return;
  }

  if (act === 'nav') {
    /* data-page 允许带 query（"security?tab=scan"）：通知中心的「去查看」要落到具体页签 */
    const raw = t.dataset.page || '';
    const qi = raw.indexOf('?');
    if (sheetOpen) closeMore(); // 从「更多」抽屉里选页：先收抽屉再跳，跳完落在干净的页面上
    if (qi > 0) go(raw.slice(0, qi), raw.slice(qi + 1));
    else go(raw);
    return;
  }
  if (act === 'more') { openMore(); return; }
  if (act === 'more-close') { closeMore(); return; }
  if (act === 'reload') { render(); return; }
  if (act === 'askai') {
    const ai = (S.settings && S.settings.ai) || {};
    if (!ai.enabled) { toast('AI 助手没启用，去「软件设置 → AI 助手」打开'); return; }
    let d = null;
    try { d = await api('/api/overview'); } catch (err) { /* 拿不到就用空上下文 */ }
    const L = [];
    if (d) {
      if (d.host) L.push('主机：' + d.host.hostname + ' · ' + d.host.os + ' · 已运行 ' + d.host.uptime);
      if (d.cpu) L.push('CPU 占用 ' + Number(d.cpu.percent || 0).toFixed(1) + '%，' + d.cpu.cores + ' 核，负载 ' + ((d.load || [])[0] || '—'));
      if (d.mem) L.push('内存占用 ' + Number(d.mem.percent || 0).toFixed(1) + '%，' + fmtBytes(d.mem.used) + ' / ' + fmtBytes(d.mem.total));
      (d.disks || []).filter((x) => x.mount !== '/boot').slice(0, 4).forEach((x) => {
        L.push('存储 ' + x.mount + ' 已用 ' + Number(x.percent || 0).toFixed(0) + '%（' + fmtBytes(x.used) + ' / ' + fmtBytes(x.total) + '）');
      });
      if (d.temp) L.push('CPU 温度 ' + Number(d.temp).toFixed(1) + '℃');
      if (d.docker) L.push('Docker 容器 ' + ((d.docker || {}).running || 0) + ' / ' + ((d.docker || {}).total || 0) + ' 运行中');
    }
    aiAskDialog('chat', '这台 NAS 的实时状态：\n' + (L.length ? L.join('\n') : '（暂时读不到实时数据）'), '问 AI');
    return;
  }

  if (act === 'checkup-run') {
    const btn = $('#ckRun');
    if (btn) { btn.disabled = true; btn.textContent = '正在体检…'; }
    try {
      const d = await api('/api/checkup/run', { method: 'POST' });
      drawCheckup(d.report, d.history || []);
      toast('体检完成，得分 ' + d.report.score);
    } catch (err) { toast('体检失败：' + err.message); if (btn) { btn.disabled = false; btn.textContent = '重新体检'; } }
    return;
  }

  if (act === 'ck-only') { return; } // 由 change 事件处理，避免重复渲染
  if (act === 'ck-toggle') {
    const k = t.dataset.key;
    S.ckFold = S.ckFold || {};
    S.ckFold[k] = !S.ckFold[k];
    drawCheckup(S.checkup, S.ckHistory || []);
    return;
  }
  if (act === 'ck-report') {
    if (!S.checkup) { toast('先体检一次再生成报告'); return; }
    const day = new Date().toISOString().slice(0, 10);
    downloadText('小肥牛面板-体检验收报告-' + day + '.md', ckReportText(S.checkup));
    toast('报告已生成，检查下载目录');
    return;
  }
  if (act === 'ck-ai') {
    if (!S.checkup) { toast('先体检一次'); return; }
    if (S.settings && S.settings.ai && S.settings.ai.enabled) {
      aiAskDialog('checkup', ckPlainText(S.checkup), 'AI 解读体检报告');
      return;
    }
    modal('体检结论解读', ckAiText(S.checkup));
    return;
  }
  if (act === 'ck-plan') {
    if (!S.checkup) { toast('先体检一次'); return; }
    const rows = [];
    for (const g of S.checkup.groups || []) for (const i of g.issues || []) if (i.level !== 'info') rows.push({ g, i });
    modal('可以顺手处理的 ' + rows.length + ' 项',
      rows.length ? rows.map(({ g, i }) => `<div style="padding:10px 0;border-bottom:1px dashed #eef0f4">
        <div style="font-weight:500">${esc(i.name)}</div>
        <div class="tiny muted" style="margin-top:4px;line-height:1.7">${esc(i.desc)}</div>
        <div class="tiny" style="margin-top:6px;color:var(--brand);cursor:pointer" data-act="nav" data-page="${i.page}">前往「${esc(g.name)}」处理 ›</div>
      </div>`).join('') : '<div class="empty">没有需要处理的项</div>');
    return;
  }
  if (act === 'ck-env') {
    const box = $('#ckEnv');
    if (!box) return;
    if (!box.hidden) { box.hidden = true; t.textContent = '展开'; return; }
    box.hidden = false;
    t.textContent = '收起';
    if (box.dataset.loaded) return;
    box.innerHTML = '<div class="empty">正在读取…</div>';
    try {
      const a = await api('/api/about');
      box.innerHTML =
        kvRow('主机名', esc(a.host)) +
        kvRow('系统', esc(a.os) + ' · 内核 ' + esc(a.kernel)) +
        kvRow('架构', esc(a.arch)) +
        kvRow('处理器', a.cores + ' 核') +
        kvRow('内存', esc(a.mem)) +
        kvRow('本次检查耗时', esc((S.checkup || {}).duration || '—'));
      box.dataset.loaded = '1';
    } catch (err) {
      box.innerHTML = '<div class="chip danger">读取失败：' + esc(err.message) + '</div>';
    }
    return;
  }

  if (act === 'diag-tab') { S.diagTab = t.dataset.tab; S.diagResult = null; render(); return; }
  if (act === 'diag-fill') { const i = $('#diagTarget'); if (i) i.value = t.dataset.v; return; }
  if (act === 'diag-run') {
    const target = ($('#diagTarget') || {}).value || '';
    S.diagTarget = target;
    const box = $('#diagOut');
    if (!target.trim()) { toast('先填一个目标地址'); return; }
    box.innerHTML = '<div class="empty">正在测试…</div>';
    try {
      const r = await api('/api/netdiag?kind=' + S.diagTab + '&target=' + encodeURIComponent(target.trim()));
      S.diagResult = r;
      drawDiag(r);
    } catch (err) { box.innerHTML = `<div class="chip danger">${esc(err.message)}</div>`; }
    return;
  }

  if (act === 'rm-tab') {
    /* 公网直连三个页签：改 hash 让刷新后还停在同一页签 */
    S.certTab = t.dataset.tab;
    history.replaceState(null, '', '#/cert?tab=' + S.certTab);
    render();
    return;
  }
  if (act === 'rm-refresh') { await rmLoad(true); render(); return; }

  if (act === 'disk-tab') { S.diskTab = t.dataset.tab; render(); return; }
  if (act === 'docker-tab') { S.dockerTab = t.dataset.tab; render(); return; }

  if (act === 'dk') {
    const op = t.dataset.op, name = t.dataset.name;
    if (op === 'stop' && !confirm('确定停止容器 ' + name + ' 吗？')) return;
    t.disabled = true;
    try {
      await api('/api/docker/action?action=' + op + '&name=' + encodeURIComponent(name), { method: 'POST' });
      toast(name + ' ' + ({ start: '已启动', stop: '已停止', restart: '已重启' }[op] || '操作完成'));
      setTimeout(() => render(), 400);
    } catch (err) { toast('操作失败：' + err.message); t.disabled = false; }
    return;
  }

});

document.addEventListener('change', async (e) => {
  const only = e.target.closest('[data-act="ck-only"]');
  if (only) { S.ckOnly = only.checked; drawCheckup(S.checkup, S.ckHistory || []); return; }
});

/* 体检结果转纯文本：给 AI 看的版本，只保留评分与问题项 */
function ckPlainText(rep) {
  const out = ['体检评分：' + rep.score + ' 分（' + rep.level_text + '），共检查 ' + rep.checks + ' 项。'];
  (rep.groups || []).forEach((g) => {
    out.push('【' + g.name + '】' + g.score + ' 分');
    (g.issues || []).forEach((i) => out.push('- [' + (i.level || 'info') + '] ' + i.name + '：' + i.desc));
  });
  return out.join('\n');
}

// 体检结论的本地解读：不联网、不外传，按评分和问题项拼一段人话
function ckAiText(rep) {  const out = [];
  out.push('本次体检 ' + rep.score + ' 分，结论是「' + rep.level_text + '」。共检查 ' + rep.checks +
    ' 项，其中 ' + rep.warns + ' 项需要关注、' + rep.infos + ' 项提示。');
  const weak = (rep.groups || []).filter((g) => g.status !== 'pass').sort((a, b) => a.score - b.score);
  if (weak.length) {
    const top = weak[0];
    const first = (top.issues || [])[0];
    out.push('最该先动的是「' + top.name + '」，只有 ' + top.score + ' 分。' +
      (first ? first.name + '——' + first.desc : ''));
    if (weak.length > 1) {
      out.push('其次是 ' + weak.slice(1).map((g) => g.name + '（' + g.score + ' 分）').join('、') + '。');
    }
  } else {
    out.push('五个维度全部通过，保持现状即可，建议把体检养成每周一次的习惯。');
  }
  const todos = [];
  for (const g of rep.groups || []) for (const i of g.issues || []) if (i.level !== 'info') todos.push(i.name);
  if (todos.length) out.push('如果只做一件事，先做这条：' + todos[0] + '。');
  out.push('以上结论由本机规则生成，没有把任何数据发到外部。');
  return out.map((x) => '<p style="margin:0 0 10px;line-height:1.85">' + esc(x) + '</p>').join('');
}

window.addEventListener('hashchange', () => {
  const p = pageFromHash();
  if (p !== S.page) { S.page = p; renderNav(); render(); return; }
  /* 同一个页面、只是 ?tab= 变了（通知直达、复制出去的链接）：也要重画，
     否则 hash 变了画面还停在旧页签。render() 里会把 S.hash 同步成当前 hash。 */
  if (location.hash !== S.hash) render();
});

function modal(title, body) {
  const root = $('#modalRoot');
  root.innerHTML = `<div class="mask"><div class="modal">
    <div class="modal-h">${esc(title)}</div>
    <div class="modal-b">${body}</div>
    <div class="modal-f"><button class="btn btn-primary" data-close="1">知道了</button></div>
  </div></div>`;
  root.querySelector('.mask').addEventListener('click', (ev) => {
    if (ev.target.classList.contains('mask') || ev.target.dataset.close) root.innerHTML = '';
  });
}

/* ---------------- 启动 ---------------- */
async function boot() {
  // 飞牛桌面「在窗口内打开」的图标会把页面装进窗口：?open=<service> 时只渲染那个网页
  const openSvc = new URLSearchParams(location.search).get('open');
  if (openSvc) { await qdShowViewer(openSvc); return; }
  try {
    const s = await api('/api/settings');
    S.settings = s.settings;
    $('#ver').textContent = 'v' + s.version;
  } catch (e) { /* 首次启动可能还没有设置 */ }
  // 运行权限：应用商店要求非 root 运行，需要系统权限的页面/操作在这里降级
  try { PERM = await api('/api/perm'); } catch (e) { /* 老后端没有这个接口：按 root 处理，不误伤 */ }
  paintPerm();
  S.page = pageFromHash();
  renderNav();
  render();
  pollStart('home-events', 30000, () => {
    if (S.page === 'home') loadHomeEvents().catch(() => {});
  });
}

/* 必须等所有 <script> 都执行完再首屏渲染：boot 里有 await，
   早一步跑就会拿不到后面文件（sec.js / remote.js）注册的 PAGES，
   表现为「页面不存在」——而且是随机出现。 */
if (document.readyState === 'complete') boot();
else window.addEventListener('load', boot);
