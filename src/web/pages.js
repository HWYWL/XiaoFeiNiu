/* 飞牛面板 · 各功能页面 */
'use strict';

/* ---------------- 一键体检 ---------------- */
const CK_ACTS = () =>
  '<button class="btn btn-sm" data-act="ck-ai">' + ico('spark', 13) + '让 AI 解读</button>' +
  '<button class="btn btn-sm" data-act="ck-report">' + ico('file', 13) + '生成验收报告</button>' +
  '<button class="btn btn-primary" data-act="checkup-run" id="ckRun">' + ico('play', 13) + '开始体检</button>';

PAGES.checkup = async (view) => {
  view.innerHTML = pageHead('一键体检', '正在读取上次体检结果…', CK_ACTS()) +
    '<div id="ckBody"><div class="card"><div class="empty">正在读取上次体检结果…</div></div></div>';
  const d = await api('/api/checkup');
  if (view.dataset.page !== 'checkup') return;
  S.checkup = d.report;
  S.ckHistory = d.history || [];
  if (S.ckOnly == null) S.ckOnly = true;
  drawCheckup(d.report, d.history || []);
};

function ckStatColor(status) {
  return status === 'pass' ? 'var(--success)' : status === 'warn' ? 'var(--warn)' : 'var(--brand)';
}

function ckStatText(g) {
  if (g.status === 'pass') return '全部通过';
  const warn = g.issues.filter((i) => i.level !== 'info').length;
  if (warn) return '需关注';
  return g.issues.length + ' 项提示';
}

function ckRing(score, color) {
  const C = 2 * Math.PI * 34;
  const len = (C * clamp(score, 0, 100)) / 100;
  return `<div class="ck-ring">
    <svg viewBox="0 0 80 80" width="94" height="94" aria-hidden="true">
      <circle cx="40" cy="40" r="34" fill="none" stroke="#eef0f4" stroke-width="6"/>
      <circle cx="40" cy="40" r="34" fill="none" stroke="${color}" stroke-width="6" stroke-linecap="round"
        stroke-dasharray="${len.toFixed(1)} ${(C - len).toFixed(1)}" transform="rotate(-90 40 40)"/>
    </svg>
    <div class="ck-ring-in"><div class="ck-ring-num"><span>${score}</span><small>分</small></div></div>
  </div>`;
}

function drawCheckup(rep, history) {
  const box = $('#ckBody');
  if (!box) return;
  const sub = document.querySelector('.sf-bar .sf-11');
  if (!rep) {
    if (sub) sub.textContent = '还没有体检记录';
    box.innerHTML = '<div class="card"><div class="empty" style="padding:64px 0;line-height:2">还没有体检过' +
      '<br><span class="tiny muted">点右上角「开始体检」，会检查硬盘、系统、安全、数据与应用五个方面</span></div></div>';
    return;
  }
  if (sub) sub.textContent = '上次检查 ' + fmtTime(rep.time) + ' · ' + rep.checks + ' 项检查';

  const color = rep.level === 'pass' ? 'var(--success)' : rep.level === 'warn' ? 'var(--warn)' : 'var(--danger)';
  const focus = rep.focus || [];
  const groups = rep.groups || [];

  box.innerHTML = `
    <div class="ck-summary">
      <div class="ck-summary-l">${ckRing(rep.score, color)}<div class="ck-ring-lv" style="color:${color}">${esc(rep.level_text)}</div></div>
      <div class="ck-summary-r">
        <div class="ck-sum-title">${rep.warns ? '需要关注 ' + rep.warns + ' 项' : '没有需要关注的问题'}</div>
        <div class="ck-sum-sub">共 ${rep.checks} 项检查 · ${rep.warns} 项关注 · ${rep.infos} 项提示</div>
        <div class="ck-chips">${focus.map((i) =>
          `<span class="ck-chip ${i.level}"><i></i>${esc(i.name)}</span>`).join('')}</div>
      </div>
    </div>

    <div class="ck-grid">
      ${groups.map((g) => `
        <div class="ck-card">
          <div class="ck-card-h">
            <span class="ck-card-ic" style="color:${ckStatColor(g.status)}">${ico(g.icon === 'grid' ? 'grid' : g.icon, 14)}</span>
            <span class="ck-card-name">${esc(g.name)}</span>
            <span class="ck-card-st" style="color:${ckStatColor(g.status)}">${ckStatText(g)}</span>
          </div>
          <div class="ck-card-score" style="color:${g.status === 'pass' ? 'var(--text)' : ckStatColor(g.status)}">${g.score}</div>
          <div class="ck-bar"><i style="width:${g.score}%;background:${ckStatColor(g.status)}"></i></div>
          <div class="ck-card-note">${esc(g.status === 'pass' ? '全部通过' : (g.note || ''))}</div>
        </div>`).join('')}
    </div>

    <div class="ck-sheet">
    <div class="ck-panel">
      <div class="ck-panel-h">
        <div class="ck-panel-ht">${ico('checkup', 14)}<b>检查明细</b><span class="ck-panel-sub">按项目分组，只展示要点</span></div>
        <label class="ck-switch"><input type="checkbox" id="ckOnly" data-act="ck-only"${S.ckOnly ? ' checked' : ''}><span>只看有问题的</span></label>
      </div>
      <div class="ck-groups">${drawCkGroups(groups)}</div>
    </div>

    ${(rep.fixes || 0) > 0 ? `<div class="ck-panel">
      <div class="ck-panel-h">
        <div class="ck-panel-ht">${ico('bolt', 14)}<b>可以顺手处理的 ${rep.fixes} 项</b><span class="ck-panel-sub">都不会自动执行，点一下才动，每项只要顺手的一条</span></div>
        <button class="btn btn-primary btn-sm" data-act="ck-plan">查看处理方式</button>
      </div>
      <div class="ck-groups">${drawCkTodo(groups)}</div>
    </div>` : ''}

    <div class="ck-panel">
      <div class="ck-panel-h">
        <div class="ck-panel-ht">${ico('chart', 14)}<b>体检分数趋势</b><span class="ck-panel-sub">两次体检就能看到变化，每天跑一次最直观</span></div>
      </div>
      <div class="ck-trend">${ckTrend(history)}</div>
    </div>

    <div class="ck-panel">
      <div class="ck-panel-h">
        <div class="ck-panel-ht">${ico('info', 14)}<b>环境体检</b><span class="ck-panel-sub">体检结果对不对，用这条数据做校验</span></div>
        <button class="btn btn-sm" data-act="ck-env" id="ckEnvBtn">展开</button>
      </div>
      <div id="ckEnv" hidden class="ck-env"></div>
    </div>
    </div>`;
}

function drawCkGroups(groups) {
  // 只列有可展示项的组；开关打开时连提示项一起过滤掉，全通过的组不再占位
  const rows = [];
  for (const g of groups) {
    const list = (g.issues || []).filter((i) => !S.ckOnly || i.level !== 'info');
    if (list.length) rows.push({ g, list });
    else if (!S.ckOnly) rows.push({ g, list: [] });
  }
  if (!rows.length) return '<div class="ck-row ck-row-empty">当前没有需要关注的项</div>';

  return rows.map(({ g, list }) => {
    const folded = (S.ckFold || {})[g.key];
    const nWarn = list.filter((i) => i.level !== 'info').length;
    const nInfo = list.length - nWarn;
    const tags = (nWarn ? `<span class="ck-tag warn">${nWarn} 项关注</span>` : '') +
      (nInfo ? `<span class="ck-tag info">${nInfo} 项提示</span>` : '');
    return `<div class="ck-group">
      <div class="ck-group-h" data-act="ck-toggle" data-key="${g.key}">
        <span class="ck-g-ic" style="color:${ckStatColor(g.status)}">${ico(g.icon, 14)}</span>
        <b>${esc(g.name)}</b>${tags}
        <span class="grow"></span>
        <span class="ck-fold">${folded ? '展开' : '收起'} ${folded ? ico('down', 12) : ico('up', 12)}</span>
      </div>
      ${folded ? '' : `<div class="ck-group-body">${list.length ? list.map((i) => `
        <div class="ck-row">
          <span class="ck-dot ${i.level}"></span>
          <div class="grow"><div class="ck-row-t">${esc(i.name)}</div>
          <div class="ck-row-d">${esc(i.desc)}</div></div>
          ${i.page ? `<span class="ck-go" data-act="nav" data-page="${i.page}">前往：</span>` : ''}
        </div>`).join('') : '<div class="ck-row ck-row-empty">这一组全部通过</div>'}</div>`}
    </div>`;
  }).join('');
}

function drawCkTodo(groups) {
  const rows = [];
  for (const g of groups) for (const i of (g.issues || [])) if (i.level !== 'info' && i.page) rows.push({ g, i });
  return rows.slice(0, 4).map(({ g, i }) => `
    <div class="ck-row">
      <span class="ck-dot ${i.level}"></span>
      <div class="grow"><div class="ck-row-t">${esc(i.name)}</div>
      <div class="ck-row-d">${esc(g.name)} · ${esc(i.desc)}</div></div>
      <span class="ck-go" data-act="nav" data-page="${i.page}">前往处理：</span>
    </div>`).join('') || '<div class="ck-row ck-row-empty">没有可以顺手处理的项</div>';
}

function ckTrend(history) {
  const list = (history || []).slice(0, 14).reverse();
  if (list.length < 2) {
    return '<div class="ck-trend-empty">再体检一次就能连成线<br><span class="tiny muted">每天只跑一次，明天再来就能看到走向</span></div>';
  }
  const w = 860, h = 120, pad = 10;
  const scores = list.map((x) => x.score);
  const lo = Math.max(0, Math.min.apply(null, scores) - 3);
  const hi = Math.min(100, Math.max.apply(null, scores) + 3);
  const span = Math.max(1, hi - lo);
  const pt = list.map((x, i) => [
    pad + (i * (w - pad * 2)) / (list.length - 1),
    h - pad - ((x.score - lo) / span) * (h - pad * 2),
  ]);
  const line = pt.map((p, i) => (i ? 'L' : 'M') + p[0].toFixed(1) + ' ' + p[1].toFixed(1)).join(' ');
  const area = line + ' L' + pt[pt.length - 1][0].toFixed(1) + ' ' + (h - pad) + ' L' + pt[0][0].toFixed(1) + ' ' + (h - pad) + ' Z';
  return `<svg viewBox="0 0 ${w} ${h}" preserveAspectRatio="none" class="ck-trend-svg">
    <path d="${area}" fill="var(--brand)" opacity="0.07"/>
    <path d="${line}" fill="none" stroke="var(--brand)" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/>
    ${pt.map((p, i) => `<circle cx="${p[0].toFixed(1)}" cy="${p[1].toFixed(1)}" r="3" fill="#fff" stroke="var(--brand)" stroke-width="2"><title>${fmtTime(list[i].time)} · ${list[i].score} 分</title></circle>`).join('')}
  </svg>
  <div class="ck-trend-foot"><span>${fmtTime(list[0].time)}</span><span>最近 ${list.length} 次 · 最新 ${list[list.length - 1].score} 分</span><span>${fmtTime(list[list.length - 1].time)}</span></div>`;
}

function ckReportText(rep) {
  const L = [];
  L.push('# 飞牛面板 · 一键体检验收报告');
  L.push('');
  L.push('- 检查时间：' + fmtTime(rep.time));
  L.push('- 总分：' + rep.score + ' 分（' + rep.level_text + '）');
  L.push('- 检查项：' + rep.checks + ' 项，关注 ' + rep.warns + ' 项，提示 ' + rep.infos + ' 项');
  L.push('- 耗时：' + rep.duration);
  L.push('');
  L.push('## 五维评分');
  L.push('');
  L.push('| 维度 | 得分 | 状态 | 检查项 |');
  L.push('| --- | --- | --- | --- |');
  for (const g of rep.groups || []) {
    L.push('| ' + g.name + ' | ' + g.score + ' | ' + ckStatText(g) + ' | ' + g.passed + '/' + g.total + ' |');
  }
  L.push('');
  L.push('## 检查明细');
  for (const g of rep.groups || []) {
    L.push('');
    L.push('### ' + g.name + '（' + g.score + ' 分）');
    if (!(g.issues || []).length) { L.push('- 全部通过'); continue; }
    for (const i of g.issues) {
      L.push('- [' + (i.level === 'info' ? '提示' : '关注') + '] **' + i.name + '** — ' + i.desc);
    }
  }
  L.push('');
  L.push('> 由飞牛面板自动生成，数据全部取自本机。');
  return L.join('\n');
}

function downloadText(name, text) {
  const blob = new Blob([text], { type: 'text/markdown;charset=utf-8' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = name;
  document.body.appendChild(a);
  a.click();
  setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 1000);
}


/* ---------------- 威胁防护 ---------------- */
PAGES.security = async (view) => {
  view.innerHTML = pageHead('威胁防护', '账号、远程登录、防火墙与端口暴露') + '<div id="secBody"><div class="card"><div class="empty">正在检查…</div></div></div>';
  const d = await api('/api/security');
  const ssh = d.ssh, fw = d.firewall;
  const high = (d.ports || []).filter((p) => p.risk === 'danger').length;
  const warnPorts = (d.ports || []).filter((p) => p.risk === 'warn').length;
  $('#secBody').innerHTML = `
    <div class="stat-grid sec">
      ${statCard('SSH 远程登录', ssh.enabled ? '已开启' : '已关闭', '', '端口 ' + ssh.port + (ssh.root_login ? ' · 允许 root' : ''), 'key')}
      ${statCard('防火墙', fw.active ? '已启用' : '未启用', '', fw.active ? fw.engine + ' ' + fw.rules + ' 条规则' : '没有生效的过滤规则', 'shield')}
      ${statCard('高危端口', String(high), '个', '共 ' + (d.ports || []).length + ' 个监听端口' + (warnPorts ? ' · ' + warnPorts + ' 个需关注' : ''), 'alert')}
      ${statCard('系统更新', String(d.updates || 0), '个可更新', d.fail2ban ? '已安装 fail2ban' : '未安装 fail2ban', 'upload')}
    </div>
    <div class="card sec">
      <div class="row between" style="margin-bottom:12px"><b style="font-size:14px">安全巡检</b>
        <span class="tiny muted">检查时间 ${fmtTime(Date.now() / 1000)}</span></div>
      ${(d.audit || []).map((it) => `
        <div class="ck-item" style="margin-bottom:8px;border:none;background:var(--surface)">
          <span class="ck-dot ${it.level}"></span>
          <div class="grow"><div class="row"><span class="ck-name">${esc(it.name)}</span><span class="ck-val">${esc(it.value)}</span></div>
          <div class="ck-desc">${esc(it.desc)}</div></div>
        </div>`).join('')}
    </div>
    <div class="card sec">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">端口暴露面</b><span class="tiny muted">灰色表示只监听在本机</span></div>
      <table class="tb"><thead><tr><th>端口</th><th>协议</th><th>进程</th><th>监听地址</th><th>评估</th></tr></thead><tbody>
        ${(d.ports || []).map((p) => `<tr>
          <td class="mono">${esc(p.port)}</td><td>${esc(p.proto).toUpperCase()}</td>
          <td>${esc(p.proc || '—')}</td>
          <td><span class="chip ${p.expose === '全部网卡' ? 'warn' : 'plain'}">${esc(p.expose)}</span></td>
          <td><span class="chip ${p.risk === 'danger' ? 'danger' : p.risk === 'warn' ? 'warn' : 'ok'}">${p.risk === 'danger' ? '高危' : p.risk === 'warn' ? '留意' : '正常'}</span></td>
        </tr>`).join('') || '<tr><td colspan="5" class="empty">没有监听端口</td></tr>'}
      </tbody></table>
    </div>
    <div class="card sec">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">可登录账号</b><span class="tiny muted">只显示可交互登录的系统账号</span></div>
      ${(d.accounts || []).length ? (d.accounts || []).map((a) => kvRow(a.name, `<span class="chip plain">uid ${a.uid}</span> <span class="mono">${esc(a.shell)}</span>`)).join('') : '<div class="empty">没有可交互登录的普通账号</div>'}
    </div>`;
};

/* ---------------- 网络连接 ---------------- */
PAGES.network = async (view) => {
  const load = async () => {
    const d = await api('/api/network');
    if (view.dataset.page !== 'network') return;
    S.data.network = d;
    drawNetwork(d);
  };
  view.innerHTML = pageHead('网络连接', '网卡状态、速率、监听端口与活跃连接') + '<div id="netBody"><div class="card"><div class="empty">正在读取…</div></div></div>';
  await load();
  S.timer = setInterval(() => {
    if (view.dataset.page !== 'network') return;
    load().catch(() => {});
  }, 4000);
};

function drawNetwork(d) {
  const box = $('#netBody');
  if (!box) return;
  box.innerHTML = `
    <div class="stat-grid sec">
      ${statCard('下行速率', fmtBytes(d.rx).split(' ')[0], ' ' + fmtBytes(d.rx).split(' ')[1] + '/s', '累计接收 ' + fmtBytes(d.total_rx), 'down')}
      ${statCard('上行速率', fmtBytes(d.tx).split(' ')[0], ' ' + fmtBytes(d.tx).split(' ')[1] + '/s', '累计发送 ' + fmtBytes(d.total_tx), 'upload')}
      ${statCard('网卡', String((d.ifaces || []).length), '个', '默认网关 ' + d.gateway, 'ethernet')}
      ${statCard('活跃连接', String(d.conn_cnt || 0), '条', '监听端口 ' + d.listen_cnt + ' 个', 'activity')}
    </div>
    <div class="grid sec" style="grid-template-columns:repeat(auto-fill,minmax(320px,1fr))">
      ${(d.ifaces || []).map((i) => `
        <div class="card">
          <div class="row between"><div class="row">${ico(i.kind === 'wifi' ? 'wifi' : i.kind === 'bridge' || i.kind === 'veth' ? 'layers' : 'ethernet', 15)}
            <b style="font-size:14px">${esc(i.name)}</b>
            <span class="chip ${i.state === 'up' ? 'ok' : 'plain'}">${i.state === 'up' ? '已连接' : esc(i.state)}</span></div>
            <span class="tiny muted">${esc(i.kind)}</span></div>
          <div style="margin-top:10px">
            ${kvRow('IPv4', i.ip ? `<span class="mono">${esc(i.ip)}</span>` : '未分配')}
            ${kvRow('MAC', `<span class="mono tiny">${esc(i.mac || '—')}</span>`)}
            ${kvRow('速率', (i.speed || '未知') + ' · ↓' + fmtRate(i.rx_rate) + ' ↑' + fmtRate(i.tx_rate))}
            ${kvRow('累计', '↓' + fmtBytes(i.rx_bytes) + ' · ↑' + fmtBytes(i.tx_bytes))}
          </div>
          <div class="bar" style="margin-top:10px"><i style="width:${clamp((i.rx_rate / (1024 * 1024)) * 30, 0, 100)}%"></i></div>
        </div>`).join('')}
    </div>
    <div class="card sec">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">监听端口</b>
        <span class="tiny muted">网关 ${esc(d.gateway)} · DNS ${esc((d.dns || []).join(', ') || '—')}</span></div>
      <table class="tb"><thead><tr><th>端口</th><th>协议</th><th>监听地址</th><th>进程</th></tr></thead><tbody>
        ${(d.ports || []).slice(0, 40).map((p) => `<tr><td class="mono">${esc(p.port)}</td><td>${esc(p.proto)}</td>
          <td class="mono">${esc(p.addr)}</td><td>${esc(p.process || '—')}</td></tr>`).join('') || '<tr><td colspan="4" class="empty">没有监听端口</td></tr>'}
      </tbody></table>
    </div>
    <div class="card sec">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">已建立的连接</b><span class="tiny muted">${(d.conns || []).length} 条</span></div>
      <table class="tb"><thead><tr><th>本地地址</th><th>对端地址</th><th>状态</th></tr></thead><tbody>
        ${(d.conns || []).slice(0, 20).map((c) => `<tr><td class="mono">${esc(c.local)}</td><td class="mono">${esc(c.remote)}</td>
          <td><span class="chip ok">${esc(c.state)}</span></td></tr>`).join('') || '<tr><td colspan="3" class="empty">暂无活跃连接</td></tr>'}
      </tbody></table>
    </div>`;
}

/* ---------------- 网络工具 ---------------- */
PAGES.netdiag = async (view) => {
  S.diagTab = S.diagTab || 'ping';
  const d = await api('/api/netdiag');
  const tabs = [['ping', '连通测试'], ['port', '端口探测'], ['dns', 'DNS 解析'], ['trace', '路由追踪']];
  view.innerHTML = pageHead('网络工具', '不装任何东西，直接用系统自带的命令测', '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="tabs">${tabs.map(([k, n]) => `<div class="tab ${S.diagTab === k ? 'active' : ''}" data-act="diag-tab" data-tab="${k}">${n}</div>`).join('')}</div>
      <div class="row wrap" style="gap:10px">
        <input class="inp grow" id="diagTarget" placeholder="${S.diagTab === 'port' ? '地址:端口，例如 172.16.10.127:5666' : S.diagTab === 'dns' ? '域名，例如 fnos.com' : '主机或 IP，例如 223.5.5.5'}" value="${esc(S.diagTarget || '')}">
        <button class="btn btn-primary" data-act="diag-run">${ico('play', 14)}开始</button>
      </div>
      <div class="row wrap tiny muted" style="margin-top:10px;gap:6px">
        <span>常用：</span>
        ${[['223.5.5.5', '阿里 DNS'], ['1.1.1.1', 'Cloudflare'], [d.gateway || '192.168.1.1', '网关'], ['www.baidu.com', '百度']]
      .map(([t, n]) => `<span class="chip plain" style="cursor:pointer" data-act="diag-fill" data-v="${esc(t)}">${esc(n)}</span>`).join('')}
      </div>
      <div id="diagOut" style="margin-top:14px"></div>
    </div></div>`;
  if (S.diagResult) drawDiag(S.diagResult);
};

function drawDiag(r) {
  const box = $('#diagOut');
  if (!box) return;
  if (!r) { box.innerHTML = '<div class="empty">选择上面的工具，填好目标后点「开始」</div>'; return; }
  box.innerHTML = `
    <div class="row between" style="margin-bottom:8px">
      <b style="font-size:13px">${esc(r.title || '结果')}</b>
      <span class="tiny muted">${r.ok ? '<span class="chip ok">成功</span>' : '<span class="chip danger">失败</span>'} ${esc(r.elapsed || '')}</span>
    </div>
    <div class="pre">${esc((r.lines || []).join('\n') || r.error || '无输出')}</div>`;
}

/* ---------------- 服务进程 ---------------- */
PAGES.services = async (view) => {
  const load = async () => {
    const d = await api('/api/services');
    S.data.services = d;
    drawServices(d);
  };
  view.innerHTML = pageHead('服务进程', '按 CPU 占用排序的进程，以及 systemd 服务状态') + '<div id="svcBody"><div class="card"><div class="empty">正在读取…</div></div></div>';
  await load();
  S.timer = setInterval(() => { if (S.page === 'services') load().catch(() => {}); }, 6000);
};

function drawServices(d) {
  const box = $('#svcBody');
  if (!box) return;
  const q = (S.svcQuery || '').toLowerCase();
  const procs = (d.procs || []).filter((p) => !q || p.comm.toLowerCase().includes(q) || (p.args || '').toLowerCase().includes(q));
  box.innerHTML = `
    <div class="stat-grid sec">
      ${statCard('进程总数', String(d.total || 0), '个', 'CPU ' + (d.cpu || 0).toFixed(1) + '%', 'activity')}
      ${statCard('内存', (d.mem.percent || 0).toFixed(1), '%', fmtBytes(d.mem.used) + ' / ' + fmtBytes(d.mem.total), 'memory')}
      ${statCard('系统服务', String(d.running || 0), '个运行', '共 ' + (d.units || []).length + ' 个服务单元', 'layers')}
      ${statCard('失败服务', String((d.failed || []).length), '个', (d.failed || [])[0] || 'systemd 状态正常', 'alert')}
    </div>
    <div class="card sec">
      <div class="row between wrap" style="margin-bottom:10px">
        <b style="font-size:14px">进程列表</b>
        <div class="row"><input class="inp" id="svcQ" placeholder="搜索进程名或命令行" value="${esc(S.svcQuery)}" style="width:200px"></div>
      </div>
      <table class="tb"><thead><tr><th>进程</th><th>PID</th><th>用户</th><th class="num">CPU</th><th class="num">内存</th><th>命令行</th></tr></thead><tbody>
        ${procs.slice(0, 60).map((p) => `<tr>
          <td><b style="font-weight:500">${esc(p.comm)}</b></td><td class="mono">${p.pid}</td><td class="tiny muted">${esc(p.user || '—')}</td>
          <td class="num">${p.cpu.toFixed(1)}%</td><td class="num">${p.mem_pct.toFixed(1)}%</td>
          <td class="tiny muted ellip" style="max-width:420px" title="${esc(p.args)}">${esc(p.args || '—')}</td>
        </tr>`).join('') || '<tr><td colspan="6" class="empty">没有匹配的进程</td></tr>'}
      </tbody></table>
    </div>
    <div class="card sec">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">systemd 服务</b><span class="tiny muted">共 ${(d.units || []).length} 个</span></div>
      <table class="tb"><thead><tr><th>服务</th><th>状态</th><th>子状态</th><th>说明</th></tr></thead><tbody>
        ${(d.units || []).slice(0, 40).map((u) => `<tr>
          <td class="mono">${esc(u.name)}</td>
          <td><span class="chip ${u.active === 'active' ? 'ok' : u.active === 'failed' ? 'danger' : 'plain'}">${esc(u.active)}</span></td>
          <td class="tiny muted">${esc(u.sub)}</td><td class="tiny muted ellip" style="max-width:380px">${esc(u.desc)}</td>
        </tr>`).join('')}
      </tbody></table>
    </div>`;
  const q2 = $('#svcQ');
  if (q2) q2.addEventListener('input', (e) => { S.svcQuery = e.target.value; drawServices(S.data.services); $('#svcQ').focus(); });
}

/* ---------------- 通知中心 ---------------- */
PAGES.notify = async (view) => {
  const d = await api('/api/notify');
  S.unread = d.unread;
  renderNav();
  const list = (d.events || []).filter((e) => S.notifyFilter === 'all' || (S.notifyFilter === 'unread' ? !e.read : e.level !== 'ok'));
  view.innerHTML = pageHead('通知中心', `${d.unread} 条未读 · 共 ${(d.events || []).length} 条记录`,
    `<button class="sf-btn" data-act="notify-read-all">${ico('check', 14)}全部标为已读</button>`) + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="tabs">
        ${[['all', '全部'], ['unread', '未读'], ['alert', '只看异常']].map(([k, n]) =>
    `<div class="tab ${S.notifyFilter === k ? 'active' : ''}" data-act="notify-filter" data-f="${k}">${n}</div>`).join('')}
      </div>
      ${list.length ? list.map((e) => `
        <div class="ev-row" style="padding:12px 0">
          <span class="ev-ico ${e.level}">${ico(e.level === 'danger' ? 'alert' : e.level === 'warn' ? 'alert' : 'check', 12)}</span>
          <div class="grow">
            <div class="row between"><span class="ev-t" style="font-weight:500">${esc(e.title)} ${e.read ? '' : '<span class="chip brand" style="height:16px;line-height:16px">未读</span>'}</span>
              <span class="tiny muted">${timeAgo(e.time)}</span></div>
            <div class="ev-b" style="margin-top:3px">${esc(e.body)}</div>
            <div class="row" style="margin-top:6px;gap:8px">
              ${e.page ? `<button class="btn btn-sm" data-act="nav" data-page="${esc(e.page)}">去查看</button>` : ''}
              ${!e.read ? `<button class="btn btn-sm" data-act="notify-read" data-id="${esc(e.id)}">标为已读</button>` : ''}
            </div>
          </div>
        </div>`).join('') : '<div class="empty">这个分类下还没有记录</div>'}
    </div></div>`;
};

/* ---------------- 硬盘存储 ---------------- */
PAGES.disk = async (view) => {
  const d = await api('/api/disk');
  const tabs = [['disks', '硬盘'], ['fs', '存储空间'], ['io', '读写']];
  view.innerHTML = pageHead('硬盘存储', `${(d.devices || []).length} 块存储设备 · ${(d.fs || []).length} 个文件系统`, '') + `
    <div class="panel" style="border-radius:0 0 8px 8px;border-top:none"><div class="panel-body">
      <div class="tabs">${tabs.map(([k, n]) => `<div class="tab ${S.diskTab === k ? 'active' : ''}" data-act="disk-tab" data-tab="${k}">${n}</div>`).join('')}</div>
      ${S.diskTab === 'disks' ? `
        <div class="grid" style="grid-template-columns:repeat(auto-fill,minmax(360px,1fr))">
        ${(d.devices || []).map((x) => `
          <div class="card" style="margin:0">
            <div class="row between"><div class="row">${ico('disk', 15)}<b style="font-size:14px">${esc(x.name)}</b>
              <span class="chip ${x.health === 'ok' ? 'ok' : 'warn'}">${x.health === 'ok' ? '健康' : '留意'}</span></div>
              <span class="tiny muted">${esc(x.kind)}</span></div>
            <div style="margin-top:8px">
              ${kvRow('型号', esc(x.model || '—'))}
              ${kvRow('容量', fmtBytes(x.size))}
              ${kvRow('挂载', esc(x.mounts || '未挂载'))}
              ${kvRow('文件系统', esc(x.fstype || '—'))}
              ${x.wear ? kvRow('寿命', esc(x.wear)) : ''}
              ${x.serial ? kvRow('序列号', `<span class="mono tiny">${esc(x.serial)}</span>`) : ''}
            </div>
            ${x.health_note ? `<div class="chip warn" style="margin-top:10px">${esc(x.health_note)}</div>` : ''}
          </div>`).join('')}
        </div>` : ''}
      ${S.diskTab === 'fs' ? `
        ${(d.usages || []).map((x) => `
          <div class="fs-row">
            <div class="row between"><span class="fs-mount">${esc(x.mount)}</span>
              <span class="tiny muted">${fmtBytes(x.used)} / ${fmtBytes(x.total)} · ${x.percent.toFixed(1)}%</span></div>
            <div class="bar ${levelOf(x.percent, 82, 92)}" style="margin-top:7px"><i style="width:${clamp(x.percent, 0, 100)}%"></i></div>
            <div class="fs-foot"><span>${esc(x.device)} · ${esc(x.fstype)}</span><span>可用 ${fmtBytes(x.avail)}</span></div>
          </div>`).join('')}` : ''}
      ${S.diskTab === 'io' ? `
        <table class="tb"><thead><tr><th>设备</th><th class="num">累计读</th><th class="num">累计写</th></tr></thead><tbody>
        ${(d.io || []).map((x) => `<tr><td class="mono">${esc(x.name)}</td><td class="num">${fmtBytes(x.read)}</td><td class="num">${fmtBytes(x.write)}</td></tr>`).join('')}
        </tbody></table>` : ''}
    </div></div>`;
};

/* ---------------- 硬件信息 ---------------- */
PAGES.hardware = async (view) => {
  const load = async () => {
    const d = await api('/api/hardware');
    S.data.hardware = d;
    drawHardware(d);
  };
  view.innerHTML = pageHead('硬件信息', '处理器、内存、传感器与总线', '') + '<div id="hwBody"><div class="card"><div class="empty">正在读取…</div></div></div>';
  await load();
  S.timer = setInterval(() => { if (S.page === 'hardware') load().catch(() => {}); }, 5000);
};

function drawHardware(d) {
  const box = $('#hwBody');
  if (!box) return;
  const c = d.cpu, m = d.mem;
  box.innerHTML = `
    <div class="stat-grid sec">
      ${statCard('处理器', String(c.cores), '核', esc(c.model || ''), 'cpu')}
      ${statCard('CPU 占用', c.percent.toFixed(1), '%', '频率 ' + (c.freq ? c.freq.toFixed(0) + ' MHz' : '—'), 'activity')}
      ${statCard('内存', m.percent.toFixed(1), '%', fmtBytes(m.used) + ' / ' + fmtBytes(m.total), 'memory')}
      ${statCard('温度', (c.temp || 0).toFixed(1), '℃', '负载 ' + (c.load || []).join(' / '), 'temp')}
    </div>
    <div class="hx-cols2 sec">
      <div class="card" style="margin:0">
        <div class="row between" style="margin-bottom:12px"><b style="font-size:14px">CPU 使用率</b>
          <span class="tiny muted">采样 2 秒 · 最近 3 分钟</span></div>
        <svg viewBox="0 0 300 80" preserveAspectRatio="none" style="width:100%;height:90px;display:block">
          <path d="${sparkPath(c.history || [], 'cpu', 300, 80)}" fill="none" stroke="#165dff" stroke-width="1.8" stroke-linejoin="round"></path>
        </svg>
        <div style="margin-top:12px">
          ${kvRow('型号', esc(c.model || '—'))}
          ${kvRow('核心数', c.cores + ' 核')}
          ${kvRow('当前频率', (c.freq ? c.freq.toFixed(0) + ' MHz' : '—') + ' / 上限 ' + (c.freq_max ? c.freq_max.toFixed(0) + ' MHz' : '—'))}
          ${kvRow('缓存', esc(c.cache || '—'))}
        </div>
      </div>
      <div class="card" style="margin:0">
        <div class="row between" style="margin-bottom:12px"><b style="font-size:14px">内存与交换</b><span class="tiny muted">${fmtBytes(m.total)} 总容量</span></div>
        <div class="bar ${levelOf(m.percent, 78, 90)}" style="height:8px"><i style="width:${clamp(m.percent, 0, 100)}%"></i></div>
        <div class="row between tiny muted" style="margin-top:6px"><span>已用 ${fmtBytes(m.used)}</span><span>可用 ${fmtBytes(m.available)}</span></div>
        <div style="margin-top:14px">
          ${kvRow('物理内存', fmtBytes(m.total))}
          ${kvRow('已用', fmtBytes(m.used))}
          ${kvRow('缓存 / 缓冲', fmtBytes(m.cached) + ' / ' + fmtBytes(m.buffers))}
          ${kvRow('交换分区', fmtBytes(m.swap_used) + ' / ' + fmtBytes(m.swap_total))}
        </div>
      </div>
    </div>
    <div class="hx-cols2 sec">
      <div class="card" style="margin:0">
        <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">温度传感器</b><span class="tiny muted">${(d.sensors || []).length} 个</span></div>
        ${(d.sensors || []).length ? (d.sensors || []).map((s) => `
          <div class="fs-row" style="padding:9px 0">
            <div class="row between"><span>${esc(s.name)}</span>
              <span class="chip ${s.level === 'ok' ? 'ok' : s.level === 'warn' ? 'warn' : 'danger'}">${s.value.toFixed(1)} ℃</span></div>
          </div>`).join('') : '<div class="empty">没有可读的温度传感器（虚拟机或容器里常见）</div>'}
      </div>
      <div class="card" style="margin:0">
        <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">主机</b><span class="tiny muted">${esc(d.host.arch)}</span></div>
        ${kvRow('主机名', esc(d.host.hostname))}
        ${kvRow('系统', esc(d.host.os))}
        ${kvRow('内核', `<span class="mono tiny">${esc(d.host.kernel)}</span>`)}
        ${kvRow('主板 / 机型', esc(d.host.board))}
        ${kvRow('运行时长', esc(d.host.uptime))}
        ${kvRow('显卡', esc(d.gpu || '—'))}
      </div>
    </div>
    <div class="card sec">
      <div class="row between" style="margin-bottom:10px"><b style="font-size:14px">网络适配器</b><span class="tiny muted">${(d.nics || []).length} 个</span></div>
      <table class="tb"><thead><tr><th>名称</th><th>类型</th><th>IPv4</th><th>MAC</th><th>速率</th></tr></thead><tbody>
        ${(d.nics || []).map((i) => `<tr><td class="mono">${esc(i.name)}</td><td>${esc(i.kind)}</td>
          <td class="mono">${esc(i.ip || '—')}</td><td class="mono tiny">${esc(i.mac)}</td><td>${esc(i.speed || '—')}</td></tr>`).join('')}
      </tbody></table>
    </div>`;
}
