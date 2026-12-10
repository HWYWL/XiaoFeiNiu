/* 监控大盘（独立大屏）
   深色全屏：顶部主机信息 + 时钟，四张指标卡（CPU / 内存 / 存储 / 网络），
   中间两张趋势（CPU·内存、网络吞吐），底部三块（吃资源的程序 / Docker / 网卡），
   3 秒刷数据、1 秒走时钟，离开页面自动停。
   所有数据来自 /api/overview（本机 /proc、/sys、docker），不出本机。 */

const BS_C = { cpu: '#4c8dff', mem: '#ffb020', rx: '#3ddc97', tx: '#a78bfa' };

function bsLvl(p) { return p >= 85 ? 'danger' : p >= 65 ? 'warn' : 'ok'; }
function bsLvlText(p) { return p >= 85 ? '告急' : p >= 65 ? '偏高' : '正常'; }
function bsRate(v) { return fmtRate(Number(v) || 0); }
function bsBytes(v) { return fmtBytes(Number(v) || 0); }

/* 折线 / 面积：viewBox 固定 1000×200，preserveAspectRatio=none 拉伸，
   线宽用 non-scaling-stroke 保持 2px 不跟着变形。 */
function bsTrend(list, max, opts) {
  const W = 1000;
  const H = 200;
  const o = opts || {};
  let out = '';
  for (let k = 1; k <= 3; k++) {
    const y = (H / 4) * k;
    out += `<line x1="0" y1="${y.toFixed(1)}" x2="${W}" y2="${y.toFixed(1)}" stroke="rgba(255,255,255,.07)" stroke-width="1" vector-effect="non-scaling-stroke"/>`;
  }
  list.forEach((s) => {
    const pts = s.pts || [];
    if (pts.length < 2) return;
    const X = (i) => (i / (pts.length - 1)) * W;
    const Y = (v) => H - (clamp(v, 0, max) / max) * (H - 8) - 2;
    let d = '';
    pts.forEach((v, i) => { d += (i ? 'L' : 'M') + X(i).toFixed(1) + ' ' + Y(v).toFixed(1); });
    if (o.area !== false) out += `<path d="${d}L${W} ${H}L0 ${H}Z" fill="${s.color}" fill-opacity=".12" stroke="none"/>`;
    out += `<path d="${d}" fill="none" stroke="${s.color}" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" vector-effect="non-scaling-stroke"/>`;
  });
  return `<svg class="bs-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" aria-hidden="true">${out}</svg>`;
}

function bsClockTick() {
  const now = new Date();
  const p = (n) => String(n).padStart(2, '0');
  const c = document.getElementById('bsClock');
  if (c) c.textContent = `${p(now.getHours())}:${p(now.getMinutes())}:${p(now.getSeconds())}`;
  const dt = document.getElementById('bsDate');
  if (dt) dt.textContent = `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())} 周${'日一二三四五六'[now.getDay()]}`;
}

function bsCardCpu(d) {
  const p = Number(d.cpu.percent) || 0;
  const lv = bsLvl(p);
  const ghz = d.cpu.freq > 0 ? (d.cpu.freq / 1000).toFixed(2) + ' GHz' : '';
  return `<div class="bs-k">CPU 占用<span class="bs-tag is-${lv}">${bsLvlText(p)}</span></div>
    <div class="bs-v">${p.toFixed(1)}<small>%</small></div>
    <div class="bs-track"><i style="width:${clamp(p, 0, 100)}%;background:${lv === 'ok' ? BS_C.cpu : lv === 'warn' ? '#ffb020' : '#ff6b57'}"></i></div>
    <div class="bs-f">${esc(d.cpu.model || '未知处理器')} · ${d.cpu.cores} 核${ghz ? ' · ' + ghz : ''}</div>
    <div class="bs-f">负载 ${(d.load || []).slice(0, 3).map((x) => x.toFixed(2)).join(' / ') || '—'}</div>`;
}

function bsCardMem(d) {
  const m = d.mem;
  const p = Number(m.percent) || 0;
  const lv = bsLvl(p);
  const sw = m.swap_total > 0 ? `交换 ${bsBytes(m.swap_used)} / ${bsBytes(m.swap_total)}` : '未启用交换分区';
  return `<div class="bs-k">内存<span class="bs-tag is-${lv}">${bsLvlText(p)}</span></div>
    <div class="bs-v">${p.toFixed(1)}<small>%</small></div>
    <div class="bs-track"><i style="width:${clamp(p, 0, 100)}%;background:${lv === 'ok' ? BS_C.mem : '#ff6b57'}"></i></div>
    <div class="bs-f">已用 ${bsBytes(m.used)} / ${bsBytes(m.total)}</div>
    <div class="bs-f">${sw}</div>`;
}

function bsWorstDisk(d) {
  const list = (d.disks || []).filter((x) => x.mount !== '/boot' && x.total > 0);
  return list.slice().sort((a, b) => b.percent - a.percent)[0] || null;
}

function bsCardDisk(d) {
  const w = bsWorstDisk(d);
  if (!w) return '<div class="bs-k">存储</div><div class="bs-empty">没有可统计的卷</div>';
  const p = Number(w.percent) || 0;
  const lv = bsLvl(p);
  return `<div class="bs-k">存储<span class="bs-tag is-${lv}">${bsLvlText(p)}</span></div>
    <div class="bs-v">${p.toFixed(0)}<small>%</small></div>
    <div class="bs-track"><i style="width:${clamp(p, 0, 100)}%;background:${lv === 'ok' ? BS_C.rx : lv === 'warn' ? '#ffb020' : '#ff6b57'}"></i></div>
    <div class="bs-f">最满 ${w.mount === '/' ? '根目录' : esc(w.mount)} · ${bsBytes(w.used)} / ${bsBytes(w.total)}</div>
    <div class="bs-f">${(d.disks || []).filter((x) => x.mount !== '/boot').length} 个挂载点 · 可用 ${bsBytes(w.avail)}</div>`;
}

function bsCardNet(d) {
  const n = d.net || { rx: 0, tx: 0 };
  return `<div class="bs-k">网络</div>
    <div class="bs-net2">
      <div><span>下行</span><b style="color:${BS_C.rx}">${bsRate(n.rx)}</b></div>
      <div><span>上行</span><b style="color:${BS_C.tx}">${bsRate(n.tx)}</b></div>
    </div>
    <div class="bs-f" style="margin-top:10px">累计 下行 ${bsBytes((n.total || {}).rx)} · 上行 ${bsBytes((n.total || {}).tx)}</div>
    <div class="bs-f">主板 ${(d.temp || 0).toFixed(1)}℃ · ${(n.ifaces || []).filter((i) => String(i.state).toLowerCase() === 'up').length} 个网卡在线</div>`;
}

function bsPanelTrend(d) {
  const h = (d.history || []).slice(-90);
  const cpus = h.map((x) => x.cpu);
  const mems = h.map((x) => x.mem);
  const peak = cpus.length ? Math.max(...cpus) : 0;
  const avg = cpus.length ? cpus.reduce((a, b) => a + b, 0) / cpus.length : 0;
  return `<div class="bs-ph">CPU · 内存趋势
      <span class="grow">
        <span class="bs-lg"><i class="bs-dot" style="background:${BS_C.cpu}"></i>CPU ${(Number(d.cpu.percent) || 0).toFixed(1)}%</span>
        <span class="bs-lg"><i class="bs-dot" style="background:${BS_C.mem}"></i>内存 ${(Number(d.mem.percent) || 0).toFixed(1)}%</span>
      </span></div>
    <div class="bs-ph" style="margin-top:6px;font-size:11.5px">最近 ${h.length} 秒 · 0–100% · 峰值 ${peak.toFixed(0)}% · 平均 ${avg.toFixed(0)}%</div>
    ${h.length < 2 ? '<div class="bs-empty">采样中…</div>'
      : bsTrend([{ pts: cpus, color: BS_C.cpu }, { pts: mems, color: BS_C.mem }], 100) +
        `<div class="bs-axis"><span>${h.length} 秒前</span><span>现在</span></div>`}`;
}

function bsPanelNet(d) {
  const h = (d.history || []).slice(-90);
  const rxs = h.map((x) => x.rx);
  const txs = h.map((x) => x.tx);
  const maxv = Math.max(1024, ...rxs, ...txs);
  return `<div class="bs-ph">网络吞吐
      <span class="grow">
        <span class="bs-lg"><i class="bs-dot" style="background:${BS_C.rx}"></i>↓ ${bsRate(d.net.rx)}</span>
        <span class="bs-lg"><i class="bs-dot" style="background:${BS_C.tx}"></i>↑ ${bsRate(d.net.tx)}</span>
      </span></div>
    <div class="bs-ph" style="margin-top:6px;font-size:11.5px">峰值 ${bsRate(maxv)}</div>
    ${h.length < 2 ? '<div class="bs-empty">采样中…</div>'
      : bsTrend([{ pts: rxs, color: BS_C.rx }, { pts: txs, color: BS_C.tx }], maxv) +
        `<div class="bs-axis"><span>${h.length} 秒前</span><span>现在</span></div>`}`;
}

function bsPanelProcs(d) {
  const rows = (d.procs || []).slice().sort((a, b) => b.cpu - a.cpu).slice(0, 6);
  // 条按「当前最大值」归一：NAS 上进程常常只占 1~3%，按 100% 绝对刻度画几乎看不见
  const top = Math.max(1, ...rows.map((p) => Number(p.cpu) || 0));
  const body = rows.length ? rows.map((p, i) => `<div class="bs-row">
      <span class="pc">${i + 1}</span>
      <span class="nm" title="${esc(p.args || p.comm)}">${esc(p.comm || '—')}</span>
      <span class="bar"><i style="width:${clamp((Number(p.cpu) || 0) / top * 100, 2, 100)}%"></i></span>
      <span class="pc">${(Number(p.cpu) || 0).toFixed(1)}%</span>
      <span class="pc">${(Number(p.mem_pct) || 0).toFixed(1)}%</span>
    </div>`).join('') : '<div class="bs-empty">暂无进程数据</div>';
  return `<div class="bs-ph">吃资源的程序<span class="grow"><span class="bs-lg">前 6 位</span></span></div>
    <div class="bs-rows">
      <div class="bs-row hd"><span></span><span class="nm">进程</span><span></span><span class="pc">CPU</span><span class="pc">内存</span></div>
      ${body}</div>`;
}

function bsPanelDocker(d) {
  const k = d.docker || {};
  return `<div class="bs-ph">Docker<span class="grow"><span class="bs-lg">${k.running || 0} / ${k.total || 0} 运行中</span></span></div>
    <div class="bs-tiles">
      <div class="bs-tile"><b>${k.running || 0}<small> / ${k.total || 0}</small></b><span>容器</span></div>
      <div class="bs-tile"><b>${k.projects || 0}</b><span>编排项目</span></div>
      <div class="bs-tile"><b>${k.images || 0}</b><span>镜像</span></div>
      <div class="bs-tile"><b>${k.updates || 0}</b><span>可更新</span></div>
    </div>
    <div class="bs-f" style="margin-top:auto;padding-top:10px">镜像 ${esc(k.img_text || '—')} · 容器可写层 ${esc(k.ctr_text || '—')}</div>
    <div class="bs-f">可回收 镜像 ${esc(k.img_reclaim || '—')} · 构建缓存 ${esc(k.build_reclaim || '—')}</div>`;
}

function bsPanelNic(d) {
  const list = (d.net.ifaces || []).filter((i) => i.kind !== 'lo')
    .sort((a, b) => (b.rx_rate + b.tx_rate) - (a.rx_rate + a.tx_rate) || (b.has_v4 ? 1 : 0) - (a.has_v4 ? 1 : 0))
    .slice(0, 3);
  const body = list.length ? list.map((i) => `<div class="bs-nic">
      <span class="st" style="background:${String(i.state).toLowerCase() === 'up' ? '#3ddc97' : '#5f6a80'}"></span>
      <span class="nm" title="${esc(i.ip || i.mac || '')}">${esc(i.name)}</span>
      <span class="sp">${esc(i.speed || (i.kind === 'bridge' ? '网桥' : '—'))}${i.ip ? ' · ' + esc(i.ip) : ''}</span>
      <span class="rt" style="color:${BS_C.rx}">${bsRate(i.rx_rate)}</span>
      <span class="rt" style="color:${BS_C.tx}">${bsRate(i.tx_rate)}</span>
    </div>`).join('') : '<div class="bs-empty">没有网卡数据</div>';
  // 按端口去重，取对外监听里最靠前的几个，让面板下半部分也有内容
  const seen = new Set();
  const ports = (d.ports || []).filter((p) => {
    const addr = p.addr || '';
    if (addr && addr !== '0.0.0.0' && addr !== '*' && addr !== '::' && addr !== '[::]') return false;
    if (seen.has(p.port)) return false;
    seen.add(p.port);
    return true;
  }).sort((a, b) => Number(a.port) - Number(b.port)).slice(0, 6);
  const plist = ports.map((p) => `<div><b>${esc(p.port)}</b> ${esc(p.process || '—')}</div>`).join('');
  return `<div class="bs-ph">网卡与端口<span class="grow"><span class="bs-lg">监听 ${new Set((d.ports || []).map((p) => p.port)).size} 个端口</span></span></div>
    <div class="bs-rows" style="flex:0 0 auto">
      <div class="bs-row hd"><span></span><span class="nm">网卡</span><span></span><span class="rt" style="color:${BS_C.rx}">下行</span><span class="rt" style="color:${BS_C.tx}">上行</span></div>
      ${body}</div>
    <div class="bs-ports">${plist || '<span>没有对外监听的端口</span>'}</div>
    <div class="bs-f" style="margin-top:auto;padding-top:6px">活跃连接 ${(d.conns || []).length} 条 · 未读通知 ${d.notify_unread || 0}</div>`;
}

function bsPaint(d) {
  const set = (id, html) => { const el = document.getElementById(id); if (el) el.innerHTML = html; };
  const host = document.getElementById('bsHost');
  if (host) host.textContent = d.host.hostname;
  const meta = document.getElementById('bsMeta');
  if (meta) meta.textContent = `${d.host.os} · 内核 ${d.host.kernel} · ${d.host.arch} · 已运行 ${d.host.uptime}`;
  const ck = document.getElementById('bsCk');
  if (ck) {
    const s = (d.checkup || {}).score || 0;
    const bad = (d.checkup || {}).issues || 0;
    ck.className = 'bs-pill ' + (s >= 80 && !bad ? 'is-ok' : s >= 60 ? 'is-warn' : 'is-danger');
    ck.textContent = s ? `体检 ${s} 分${bad ? ' · ' + bad + ' 项待处理' : ''}` : '还没体检';
  }
  set('bsCpu', bsCardCpu(d));
  set('bsMem', bsCardMem(d));
  set('bsDisk', bsCardDisk(d));
  set('bsNet', bsCardNet(d));
  set('bsTrend', bsPanelTrend(d));
  set('bsNetChart', bsPanelNet(d));
  set('bsProc', bsPanelProcs(d));
  set('bsDocker', bsPanelDocker(d));
  set('bsNic', bsPanelNic(d));
  const up = document.getElementById('bsUpd');
  if (up) up.textContent = '更新于 ' + new Date().toLocaleTimeString('zh-CN');
}

PAGES.screen = async (view) => {
  // 大屏密码：设置页里填了密码就先验一次（通过后 30 天免输，服务端 cookie）
  const st = await api('/api/screen/state').catch(() => ({ need_pass: false }));
  if (st.need_pass) {
    document.body.classList.remove('on-screen');
    view.innerHTML = `<div class="screen-lock">
      <div class="screen-lock-box">
        <div class="screen-lock-t">${ico('monitor', 22)}监控大屏</div>
        <div class="screen-lock-s">这个页面设了访问密码</div>
        <input class="inp" id="scrPass" type="password" placeholder="输入访问密码" autocomplete="current-password">
        <button class="btn btn-primary" id="scrGo" style="width:100%;margin-top:10px">进入</button>
        <div class="screen-lock-e" id="scrErr"></div>
      </div></div>`;
    const go = async () => {
      const pass = ($('#scrPass') || {}).value || '';
      try {
        await api('/api/screen/auth', { method: 'POST', body: JSON.stringify({ pass }) });
        render();
      } catch (e) {
        const el = $('#scrErr');
        if (el) el.textContent = e.message;
      }
    };
    $('#scrGo').onclick = go;
    $('#scrPass').addEventListener('keydown', (e) => { if (e.key === 'Enter') go(); });
    return;
  }

  document.body.classList.add('on-screen');
  view.innerHTML = `<div class="bs" id="bsRoot">
    <div class="bs-top">
      <div class="bs-id"><b id="bsHost">—</b><span id="bsMeta">读取主机信息…</span></div>
      <div class="bs-clock"><b id="bsClock">--:--:--</b><span id="bsDate"></span></div>
      <div class="bs-acts">
        <span class="bs-pill" id="bsCk">体检 —</span>
        <a class="bs-btn" href="#/home">返回面板</a>
        <button class="bs-btn" id="bsFull">全屏</button>
      </div>
    </div>
    <div class="bs-cards">
      <div class="bs-card" id="bsCpu"></div>
      <div class="bs-card" id="bsMem"></div>
      <div class="bs-card" id="bsDisk"></div>
      <div class="bs-card" id="bsNet"></div>
    </div>
    <div class="bs-mid">
      <div class="bs-panel" id="bsTrend"><div class="bs-empty">采样中…</div></div>
      <div class="bs-panel" id="bsNetChart"><div class="bs-empty">采样中…</div></div>
    </div>
    <div class="bs-bot">
      <div class="bs-panel" id="bsProc"></div>
      <div class="bs-panel" id="bsDocker"></div>
      <div class="bs-panel" id="bsNic"></div>
    </div>
    <div class="bs-foot">
      <span>数据取自本机 /proc、/sys、docker，每 3 秒刷新一次，不出本机</span>
      <span id="bsUpd">—</span>
    </div>
  </div>`;

  const full = document.getElementById('bsFull');
  if (full) {
    full.onclick = () => {
      const el = document.documentElement;
      if (document.fullscreenElement) document.exitFullscreen();
      else if (el.requestFullscreen) el.requestFullscreen().catch(() => toast('浏览器不允许全屏'));
      else toast('这个浏览器不支持全屏');
    };
  }

  bsClockTick();
  bsPaint(await api('/api/overview'));

  pollStart('bs-clock', 1000, () => {
    if (!document.getElementById('bsRoot')) { pollStop('bs-clock'); return; }
    bsClockTick();
  });
  pollStart('screen', 3000, async () => {
    if (view.dataset.page !== 'screen' || !document.getElementById('bsRoot')) return;
    const d = await api('/api/overview').catch(() => null);
    if (d && view.dataset.page === 'screen') bsPaint(d);
  });
};
