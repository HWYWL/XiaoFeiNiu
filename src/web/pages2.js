/* 飞牛面板 · 页面（续）：Docker / 应用 / 清理 / 空间 / 远程 / 设置 */
'use strict';

/* ---------------- Docker ---------------- */
PAGES.docker = async (view) => {
  const load = async () => {
    const d = await api('/api/docker');
    S.data.docker = d;
    drawDocker(d);
  };
  view.innerHTML = pageHead('Docker', '容器、镜像、网络与数据卷', '') + '<div id="dkBody"><div class="card"><div class="empty">正在读取…</div></div></div>';
  await load();
  S.timer = setInterval(() => { if (S.page === 'docker') load().catch(() => {}); }, 8000);
};

function drawDocker(d) {
  const box = $('#dkBody');
  if (!box) return;
  if (!d.available) {
    box.innerHTML = `<div class="card"><div class="row">${ico('alert', 16)}<b>没有检测到 Docker</b></div>
      <div class="tiny muted" style="margin-top:8px">${esc(d.error || '')}</div>
      <div class="tiny muted" style="margin-top:6px">飞牛面板以 root 运行时会自动获得 docker.sock 权限；如果仍在提示无权限，请确认 Docker 服务已启动。</div></div>`;
    return;
  }
  const cs = d.containers || [];
  const running = cs.filter((c) => c.state === 'running').length;
  const tabs = [['containers', '容器'], ['images', '镜像'], ['networks', '网络'], ['volumes', '数据卷']];
  box.innerHTML = `
    <div class="stat-grid sec">
      ${statCard('容器', running + '/' + cs.length, '运行中', (d.summary.projects || 0) + ' 个编排项目', 'docker')}
      ${statCard('镜像', String((d.images || []).length), '个', 'Docker ' + esc((d.server_info || {}).version || '—'), 'layers')}
      ${statCard('网络', String((d.networks || []).length), '个', 'bridge / macvlan 等', 'globe')}
      ${statCard('数据卷', String((d.volumes || []).length), '个', '持久化数据', 'folder')}
    </div>
    <div class="panel sec" style="border-top:none"><div class="panel-body">
      <div class="tabs">${tabs.map(([k, n]) => `<div class="tab ${S.dockerTab === k ? 'active' : ''}" data-act="docker-tab" data-tab="${k}">${n}</div>`).join('')}</div>
      ${S.dockerTab === 'containers' ? `
        <table class="tb"><thead><tr><th>容器</th><th>镜像</th><th>状态</th><th>CPU</th><th>内存</th><th>端口</th><th class="num">操作</th></tr></thead><tbody>
        ${cs.map((c) => `<tr>
          <td><b style="font-weight:500">${esc(c.name)}</b><div class="tiny muted mono">${esc(c.id)}</div></td>
          <td class="tiny">${esc(c.image)}</td>
          <td><span class="chip ${c.state === 'running' ? 'ok' : c.state === 'exited' ? 'warn' : 'plain'}">${esc(c.status || c.state)}</span></td>
          <td class="tiny">${esc(c.cpu || '—')}</td>
          <td class="tiny">${esc(c.mem || '—')}</td>
          <td class="tiny muted ellip" style="max-width:180px">${esc(c.ports || '—')}</td>
          <td class="num nowrap">
            ${c.state === 'running'
      ? `<button class="btn btn-sm" data-act="dk" data-op="restart" data-name="${esc(c.name)}">重启</button>
                 <button class="btn btn-sm" data-act="dk" data-op="stop" data-name="${esc(c.name)}">停止</button>`
      : `<button class="btn btn-sm btn-primary" data-act="dk" data-op="start" data-name="${esc(c.name)}">启动</button>`}
          </td>
        </tr>`).join('') || '<tr><td colspan="7" class="empty">还没有容器</td></tr>'}
        </tbody></table>` : ''}
      ${S.dockerTab === 'images' ? `
        <table class="tb"><thead><tr><th>仓库</th><th>标签</th><th>ID</th><th class="num">大小</th><th>创建</th></tr></thead><tbody>
        ${(d.images || []).map((i) => `<tr><td>${esc(i.repo)}</td><td><span class="chip plain">${esc(i.tag)}</span></td>
          <td class="mono tiny">${esc(i.id)}</td><td class="num">${esc(i.size)}</td><td class="tiny muted">${esc(i.created)}</td></tr>`).join('')}
        </tbody></table>` : ''}
      ${S.dockerTab === 'networks' ? `
        <table class="tb"><thead><tr><th>名称</th><th>驱动</th><th>范围</th></tr></thead><tbody>
        ${(d.networks || []).map((n) => `<tr><td class="mono">${esc(n.name)}</td><td>${esc(n.driver)}</td><td class="tiny muted">${esc(n.scope)}</td></tr>`).join('')}
        </tbody></table>` : ''}
      ${S.dockerTab === 'volumes' ? `
        <table class="tb"><thead><tr><th>名称</th><th>驱动</th><th>挂载点</th></tr></thead><tbody>
        ${(d.volumes || []).map((v) => `<tr><td class="mono">${esc(v.name)}</td><td>${esc(v.driver)}</td><td class="tiny muted mono">${esc(v.mount || '—')}</td></tr>`).join('')}
        </tbody></table>` : ''}
    </div></div>`;
}

/* ---------------- 快捷桌面 ---------------- */
PAGES.quickdesk = async (view) => {
  const d = await api('/api/apps');
  const ip = (S.data.home && S.data.home.net && S.data.home.net.ifaces[0] && S.data.home.net.ifaces[0].ip) || location.hostname;
  view.innerHTML = pageHead('快捷桌面', '这台机器上所有能点开的应用入口', '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="tiny muted" style="margin-bottom:12px">飞牛桌面 http://${esc(ip)}:5666 · 共 ${d.total} 个应用，${d.running} 个已运行</div>
      <div class="app-grid">
        ${(d.apps || []).map((a) => `
          <div class="app-card">
            <img class="app-ico" src="${esc(a.icon || 'assets/logo.png')}" alt="${esc(a.title)}" onerror="this.src='assets/logo.png'">
            <div class="grow">
              <div class="row between"><span class="app-t">${esc(a.title)}</span>
                <span class="chip ${a.running ? 'ok' : 'plain'}">${a.running ? '运行中' : '未运行'}</span></div>
              <div class="app-d">${esc(a.desc || a.name)}</div>
              <div class="row between" style="margin-top:6px">
                <span class="tiny muted">v${esc(a.version || '—')}</span>
                ${a.url ? `<a class="btn btn-sm" href="${esc(a.url)}" target="_blank" rel="noopener">打开 ${ico('external', 12)}</a>` : ''}
              </div>
            </div>
          </div>`).join('')}
      </div>
    </div></div>`;
};

/* ---------------- 应用商店 ---------------- */
PAGES.apps = async (view) => {
  const d = await api('/api/apps');
  view.innerHTML = pageHead('应用商店', '已安装的飞牛应用（来自 /var/apps）', '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="stat-grid" style="margin-bottom:14px">
        ${statCard('已安装', String(d.total), '个', '来自 /var/apps', 'store')}
        ${statCard('运行中', String(d.running), '个', '有端口或 socket 在监听', 'play')}
      </div>
      <div class="app-grid">
        ${(d.apps || []).map((a) => `
          <div class="app-card">
            <img class="app-ico" src="${esc(a.icon || 'assets/logo.png')}" alt="" onerror="this.src='assets/logo.png'">
            <div class="grow">
              <div class="row between"><span class="app-t">${esc(a.title)}</span><span class="tiny muted">v${esc(a.version)}</span></div>
              <div class="app-d">${esc(a.desc || '')}</div>
              <div class="row between" style="margin-top:6px">
                <span class="chip plain">${esc(a.maintainer || '未知作者')}</span>
                <span class="tiny muted mono">${esc(a.name)}</span>
              </div>
            </div>
          </div>`).join('')}
      </div>
    </div></div>`;
};

/* ---------------- 系统清理 ---------------- */
PAGES.cleanup = async (view) => {
  const scan = async () => {
    const d = await api('/api/cleanup/scan');
    S.data.clean = d;
    drawCleanup(d);
  };
  view.innerHTML = pageHead('系统清理', '缓存、日志、临时文件与 Docker 垃圾', '') + '<div id="clBody"><div class="card"><div class="empty">正在扫描…</div></div></div>';
  await scan();
};

function drawCleanup(d) {
  const box = $('#clBody');
  if (!box) return;
  const items = d.items || [];
  const sel = Object.keys(S.cleanSel).filter((k) => S.cleanSel[k]);
  const selSize = items.filter((i) => S.cleanSel[i.id]).reduce((a, b) => a + b.size, 0);
  box.innerHTML = `
    <div class="stat-grid sec">
      ${statCard('可清理', fmtBytes(d.total), '', items.filter((i) => i.safe).length + ' 项安全可删', 'trash')}
      ${statCard('已选', fmtBytes(selSize), '', sel.length + ' 项', 'check')}
      ${statCard('扫描时间', new Date(d.time * 1000).toLocaleTimeString('zh-CN'), '', '扫描耗时不到 2 秒', 'clock')}
    </div>
    <div class="card sec">
      <div class="row between" style="margin-bottom:12px">
        <b style="font-size:14px">清理项</b>
        <div class="row">
          <button class="btn btn-sm" data-act="clean-scan">${ico('refresh', 13)}重新扫描</button>
          <button class="btn btn-sm btn-primary" data-act="clean-run" ${sel.length ? '' : 'disabled'}>清理选中 ${sel.length ? '(' + fmtBytes(selSize) + ')' : ''}</button>
        </div>
      </div>
      ${items.length ? items.map((i) => `
        <div class="ck-item" style="margin-bottom:8px">
          <input type="checkbox" data-act="clean-sel" data-id="${esc(i.id)}" ${S.cleanSel[i.id] ? 'checked' : ''} style="margin-top:4px">
          <div class="grow">
            <div class="row between"><span class="ck-name">${esc(i.name)} <span class="chip ${i.safe ? 'ok' : 'warn'}">${i.safe ? '安全' : '谨慎'}</span></span>
              <span class="chip plain">${fmtBytes(i.size)}${i.count > 1 ? ' · ' + i.count + ' 个' : ''}</span></div>
            <div class="ck-desc">${esc(i.desc)} · <span class="muted">${esc(i.hint)}</span></div>
          </div>
        </div>`).join('') : '<div class="empty">很干净，没有可以清理的东西</div>'}
      ${sel.length ? `<div class="row" style="margin-top:6px"><span class="tiny muted">已选择 ${sel.length} 项，预计释放 ${fmtBytes(selSize)}</span></div>` : ''}
    </div>`;
}

/* ---------------- 空间分析 ---------------- */
PAGES.space = async (view) => {
  const load = async (path) => {
    S.spacePath = path || S.spacePath;
    const d = await api('/api/space?path=' + encodeURIComponent(S.spacePath));
    S.data.space = d;
    drawSpace(d);
  };
  view.innerHTML = pageHead('空间分析', '谁占地方、能删什么，一层层点下去', '') + '<div id="spBody"><div class="card"><div class="empty">正在统计目录大小…</div></div></div>';
  await load(S.spacePath);
};

function drawSpace(d) {
  const box = $('#spBody');
  if (!box) return;
  const parts = d.path.split('/').filter(Boolean);
  const crumbs = ['<span class="chip plain" data-act="space-go" data-path="/vol1">vol1</span>']
    .concat(parts.slice(1).map((p, i) => `<span class="chip plain" data-act="space-go" data-path="/${parts.slice(0, i + 2).join('/')}">${esc(p)}</span>`));
  box.innerHTML = `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="row wrap" style="gap:6px;margin-bottom:14px">
        ${d.path !== '/vol1' ? `<button class="btn btn-sm" data-act="space-go" data-path="${esc(d.path.replace(/\/[^/]+$/, '') || '/vol1')}">${ico('right', 12)}上一级</button>` : ''}
        ${crumbs.join('<span class="muted">/</span>')}
        <span class="grow"></span>
        <span class="tiny muted">合计 ${fmtBytes(d.total)} · 用时 ${esc(d.elapsed || '')}</span>
      </div>
      ${d.error ? `<div class="chip danger">${esc(d.error)}</div>` : ''}
      <table class="tb"><thead><tr><th>名称</th><th class="num">大小</th><th>占比</th></tr></thead><tbody>
        ${(d.entries || []).map((e) => {
    const p = d.total ? (e.size / d.total) * 100 : 0;
    return `<tr ${e.is_dir ? `style="cursor:pointer" data-act="space-go" data-path="${esc(e.path)}"` : ''}>
            <td>${e.is_dir ? ico('folder', 14) : ico('file', 14)} <b style="font-weight:500">${esc(e.name)}</b></td>
            <td class="num">${fmtBytes(e.size)}</td>
            <td style="width:45%"><div class="bar ${p > 40 ? 'warn' : ''}"><i style="width:${clamp(p, 0, 100)}%"></i></div></td>
          </tr>`;
  }).join('') || '<tr><td colspan="3" class="empty">空目录</td></tr>'}
      </tbody></table>
      ${(d.big || []).length ? `<div style="margin-top:18px">
        <div class="row between" style="margin-bottom:8px"><b style="font-size:13.5px">大文件（超过 200MB）</b><span class="tiny muted">点文件名可复制路径</span></div>
        ${(d.big || []).map((f) => `<div class="fs-row" style="padding:9px 0">
          <div class="row between"><span class="ellip" title="${esc(f.path)}">${ico('file', 13)} ${esc(f.name)}</span>
            <span class="tiny muted nowrap">${fmtBytes(f.size)}</span></div>
          <div class="fs-foot"><span class="mono">${esc(f.path)}</span></div>
        </div>`).join('')}
      </div>` : ''}
    </div></div>`;
}

/* ---------------- 访问总览 ---------------- */
PAGES.remote = async (view) => {
  const d = await api('/api/remote');
  S.data.remote = d;
  const certs = d.certs || [];
  const soon = certs.filter((c) => c.days < 14).length;
  view.innerHTML = pageHead('访问总览', '从外面怎么进来：公网 IP、域名、证书、穿透', '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="stat-grid">
        ${statCard('公网 IP', d.public_ip || '未获取', '', d.ipv6 ? 'IPv6 ' + d.ipv6.slice(0, 18) + '…' : '没有 IPv6 地址', 'globe')}
        ${statCard('域名解析', String((d.ddns_domains || []).length), '个域名', (d.ddns_domains || [])[0] || '未配置 DDNS', 'link')}
        ${statCard('证书', String(certs.length), '张', soon ? soon + ' 张 14 天内到期' : '都没有临期', 'key')}
        ${statCard('Web 端口', (d.port80 ? '80 ' : '') + (d.port443 ? '443' : '') || '未监听', '', d.port443 ? 'HTTPS 可用' : '只有 HTTP', 'lock')}
      </div>
      <div class="grid" style="grid-template-columns:repeat(auto-fill,minmax(280px,1fr));margin-top:14px">
        ${(d.tools || []).map((t) => `
          <div class="card" style="margin:0">
            <div class="row between"><div class="row">${ico(t.kind === 'tunnel' ? 'tunnel' : t.kind === 'ddns' ? 'link' : 'layers', 14)}<b style="font-size:13.5px">${esc(t.name)}</b></div>
              <span class="chip ${t.running ? 'ok' : 'plain'}">${t.running ? '运行中' : '未启用'}</span></div>
            <div class="tiny muted" style="margin-top:6px">${t.running ? '进程 ' + esc(t.detail) : '没有检测到这个服务的进程'}</div>
            <button class="btn btn-sm" style="margin-top:10px" data-act="nav" data-page="${t.kind === 'ddns' ? 'cert' : 'proxy'}">去配置</button>
          </div>`).join('')}
      </div>
      <div class="card" style="margin-top:14px">
        <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">本机入口</b><span class="tiny muted">局域网内可直接访问</span></div>
        ${(d.self_urls || []).map((u) => kvRow(u.label, `<a class="mono" href="${esc(u.url)}" target="_blank" rel="noopener">${esc(u.url)}</a>`)).join('')}
        ${kvRow('主机名', esc(d.hostname))}
        ${kvRow('默认网关', esc(d.gateway))}
        ${kvRow('DNS', esc((d.dns || []).join(', ') || '—'))}
      </div>
    </div></div>`;
};

/* ---------------- 公网直连 ---------------- */
PAGES.cert = async (view) => {
  const d = S.data.remote || await api('/api/remote');
  S.data.remote = d;
  const certs = d.certs || [];
  view.innerHTML = pageHead('公网直连', '域名解析 → 证书 → 反向代理，三步走', '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="row wrap" style="gap:8px;margin-bottom:16px">
        ${['1 域名解析', '2 证书管理', '3 反向代理'].map((s, i) => `<span class="chip ${i === 0 && !d.ddns_domains.length ? 'warn' : 'ok'}">${s}</span>`).join('')}
      </div>
      <div class="card" style="margin:0">
        <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">证书</b><span class="tiny muted">${certs.length} 张</span></div>
        ${certs.length ? `<table class="tb"><thead><tr><th>名称</th><th>域名</th><th>签发者</th><th>到期</th><th class="num">剩余</th></tr></thead><tbody>
          ${certs.map((c) => `<tr><td>${esc(c.name)}</td><td class="mono">${esc(c.subject)}</td><td class="tiny muted">${esc(c.issuer)}</td>
            <td class="tiny">${fmtTime(c.not_after)}</td>
            <td class="num"><span class="chip ${c.level === 'ok' ? 'ok' : c.level === 'warn' ? 'warn' : 'danger'}">${c.days} 天</span></td></tr>`).join('')}
        </tbody></table>` : '<div class="empty">还没有检测到证书文件。把证书放到 /usr/trim/etc/ssl 下即可自动识别。</div>'}
      </div>
      <div class="card" style="margin-top:12px">
        <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">公网可达性</b></div>
        ${kvRow('公网 IP', `<span class="mono">${esc(d.public_ip || '未获取')}</span>`)}
        ${kvRow('80 端口', d.port80 ? '<span class="chip ok">已监听</span>' : '<span class="chip plain">未监听</span>')}
        ${kvRow('443 端口', d.port443 ? '<span class="chip ok">已监听</span>' : '<span class="chip plain">未监听</span>')}
        ${kvRow('DDNS 域名', esc((d.ddns_domains || []).join(', ') || '未配置'))}
        <div class="tiny muted" style="margin-top:10px">没开公网也不用急：内网穿透那条路同样能把服务暴露出去，见「内网穿透」。</div>
      </div>
    </div></div>`;
};

/* ---------------- 内网穿透 ---------------- */
PAGES.proxy = async (view) => {
  const d = S.data.remote || await api('/api/remote');
  S.data.remote = d;
  const tunnels = (d.tools || []).filter((t) => t.kind === 'tunnel');
  view.innerHTML = pageHead('内网穿透', '没有公网 IP 时，用隧道把服务带出去', '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="grid" style="grid-template-columns:repeat(auto-fill,minmax(340px,1fr))">
        ${tunnels.map((t) => `
          <div class="card" style="margin:0">
            <div class="row between"><div class="row">${ico('tunnel', 15)}<b style="font-size:14px">${esc(t.name)}</b></div>
              <span class="chip ${t.running ? 'ok' : 'plain'}">${t.running ? '运行中' : '未启用'}</span></div>
            <div class="tiny muted" style="margin-top:8px;line-height:1.7">
              ${t.running ? '检测到进程 ' + esc(t.detail) + '，隧道已在后台运行。' : '没有检测到 ' + esc(t.name) + ' 的进程。可以在应用中心安装对应应用，或直接用 Docker 起一个容器。'}
            </div>
          </div>`).join('')}
      </div>
      <div class="card" style="margin-top:14px">
        <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">穿透前先确认</b></div>
        ${kvRow('公网 IP', esc(d.public_ip || '未获取'))}
        ${kvRow('已装 DDNS 客户端', (d.tools || []).find((t) => t.kind === 'ddns' && t.running) ? '<span class="chip ok">是</span>' : '<span class="chip plain">否</span>')}
        ${kvRow('反向代理', (d.tools || []).find((t) => t.kind === 'proxy' && t.running) ? '<span class="chip ok">运行中</span>' : '<span class="chip plain">未运行</span>')}
        <div class="tiny muted" style="margin-top:10px">隧道会把内网端口暴露到公网，务必给要暴露的服务加密码，并只开必要的端口。</div>
      </div>
    </div></div>`;
};

/* ---------------- 软件设置 ---------------- */
PAGES.settings = async (view) => {
  const d = await api('/api/settings');
  S.settings = d.settings;
  const s = d.settings;
  const locked = ['home', 'settings', 'about'];
  view.innerHTML = pageHead('软件设置', `当前版本 v${d.version} · 构建 ${d.build}`, '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="card" style="margin:0">
        <b style="font-size:14px">刷新与告警</b>
        <div style="margin-top:10px">
          <div class="kv"><span class="k">首页刷新间隔</span><span class="v"><input class="inp" id="setRefresh" type="number" min="2" max="60" value="${s.refresh_sec}" style="width:80px"> 秒</span></div>
          <div class="kv"><span class="k">温度告警阈值</span><span class="v"><input class="inp" id="setTemp" type="number" min="40" max="95" value="${s.temp_warn}" style="width:80px"> ℃</span></div>
          <div class="kv"><span class="k">存储告警阈值</span><span class="v"><input class="inp" id="setDisk" type="number" min="50" max="99" value="${s.disk_warn}" style="width:80px"> %</span></div>
          <div class="kv"><span class="k">内存告警阈值</span><span class="v"><input class="inp" id="setMem" type="number" min="50" max="99" value="${s.mem_warn}" style="width:80px"> %</span></div>
          <div class="kv"><span class="k">启用异常通知</span><span class="v"><span class="switch ${s.notify_on ? 'on' : ''}" data-act="set-toggle" data-key="notify_on"></span></span></div>
        </div>
      </div>
      <div class="card" style="margin-top:12px">
        <b style="font-size:14px">左侧菜单显示哪些</b>
        <div class="tiny muted" style="margin-top:4px">首页、软件设置、关于产品固定显示</div>
        <div class="row wrap" style="gap:8px;margin-top:12px">
          ${NAV_FLAT.map((n) => `
            <label class="chip ${locked.includes(n.id) ? 'plain' : (s.nav_hidden || []).includes(n.id) ? '' : 'brand'}" style="height:28px;line-height:26px;cursor:pointer;padding:0 10px">
              <input type="checkbox" data-act="set-nav" data-id="${n.id}" ${locked.includes(n.id) || !(s.nav_hidden || []).includes(n.id) ? 'checked' : ''} ${locked.includes(n.id) ? 'disabled' : ''} style="margin-right:4px">
              ${n.name}
            </label>`).join('')}
        </div>
      </div>
      <div class="card" style="margin-top:12px">
        <b style="font-size:14px">数据目录</b>
        <div class="tiny muted mono" style="margin-top:6px">${esc(d.data_dir)}</div>
        <div class="tiny muted" style="margin-top:4px">设置、体检报告、通知记录都存在这里，卸载应用不会删除（方便重装后保留历史）。</div>
      </div>
      <div class="row" style="margin-top:14px;justify-content:flex-end;gap:8px">
        <button class="btn" data-act="set-reload">放弃修改</button>
        <button class="btn btn-primary" data-act="set-save">保存设置</button>
      </div>
    </div></div>`;
};

/* ---------------- 关于 ---------------- */
PAGES.about = async (view) => {
  const d = await api('/api/about');
  view.innerHTML = pageHead('关于产品', '飞牛面板 · 飞牛 fnOS 系统管家', '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="row" style="gap:16px;align-items:flex-start">
        <img src="assets/logo.png" style="width:64px;height:64px;border-radius:16px" alt="">
        <div>
          <div style="font-size:17px;font-weight:600">飞牛面板 <span class="chip brand">v${esc(d.version)}</span></div>
          <div class="tiny muted" style="margin-top:6px;line-height:1.7;max-width:620px">
            飞牛面板是给飞牛 fnOS 做的一站式系统管家：把温度、内存、存储、进程、Docker、端口这些零散信息收在一屏里，
            顺带把体检、清理、空间分析这些“平时想不起来做”的事变成一键操作。全部数据来自本机，不外传。
          </div>
        </div>
      </div>
      <div class="card" style="margin-top:16px">
        ${kvRow('应用 ID', '<span class="mono">com.yi.xiaofeiniu</span>')}
        ${kvRow('版本', 'v' + esc(d.version) + ' · 构建 ' + esc(d.build))}
        ${kvRow('安装时间', esc(d.installed || '—'))}
        ${kvRow('主机', esc(d.host) + ' · ' + esc(d.arch))}
        ${kvRow('系统', esc(d.os) + ' · 内核 ' + esc(d.kernel))}
        ${kvRow('硬件', d.cores + ' 核 · ' + esc(d.mem) + ' 内存')}
        ${kvRow('运行时长', esc(d.uptime))}
        ${kvRow('数据目录', '<span class="mono tiny">' + esc(d.data_dir) + '</span>')}
      </div>
      <div class="card" style="margin-top:12px">
        <b style="font-size:14px">更新记录</b>
        <div class="tiny muted" style="margin-top:8px;line-height:1.9">
          <b style="color:var(--text-2)">v1.0.0</b> · 首个版本：首页总览、一键体检、威胁防护、网络连接/工具、服务进程、通知中心、
          硬盘存储、硬件信息、Docker、快捷桌面、应用商店、系统清理、空间分析、访问总览/公网直连/内网穿透、软件设置。
        </div>
      </div>
    </div></div>`;
};

/* ---------------- 事件 ---------------- */
document.addEventListener('click', async (e) => {
  const t = e.target.closest('[data-act]');
  if (!t) return;
  const act = t.dataset.act;

  if (act === 'nav') { go(t.dataset.page); return; }
  if (act === 'reload') { render(); return; }
  if (act === 'askai') { toast('AI 助手还在路上，先在体检页看结论吧'); return; }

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
    downloadText('飞牛面板-体检验收报告-' + day + '.md', ckReportText(S.checkup));
    toast('报告已生成，检查下载目录');
    return;
  }
  if (act === 'ck-ai') {
    if (!S.checkup) { toast('先体检一次'); return; }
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

  if (act === 'disk-tab') { S.diskTab = t.dataset.tab; render(); return; }
  if (act === 'docker-tab') { S.dockerTab = t.dataset.tab; render(); return; }
  if (act === 'notify-filter') { S.notifyFilter = t.dataset.f; render(); return; }
  if (act === 'notify-read') {
    await api('/api/notify/read?id=' + encodeURIComponent(t.dataset.id), { method: 'POST' });
    render();
    return;
  }
  if (act === 'notify-read-all') {
    await api('/api/notify/read?all=1', { method: 'POST' });
    toast('已全部标为已读');
    render();
    return;
  }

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

  if (act === 'clean-scan') { render(); return; }
  if (act === 'clean-run') {
    const ids = Object.keys(S.cleanSel).filter((k) => S.cleanSel[k]);
    if (!ids.length) return;
    if (!confirm('将清理 ' + ids.length + ' 项内容，确定继续？')) return;
    try {
      const r = await api('/api/cleanup/run?ids=' + encodeURIComponent(ids.join(',')), { method: 'POST' });
      S.cleanSel = {};
      toast('清理完成，释放 ' + fmtBytes(r.freed));
      modal('清理结果', `<div class="pre">${esc((r.logs || []).join('\n'))}</div>`);
      render();
    } catch (err) { toast('清理失败：' + err.message); }
    return;
  }

  if (act === 'space-go') {
    const p = t.dataset.path;
    if (!p) return;
    S.spacePath = p;
    render();
    return;
  }

  if (act === 'set-toggle') {
    t.classList.toggle('on');
    return;
  }
  if (act === 'set-save') {
    const hidden = Array.from(document.querySelectorAll('[data-act="set-nav"]'))
      .filter((x) => !x.checked && !x.disabled).map((x) => x.dataset.id);
    const body = {
      nav_hidden: hidden,
      refresh_sec: Number(($('#setRefresh') || {}).value || 5),
      temp_warn: Number(($('#setTemp') || {}).value || 70),
      disk_warn: Number(($('#setDisk') || {}).value || 85),
      mem_warn: Number(($('#setMem') || {}).value || 85),
      notify_on: !!document.querySelector('[data-act="set-toggle"]').classList.contains('on'),
    };
    try {
      await api('/api/settings/save', { method: 'POST', body: JSON.stringify(body) });
      S.settings = body;
      toast('设置已保存');
      renderNav();
    } catch (err) { toast('保存失败：' + err.message); }
    return;
  }
  if (act === 'set-reload') { render(); return; }
});

document.addEventListener('change', async (e) => {
  const only = e.target.closest('[data-act="ck-only"]');
  if (only) { S.ckOnly = only.checked; drawCheckup(S.checkup, S.ckHistory || []); return; }
  const t = e.target.closest('[data-act="clean-sel"]');
  if (t) { S.cleanSel[t.dataset.id] = t.checked; drawCleanup(S.data.clean); }
});

// 体检结论的本地解读：不联网、不外传，按评分和问题项拼一段人话
function ckAiText(rep) {
  const out = [];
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
  if (p !== S.page) { S.page = p; renderNav(); render(); }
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
(async function boot() {
  try {
    const s = await api('/api/settings');
    S.settings = s.settings;
    $('#ver').textContent = 'v' + s.version;
  } catch (e) { /* 首次启动可能还没有设置 */ }
  S.page = pageFromHash();
  renderNav();
  render();
  setInterval(() => {
    if (S.page === 'home') loadHomeEvents().catch(() => {});
  }, 30000);
})();

/* ---------------- 监控大屏 ---------------- */
PAGES.screen = async (view) => {
  const draw = (d) => {
    const mem = d.mem, cpu = d.cpu;
    const disks = (d.disks || []).filter((x) => x.mount !== '/boot');
    const worst = disks.slice().sort((a, b) => b.percent - a.percent)[0] || { percent: 0, mount: '—', used: 0, total: 0 };
    const hist = (d.history || []).slice(-40);
    const maxv = Math.max(1, ...hist.map((x) => x.cpu));
    document.body.classList.add('on-screen');
    view.innerHTML = `
      <div class="screen">
        <div class="screen-h"><b>${esc(d.host.hostname)}</b><span>${esc(d.host.os)} · 内核 ${esc(d.host.kernel)} · 已运行 ${esc(d.host.uptime)}</span>
          <span style="margin-left:auto">${new Date().toLocaleTimeString('zh-CN')}</span></div>
        <div class="screen-grid">
          <div class="screen-cell"><div class="screen-k">CPU 占用</div>
            <div class="screen-v">${cpu.percent.toFixed(1)}<small>%</small></div>
            <div class="screen-bar"><i style="width:${clamp(cpu.percent, 0, 100)}%"></i></div>
            <div class="screen-f">${esc(cpu.model || '')} · ${cpu.cores} 核 · 负载 ${(d.load || [0])[0]}</div></div>
          <div class="screen-cell"><div class="screen-k">内存</div>
            <div class="screen-v">${mem.percent.toFixed(1)}<small>%</small></div>
            <div class="screen-bar"><i style="width:${clamp(mem.percent, 0, 100)}%"></i></div>
            <div class="screen-f">${fmtBytes(mem.used)} / ${fmtBytes(mem.total)}</div></div>
          <div class="screen-cell"><div class="screen-k">存储 ${esc(worst.mount)}</div>
            <div class="screen-v">${worst.percent.toFixed(0)}<small>%</small></div>
            <div class="screen-bar"><i style="width:${clamp(worst.percent, 0, 100)}%"></i></div>
            <div class="screen-f">${fmtBytes(worst.used)} / ${fmtBytes(worst.total)}</div></div>
          <div class="screen-cell"><div class="screen-k">网络</div>
            <div class="screen-v">${fmtBytes(d.net.rx).replace(' ', '')}<small>/s</small></div>
            <div class="screen-f">上行 ${fmtRate(d.net.tx)} · 温度 ${(d.temp || 0).toFixed(1)}℃</div>
            <div class="screen-f">Docker ${(d.docker || {}).running || 0}/${(d.docker || {}).total || 0} 容器运行中</div></div>
        </div>
        <div class="screen-cell" style="flex:1 1 auto;min-height:0">
          <div class="screen-k">CPU 趋势（最近 80 秒）</div>
          <div class="screen-line">${hist.map((h) => `<i style="height:${Math.max(2, (h.cpu / maxv) * 100)}%"></i>`).join('')}</div>
        </div>
      </div>`;
  };
  await draw(await api('/api/overview'));
  S.timer = setInterval(async () => {
    if (view.dataset.page !== 'screen') return;
    const d = await api('/api/overview').catch(() => null);
    if (!d || view.dataset.page !== 'screen') return;
    draw(d);
  }, 3000);
};
