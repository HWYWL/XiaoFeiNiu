/* 飞牛面板 · 远程访问三页（访问总览 / 公网直连 / 内网穿透）
   数据来自 /api/remote/overview：网关配置、证书清单、nginx 转发规则、今日访问日志、穿透组件状态。 */

let RM = null;
let rmAt = 0;
let rmRetryTimer = null;

/* 公网 IP 是后台探测的：首屏可能还没回来，3 秒后自动补一次 */
function rmRetryWan(page) {
  clearTimeout(rmRetryTimer);
  rmRetryTimer = setTimeout(async () => {
    if (!rmGuard(page)) return;
    const d = await rmLoad(true);
    if (d && (d.wan || {}).v4 && rmGuard(page)) render();
  }, 3000);
}

async function rmLoad(force) {
  if (!force && RM && Date.now() - rmAt < 8000) return RM;
  RM = await api('/api/remote/overview');
  rmAt = Date.now();
  return RM;
}

function rmGuard(page) {
  return document.querySelector('#view').dataset.page === page;
}

function rmAgo(ts) {
  if (!ts) return '—';
  const s = Math.floor(Date.now() / 1000 - ts);
  if (s < 60) return s + ' 秒前';
  if (s < 3600) return Math.floor(s / 60) + ' 分钟前';
  if (s < 86400) return Math.floor(s / 3600) + ' 小时前';
  return Math.floor(s / 86400) + ' 天前';
}

function rmDoor(d) {
  const cls = d.status === 'ok' ? 'ok' : d.status === 'warn' ? 'warn' : 'plain';
  return `<div class="rm-door ${cls}" data-act="nav" data-page="${esc(d.go)}">
    <div class="h">${ico(d.ico, 13)}<b>${esc(d.name)}</b><span class="rm-pill ${cls}">${esc(d.pill)}</span></div>
    <div class="v${String(d.value).length > 16 ? ' sm' : ''}">${esc(d.value)}${d.unit ? `<small>${esc(d.unit)}</small>` : ''}</div>
    <div class="s">${esc(d.s1)}</div>
    <div class="s">${esc(d.s2)}</div>
    <div class="go">${esc(d.go_t)} ›</div>
  </div>`;
}

/* 24 小时请求柱状图：纯 CSS 高度，不需要 canvas */
function rmHourChart(hours) {
  const max = Math.max.apply(null, hours.concat([1]));
  const nowH = new Date().getHours();
  return `<div class="rm-chart">
    ${hours.map((v, i) => `<div class="rm-bar${i === nowH ? ' now' : ''}" title="${i}:00 · ${v} 次">
      <i style="height:${Math.round((v / max) * 100)}%"></i></div>`).join('')}
  </div>
  <div class="rm-xaxis">${[0, 4, 8, 12, 16, 20].map((h) => `<span>${h}:00</span>`).join('')}<span class="grow"></span><span>现在</span></div>`;
}

function rmTraffic(t) {
  const ips = (t.top_ips || []).slice(0, 6);
  const paths = (t.top_paths || []).slice(0, 6);
  const topReq = ips.length ? ips[0].req : 1;
  return `<div class="panel" style="margin-top:12px"><div class="panel-body">
    <div class="row between" style="margin-bottom:2px">
      <b style="font-size:14px">今天</b>
      <span class="tiny muted">网关 access.log · 只统计今天</span>
    </div>
    <div class="rm-nums">
      <div><b>${t.req}</b><span>请求</span></div>
      <div><b class="${t.blocked ? 'warn' : ''}">${t.blocked}</b><span>被拦</span></div>
      <div><b>${t.visitors}</b><span>访客 · 内网 ${t.lan} / 外网 ${t.wan}</span></div>
      <div><b>${fmtBytes(t.bytes || 0)}</b><span>出流量</span></div>
    </div>
    <div class="rm-codes">${(t.codes || []).map((c) => `<span class="rm-cc${c.k[0] === '2' ? '' : c.k[0] === '4' ? ' w' : c.k[0] === '5' ? ' d' : ''}">${esc(c.k)} <b>${c.v}</b></span>`).join('')}</div>
    ${rmHourChart(t.hours || [])}
    <div class="rm-two">
      <div>
        <div class="rm-sub">谁连得最多</div>
        ${ips.length ? ips.map((r, i) => `<div class="rm-rank">
          <span class="n">${i + 1}</span>
          <span class="name mono">${esc(r.ip)}${r.lan ? '<span class="rm-tag">内网</span>' : ''}</span>
          <span class="bar"><i style="width:${Math.max(6, Math.round((r.req / topReq) * 100))}%"></i></span>
          <span class="c num">${r.req}</span>
          <span class="t">${rmAgo(r.last)}</span>
        </div>`).join('') : '<div class="rm-empty-sm">今天还没有人来</div>'}
      </div>
      <div>
        <div class="rm-sub">热门路径</div>
        ${paths.length ? paths.map((r, i) => `<div class="rm-rank">
          <span class="n">${i + 1}</span>
          <span class="name mono">${esc(r.k)}</span>
          <span class="c num">${r.v}</span>
        </div>`).join('') : '<div class="rm-empty-sm">今天没有别的路径被访问</div>'}
      </div>
    </div>
  </div></div>`;
}

function rmProxyTable(list) {
  if (!list.length) {
    return '<div class="rm-empty-sm">没有扫到转发规则：网关 conf.d 里没有 location + proxy_pass</div>';
  }
  const shown = list.slice(0, 12);
  const more = list.length > shown.length
    ? `<div class="rm-empty-sm">还有 ${list.length - shown.length} 条没列出来（都是 fnOS 自带服务）</div>` : '';
  return `<table class="tb rm-tb"><thead><tr><th>对外路径</th><th>转到</th><th>协议</th><th>来源文件</th></tr></thead><tbody>
    ${shown.map((r) => `<tr><td class="mono">${esc(r.loc)}</td>
      <td class="mono tiny">${esc(r.upstream)}</td>
      <td><span class="chip ${r.proto === 'HTTPS' ? 'ok' : 'plain'}">${esc(r.proto)}</span></td>
      <td class="tiny muted">${esc(r.source)} · ${esc(r.file)}</td></tr>`).join('')}
  </tbody></table>${more}`;
}

function rmCertTable(certs) {
  if (!certs.length) return '<div class="rm-empty-sm">还没有证书。fnOS 的证书放在 /usr/trim/var/trim_connect/ssls 下，从「设置 → 安全性 → 证书」上传后这里会自动出现。</div>';
  return `<table class="tb rm-tb"><thead><tr><th>域名</th><th>管哪些</th><th>签发</th><th class="num">到期</th><th>状态</th></tr></thead><tbody>
    ${certs.map((c) => `<tr>
      <td class="mono">${esc(c.domain)}</td>
      <td class="tiny muted">${esc(c.scope)}</td>
      <td class="tiny">${esc(c.vendor)}</td>
      <td class="num"><span class="chip ${c.level}">${c.days < 0 ? '已过期' : c.days + ' 天'}</span></td>
      <td><span class="rm-dot ${c.used ? 'ok' : 'info'}"></span><span class="tiny">${esc(c.state)}</span>
        <div class="tiny muted">${esc(c.sub)}</div></td></tr>`).join('')}
  </tbody></table>`;
}

/* ---------------- 访问总览 ---------------- */

PAGES.remote = async (view) => {
  const page = 'remote';
  view.innerHTML = pageHead('访问总览', '从外面怎么进来：公网 IP、域名、证书、反向代理、穿透', '') +
    `<div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body" id="rmBody">
      <div class="empty">正在读网关与访问日志…</div></div></div>`;
  const d = await rmLoad();
  if (!rmGuard(page)) return;
  const box = $('#rmBody');
  if (!box) return;
  const gw = d.gateway || {};
  const wan = d.wan || { ifaces: [] };
  box.innerHTML = `
    <div class="rm-sumbar">
      <i class="rm-live"></i>
      <div class="grow"><b>${esc(d.summary)}</b>
        <span class="tiny muted" style="margin-left:8px">网关 ${gw.http} / ${gw.https}${gw.force_https ? ' · 强制 HTTPS' : ''}</span></div>
      <span class="tiny muted">同步于 ${new Date().toLocaleTimeString('zh-CN', { hour12: false })}</span>
      <button class="btn btn-sm" data-act="rm-refresh">刷新</button>
    </div>
    ${(d.todos || []).length ? `<div class="rm-todo">
      <span class="tiny">${d.todos.length} 件事待处理：</span>
      ${d.todos.map((t) => `<a data-act="nav" data-page="${esc(t.go)}">${esc(t.t)}</a>`).join('')}
    </div>` : ''}
    <div class="rm-doors">${(d.doors || []).map(rmDoor).join('')}</div>

    <div class="panel" style="margin-top:12px"><div class="panel-body">
      <div class="row between" style="margin-bottom:4px"><b style="font-size:14px">公网地址 · 网卡</b>
        <span class="tiny muted">IPv4 走多源探测，IPv6 取网卡全局地址</span></div>
      <div class="rm-ln"><span class="k">公网 IPv4</span>
        ${wan.v4 ? `<span class="mono v">${esc(wan.v4)}</span>
          <span class="rm-st2">${wan.on_iface ? '就在网卡上' : '路由器后面（NAT）'}</span>
          <span class="tiny muted">${wan.v4_at ? rmAgo(wan.v4_at) + '探测' : ''}</span>`
      : '<span class="v mute">没探到</span>'}
      </div>
      <div class="rm-ln"><span class="k">公网 IPv6</span>
        ${wan.v6 ? `<span class="mono v">${esc(wan.v6)}</span>` : '<span class="v mute">没有（运营商没给 / 没开）</span>'}</div>
      ${(wan.ifaces || []).map((i) => `<div class="rm-ln">
        <span class="k">${esc(i.name)}</span>
        <span class="mono v">${esc(i.v4 || '没有 IPv4')}</span>
        ${i.v6 ? `<span class="mono tiny muted">${esc(i.v6)}</span>` : ''}
        <span class="rm-st2">${i.up ? '通' : '没插好'}</span>
        ${i.primary ? '<span class="rm-tag">公网就在这</span>' : ''}
      </div>`).join('')}
    </div></div>

    ${rmTraffic(d.traffic || { hours: [], codes: [], top_ips: [], top_paths: [] })}

    <div class="panel" style="margin-top:12px"><div class="panel-body">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">反向代理</b>
        <span class="tiny muted">${(d.proxy || {}).engine || ''} · ${((d.proxy || {}).rules || []).length} 条转发</span></div>
      ${rmProxyTable((d.proxy || {}).rules || [])}
    </div></div>

    <div class="panel" style="margin-top:12px"><div class="panel-body">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">证书</b>
        <span class="tiny muted">${(d.certs || []).length} 张 · 由 fnOS 网关管理</span></div>
      ${rmCertTable(d.certs || [])}
      <div class="rm-kv">
        <div><span>网关 HTTP</span><b>${gw.http}</b></div>
        <div><span>网关 HTTPS</span><b>${gw.https}</b></div>
        <div><span>强制 HTTPS</span><b class="${gw.force_https ? '' : 'warn'}">${gw.force_https ? '已开启' : '没开'}</b></div>
        <div><span>HTTP 跳转</span><b>${gw.redirect ? '开启' : '关闭'}</b></div>
        <div><span>主机名</span><b>${esc(d.hostname || '—')}</b></div>
      </div>
    </div></div>`;
  if (!wan.v4) rmRetryWan(page);
};

/* ---------------- 公网直连 ---------------- */

PAGES.cert = async (view) => {
  const page = 'cert';
  const qTab = new URLSearchParams(location.hash.split('?')[1] || '').get('tab');
  const cur = ['ddns', 'cert', 'proxy'].indexOf(qTab) >= 0 ? qTab : (S.certTab || 'cert');
  S.certTab = cur;
  view.innerHTML = pageHead('公网直连', '域名解析 → 证书 → 反向代理，三步走完就能从公网访问', '') +
    `<div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="tabs">
        ${[['ddns', '1 域名解析'], ['cert', '2 证书'], ['proxy', '3 反向代理']].map(([k, n]) =>
      `<div class="tab ${cur === k ? 'active' : ''}" data-act="rm-tab" data-tab="${k}">${n}</div>`).join('')}
      </div>
      <div id="rmBody"><div class="empty">正在读配置…</div></div></div></div>`;
  const d = await rmLoad();
  if (!rmGuard(page)) return;
  const box = $('#rmBody');
  if (!box) return;
  const gw = d.gateway || {};
  const tools = d.tools || [];
  const ddns = tools.find((t) => t.key === 'ddns') || {};
  let body = '';

  const domain = (d.certs || []).map((c) => c.domain).find((x) => x.indexOf('.fnos.net') > 0) || '';
  if (cur === 'ddns') {
    body = `
      <div class="rm-banner ${ddns.running ? 'ok' : domain ? 'warn' : 'warn'}">
        <span class="rm-bico">${ico(ddns.running ? 'check' : 'alert', 14)}</span>
        <div class="grow"><b>${ddns.running ? '域名解析在跑' : domain ? '只有 fnOS Connect 域名，没绑自己的域名' : '还没有配置域名解析'}</b>
          <div class="tiny">${ddns.running ? '改 IP 后域名会自动跟着变，外部地址保持固定。'
      : domain ? 'fnOS Connect 的二级域名开箱可用，但它属于飞牛的中转；要长期自用还是绑自己的域名。'
        : '公网 IP 变了以后，外部访问的地址就失效了；DDNS 把它绑到一个固定域名上。'}</div></div>
      </div>
      <div class="grid" style="grid-template-columns:repeat(auto-fill,minmax(300px,1fr))">
        <div class="card" style="margin:0"><b style="font-size:13.5px">现在用的是哪个域名</b>
          <div class="rm-kvlist">
            <div><span>fnOS Connect</span><b class="mono">${esc(domain || '未启用')}</b></div>
            <div><span>DDNS 客户端</span><b>${ddns.installed ? esc(ddns.detail) : '没安装'}</b></div>
            <div><span>配置文件</span><b class="mono tiny">${esc(ddns.config || '—')}</b></div>
          </div>
          <div class="tiny muted" style="margin-top:8px;line-height:1.7">fnOS 自带的 Connect 域名开箱可用，不需要自己的域名；要绑自己的域名再加 DDNS 客户端。</div>
        </div>
        <div class="card" style="margin:0"><b style="font-size:13.5px">用自己的域名</b>
          <div class="tiny muted" style="margin-top:8px;line-height:1.9">
            1. 域名 A 记录指向 ${esc((d.wan || {}).v4 || '当前公网 IP')}<br>
            2. 装 DDNS 客户端（应用中心搜 ddns-go）<br>
            3. 填服务商密钥，勾选 IPv4，域名填你的<br>
            4. 刷新间隔建议 5 分钟
          </div>
          <div class="rm-code">docker run -d --name ddns-go --net=host --restart=always \\
  -v /vol1/@appdata/ddns-go:/root jeessy/ddns-go -f 300</div>
          <div class="tiny muted" style="margin-top:8px">面板默认在 :9876，配完记得改密码。</div>
        </div>
      </div>`;
  } else if (cur === 'cert') {
    const certs = d.certs || [];
    const used = certs.find((c) => c.used);
    body = `
      <div class="rm-banner ${certs.length ? 'ok' : 'warn'}">
        <span class="rm-bico">${ico(certs.length ? 'check' : 'alert', 14)}</span>
        <div class="grow"><b>${certs.length ? certs.length + ' 张证书，' + (used ? '网关正在用 ' + used.domain : '没有绑定到网关') : '还没有证书'}</b>
          <div class="tiny">${certs.length ? '浏览器地址栏的小锁就是它；到期前 30 天换新的，换完不用重启网关。' : '没有证书只能用 HTTP，登录密码是明文传的。'}</div></div>
      </div>
      <div class="panel" style="margin-top:0"><div class="panel-body">
        <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">证书清单</b>
          <span class="tiny muted">来源 /usr/trim/etc/network_cert_all.conf</span></div>
        ${rmCertTable(certs)}
        <div class="rm-kv">
          <div><span>HTTPS 端口</span><b>${gw.https}</b></div>
          <div><span>强制 HTTPS</span><b class="${gw.force_https ? '' : 'warn'}">${gw.force_https ? '已开启' : '没开'}</b></div>
          <div><span>HTTP 跳转</span><b>${gw.redirect ? '开启' : '关闭'}</b></div>
          <div><span>证书目录</span><b class="mono tiny">/usr/trim/var/trim_connect/ssls</b></div>
        </div>
        <div class="tiny muted" style="margin-top:10px;line-height:1.8">
          换证书：桌面 → 设置 → 安全性 → 证书 → 添加（支持上传和 Let's Encrypt 申请），选好域名后勾「用作网关证书」。
          这里的清单是从网关读取的，换完刷新本页即可。${gw.force_https ? '' : ' 顺手把「强制 HTTPS」打开，避免密码走明文。'}
        </div>
      </div></div>`;
  } else {
    const rules = (d.proxy || {}).rules || [];
    body = `
      <div class="rm-banner ${rules.length ? 'ok' : 'warn'}">
        <span class="rm-bico">${ico(rules.length ? 'check' : 'alert', 14)}</span>
        <div class="grow"><b>${rules.length ? rules.length + ' 条转发规则在网关里' : '网关里没有扫描到转发规则'}</b>
          <div class="tiny">反向代理负责「外面访问域名 → 转到家里某个端口」，证书和域名都挂在这一层。</div></div>
      </div>
      <div class="panel" style="margin-top:0"><div class="panel-body">
        <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">转发规则</b>
          <span class="tiny muted">扫的 /usr/trim/nginx/conf/conf.d/*.conf</span></div>
        ${rmProxyTable(rules)}
        <div class="tiny muted" style="margin-top:10px;line-height:1.8">
          这些是 fnOS 自带服务的路径转发（应用中心 / 影视 / Docker 面板等）。自己的服务要对外，走
          桌面 → 设置 → 远程访问 → 反向代理 新增一条：域名 + 目标 http://127.0.0.1:端口，再到证书页签给它绑证书。
        </div>
      </div></div>`;
  }
  box.innerHTML = body;
};

/* ---------------- 内网穿透 ---------------- */

PAGES.proxy = async (view) => {
  const page = 'proxy';
  view.innerHTML = pageHead('内网穿透', '没有公网 IP 时，用隧道把服务带出去', '') +
    `<div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body" id="rmBody">
      <div class="empty">正在检查穿透组件…</div></div></div>`;
  const d = await rmLoad();
  if (!rmGuard(page)) return;
  const box = $('#rmBody');
  if (!box) return;
  const tools = (d.tools || []).filter((t) => t.key === 'frp' || t.key === 'cloudflare');
  const any = tools.some((t) => t.running);
  const wan = d.wan || {};
  box.innerHTML = `
    <div class="rm-banner ${any ? 'ok' : 'warn'}">
      <span class="rm-bico">${ico(any ? 'check' : 'alert', 14)}</span>
      <div class="grow"><b>${any ? '有隧道在跑' : '没有隧道在跑'}</b>
        <div class="tiny">${any ? '外面的流量经隧道进来，不需要公网 IP、不用开端口映射。'
      : '没有公网 IP（或运营商封了 80/443）时，隧道是唯一能出门的办法。'}</div></div>
    </div>
    <div class="rm-two">
      ${tools.map((t) => `<div class="rm-box">
        <div class="row between"><div class="row">${ico('tunnel', 14)}<b>${esc(t.name)}</b></div>
          <span class="chip ${t.running ? 'ok' : t.installed ? 'warn' : 'plain'}">${t.running ? '运行中' : t.installed ? '已装未跑' : '未安装'}</span></div>
        <div class="tiny muted" style="margin-top:8px;line-height:1.7">${esc(t.note)}</div>
        <div class="rm-kvlist" style="margin-top:8px">
          <div><span>状态</span><b>${esc(t.detail)}</b></div>
          <div><span>配置文件</span><b class="mono tiny">${esc(t.config || '还没有')}</b></div>
        </div>
        ${t.running ? '' : `<div class="rm-code">${t.key === 'frp'
        ? '# 有公网 VPS 时：服务端跑 frps，NAS 上跑 frpc\n/usr/bin/frpc -c /etc/frp/frpc.toml'
        : '# 不用公网 IP，走 Cloudflare\ncloudflared tunnel login\ncloudflared tunnel create nas\ncloudflared tunnel route dns nas nas.你的域名\ncloudflared tunnel run nas'}</div>`}
      </div>`).join('')}
    </div>
    <div class="panel" style="margin-top:12px"><div class="panel-body">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">穿透前先确认</b>
        <span class="tiny muted">这三条不满足，隧道接上了也白接</span></div>
      <div class="rm-kv">
        <div><span>公网 IPv4</span><b class="mono">${esc(wan.v4 || '没探到')}</b></div>
        <div><span>DHCP / 静态</span><b>${wan.v4 ? (wan.on_iface ? '地址在本机' : '地址在路由器') : '—'}</b></div>
        <div><span>域名</span><b>${(d.certs || []).some((c) => c.domain.indexOf('.fnos.net') > 0) ? '有 fnOS Connect 域名' : '没有'}</b></div>
        <div><span>网关端口</span><b>${(d.gateway || {}).http} / ${(d.gateway || {}).https}</b></div>
      </div>
      <div class="tiny muted" style="margin-top:10px;line-height:1.8">
        隧道等于把内网端口直接递到公网：只开要用的那个端口，别把 5666 管理页和 SSH 一起暴露；
        开好之后到「威胁防护 → 安全总览」看一遍端口暴露面，确认没有多余的入口。
      </div>
    </div></div>`;
};
