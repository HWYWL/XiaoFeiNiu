/* 小肥牛面板 · SSH 终端（远程访问 · 第二项）
   主机簿在后端 data/ssh_hosts.json，只存地址/端口/用户名/认证方式/私钥路径；
   密码与私钥口令不保存，每次连接时由前端现输，经一次性 ticket 交给后端，只活在这一通连接里。
   终端走 /api/term/ws 的 WebSocket，二进制帧就是终端数据，文本帧是 resize/exit 控制消息。 */

let TM = { hosts: [], max: 8, editing: null, sess: null };

/* ---------------- 主机簿 ---------------- */
function tmAgo(ts) {
  if (!ts) return '还没连过';
  const s = Math.floor(Date.now() / 1000 - ts);
  if (s < 60) return '刚刚';
  if (s < 3600) return Math.floor(s / 60) + ' 分钟前';
  if (s < 86400) return Math.floor(s / 3600) + ' 小时前';
  if (s < 86400 * 30) return Math.floor(s / 86400) + ' 天前';
  return new Date(ts * 1000).toLocaleDateString();
}

function tmCard(h) {
  const auth = h.auth === 'key' ? '私钥' : '密码 · 每次输入';
  const addr = `${h.user}@${h.host}:${h.port}`;
  const foot = tmAgo(h.last_used) + (h.group ? ' · ' + h.group : '');
  const acts = `<button class="btn btn-sm btn-primary" data-act="tm-conn" data-id="${esc(h.id)}">连接</button>
        <button class="btn btn-sm" data-act="tm-test" data-id="${esc(h.id)}" title="试连一次">试连</button>
        <button class="btn btn-sm" data-act="tm-edit" data-id="${esc(h.id)}" title="编辑">${ico('settings', 12)}</button>
        <button class="btn btn-sm" data-act="tm-del" data-id="${esc(h.id)}" title="删除">${ico('trash', 12)}</button>`;
  return `<div class="tm-host">
    <div class="tm-h-name">${ico('terminal', 14)}${esc(h.name)}
      <span class="tm-badge">${auth}</span></div>
    <div class="tm-h-addr">${esc(addr)}</div>
    <div class="tm-h-foot">
      <span class="tiny muted">${esc(foot)}</span>
      <span class="tm-h-acts">${acts}</span>
    </div>
  </div>`;
}

async function tmLoad() {
  const d = await api('/api/ssh/hosts');
  TM.hosts = d.hosts || [];
  TM.max = d.max_sessions || 8;
  return d;
}

async function tmRenderList() {
  const body = document.querySelector('#tmBody');
  if (!body || document.querySelector('#view').dataset.page !== 'term') return;
  await tmLoad();
  if (!TM.hosts.length) {
    body.innerHTML = `<div class="card"><div class="card-head"><b>还没有主机</b></div>
      <div class="hint">点右上角「新增主机」填地址、账号就能连（密码认证或私钥路径二选一）。
      密码不保存在面板里：每次点「连接」或「试连」时现输，只用于那一次连接。</div></div>`;
    return;
  }
  body.innerHTML = `<div class="tm-list">${TM.hosts.map(tmCard).join('')}</div>`;
}

/* ---------------- 表单弹窗 ---------------- */
function tmForm(h) {
  h = h || { auth: 'password', port: 22 };
  const isKey = h.auth === 'key';
  return `<div class="mask"><div class="modal tm-modal">
    <div class="modal-h">${h.id ? '编辑主机' : '新增主机'}</div>
    <div class="modal-b">
      <div class="tm-f"><label>名称</label><input class="inp" id="tmf-name" value="${esc(h.name || '')}" placeholder="不填就用 用户@地址"></div>
      <div class="tm-f2">
        <div class="tm-f"><label>地址</label><input class="inp" id="tmf-host" value="${esc(h.host || '')}" placeholder="192.168.1.10 或 域名"></div>
        <div class="tm-f tm-f-port"><label>端口</label><input class="inp" id="tmf-port" value="${h.port || 22}" inputmode="numeric"></div>
      </div>
      <div class="tm-f"><label>用户名</label><input class="inp" id="tmf-user" value="${esc(h.user || '')}" placeholder="root" autocomplete="off"></div>
      <div class="tm-f"><label>认证方式</label>
        <div class="tm-seg">
          <button class="tm-seg-b ${isKey ? '' : 'on'}" data-act="tm-auth" data-v="password">密码</button>
          <button class="tm-seg-b ${isKey ? 'on' : ''}" data-act="tm-auth" data-v="key">私钥</button>
        </div>
      </div>
      <div class="tm-key" ${isKey ? '' : 'style="display:none"'}>
        <div class="tm-f"><label>私钥路径</label>
          <input class="inp" id="tmf-key" value="${esc(h.key_path || '')}" placeholder="/root/.ssh/id_ed25519"></div>
      </div>
      <div class="tm-f"><label>分组</label><input class="inp" id="tmf-group" value="${esc(h.group || '')}" placeholder="可选，比如 内网 / 云主机"></div>
      <div class="tm-note">按飞牛官方要求，这里只记地址、端口、用户名和认证方式，不记录密码与私钥口令；每次连接（试连）时现输，只用于那一次连接。</div>
    </div>
    <div class="modal-f">
      <button class="btn" data-act="tm-cancel">取消</button>
      <button class="btn btn-primary" data-act="tm-save" data-id="${esc(h.id || '')}">保存</button>
    </div>
  </div></div>`;
}

function tmOpenForm(h) {
  const root = document.querySelector('#modalRoot');
  root.innerHTML = tmForm(h);
  const mask = root.querySelector('.mask');
  mask.addEventListener('click', (e) => {
    if (e.target.classList.contains('mask')) root.innerHTML = '';
  });
  setTimeout(() => { const f = root.querySelector('#tmf-host'); if (f) f.focus(); }, 30);
}

function tmCloseForm() {
  document.querySelector('#modalRoot').innerHTML = '';
}

async function tmSave(id) {
  const g = (k) => { const el = document.querySelector('#tmf-' + k); return el ? el.value.trim() : ''; };
  const authEl = document.querySelector('.tm-seg-b.on');
  const body = {
    id: id || '',
    name: g('name'), host: g('host'), port: parseInt(g('port') || '22', 10),
    user: g('user'), auth: authEl ? authEl.dataset.v : 'password',
    key_path: g('key'), group: g('group'),
  };
  try {
    await api('/api/ssh/host/save', { method: 'POST', body: JSON.stringify(body) });
    tmCloseForm();
    toast(id ? '已保存' : '主机已添加');
    tmRenderList();
  } catch (e) {
    toast('保存失败：' + e.message, 3200);
  }
}

/* ---------------- 密码 / 私钥口令（每次现输，不保存） ---------------- */
function tmAskSecret(opt) {
  return new Promise((resolve) => {
    const root = document.querySelector('#modalRoot');
    root.innerHTML = `<div class="mask"><div class="modal tm-modal">
      <div class="modal-h">${esc(opt.title)}</div>
      <div class="modal-b">
        <div class="tm-f"><label>${esc(opt.label)}</label>
          <input class="inp" id="tmf-secret" type="password" value="" autocomplete="off"
            placeholder="${esc(opt.placeholder || '')}"></div>
        <div class="tm-note">按飞牛官方要求，应用不允许记录宿主机密码与私钥口令，所以面板不会保存（也不会写进日志）；这里输入的只用于这一次连接，用完即丢。</div>
      </div>
      <div class="modal-f">
        <button class="btn" id="tmSecretCancel">取消</button>
        <button class="btn btn-primary" id="tmSecretOk">确定</button>
      </div>
    </div></div>`;
    const done = (v) => { root.innerHTML = ''; resolve(v); };
    const inp = root.querySelector('#tmf-secret');
    root.querySelector('#tmSecretOk').onclick = () => done(inp.value || '');
    root.querySelector('#tmSecretCancel').onclick = () => done(null);
    root.querySelector('.mask').addEventListener('click', (e) => { if (e.target.classList.contains('mask')) done(null); });
    inp.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); root.querySelector('#tmSecretOk').click(); } });
    setTimeout(() => inp.focus(), 30);
  });
}

// 让用户当场输一次凭据；取消返回 null
async function tmAskCred(h) {
  if (h.auth === 'key') return { password: '', passphrase: '' };
  const pw = await tmAskSecret({
    title: '输入连接密码', label: `${h.user}@${h.host} 的登录密码`,
    placeholder: '每次连接时输入，不会被保存',
  });
  if (pw === null) return null;
  return { password: pw, passphrase: '' };
}

async function tmTicket(h, cred) {
  const r = await api('/api/ssh/ticket', {
    method: 'POST',
    body: JSON.stringify({ id: h.id, password: cred.password || '', passphrase: cred.passphrase || '' }),
  });
  return r.ticket;
}

/* ---------------- 终端 ---------------- */
function tmShellHTML(h) {
  const addr = `${h.user}@${h.host}:${h.port}`;
  return `<div class="tm-shell">
    <div class="tm-bar">
      <span class="tm-dot" id="tmDot"></span>
      <span class="tm-st" id="tmState">连接中…</span>
      <span class="tm-t">${esc(h.name)}</span>
      <span class="tm-a">${esc(addr)}</span>
      <span class="tm-bar-acts">
        <button class="btn btn-sm" data-act="tm-copy">复制选中</button>
        <button class="btn btn-sm" data-act="tm-fit" title="重新贴合窗口">重排</button>
        <button class="btn btn-sm" data-act="tm-close">断开</button>
      </span>
    </div>
    <div class="tm-x" id="tmX"></div>
  </div>`;
}

const TM_THEME = {
  background: '#ffffff', foreground: '#14181f', cursor: '#2563eb', cursorAccent: '#ffffff',
  selectionBackground: '#d7e3fb',
  black: '#1f2430', red: '#d14343', green: '#0f9d58', yellow: '#b07d1a', blue: '#2563eb',
  magenta: '#6f5ce8', cyan: '#0f8b9d', white: '#c7ccd6',
  brightBlack: '#7c8798', brightRed: '#e05a5a', brightGreen: '#18b06a', brightYellow: '#d39a2c',
  brightBlue: '#4b81f0', brightMagenta: '#8b7bf0', brightCyan: '#22a3b6', brightWhite: '#14181f',
};

async function tmLoadVendor() {
  if (!document.querySelector('link[data-xterm]')) {
    const l = document.createElement('link');
    l.rel = 'stylesheet'; l.href = 'vendor/xterm.css'; l.dataset.xterm = '1';
    document.head.appendChild(l);
  }
  if (!window.Terminal) await lazyLoad('vendor/xterm.js');
  if (!window.FitAddon) await lazyLoad('vendor/xterm-addon-fit.js');
}

async function tmConnect(id, credIn) {
  const h = TM.hosts.find((x) => x.id === id);
  if (!h || TM.sess) return;
  const body = document.querySelector('#tmBody');
  if (!body) return;

  // 密码不保存：每次连接先当场问一次（私钥主机不问，碰上有口令的私钥在连接失败后再问）
  const cred = credIn || await tmAskCred(h);
  if (!cred) return;

  let ticket;
  try {
    ticket = await tmTicket(h, cred);
  } catch (e) {
    toast('连不上：' + e.message, 4000);
    return;
  }

  body.innerHTML = tmShellHTML(h);
  const dot = document.querySelector('#tmDot');
  const state = document.querySelector('#tmState');
  const setState = (cls, txt) => {
    if (dot) dot.className = 'tm-dot ' + cls;
    if (state) state.textContent = txt;
  };
  setState('wait', '连接中…');

  try {
    await tmLoadVendor();
  } catch (e) {
    setState('bad', '终端组件加载失败');
    body.insertAdjacentHTML('beforeend', '<div class="hint" style="padding:12px 16px">xterm.js 没加载出来，检查 vendor 目录是否打进包里。</div>');
    return;
  }

  const term = new window.Terminal({
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    fontSize: window.innerWidth <= 820 ? 12 : 13,
    lineHeight: 1.25,
    cursorBlink: true,
    scrollback: 5000,
    allowProposedApi: true,
    theme: TM_THEME,
  });
  const fit = new window.FitAddon.FitAddon();
  term.loadAddon(fit);
  const host = document.querySelector('#tmX');
  term.open(host);

  // 高度按「容器顶到视口底」算，用 CSS 的 100vh 猜不准：页头高度会随副标题换行变化
  const shell = host.parentElement;
  const fitShell = () => {
    const top = shell.getBoundingClientRect().top;
    // 移动端底部还有一条悬浮导航（86px），终端不能钻到它下面去
    const bottom = window.innerWidth <= 820 ? 96 : 16;
    shell.style.height = Math.max(240, window.innerHeight - top - bottom) + 'px';
  };
  fitShell();
  try { fit.fit(); } catch (e) { /* 容器还没尺寸时忽略 */ }

  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const url = proto + '//' + location.host + API_BASE + '/api/term/ws?host=' + encodeURIComponent(id) +
    '&ticket=' + encodeURIComponent(ticket) +
    '&cols=' + term.cols + '&rows=' + term.rows;
  const ws = new WebSocket(url);
  ws.binaryType = 'arraybuffer';

  const sess = { term, fit, ws, h, dead: false };
  TM.sess = sess;

  let gotAny = false;
  ws.onopen = () => { gotAny = true; setState('ok', '已连接'); setTimeout(() => fit.fit(), 60); };
  ws.onmessage = (ev) => {
    if (typeof ev.data === 'string') {
      let m = null;
      try { m = JSON.parse(ev.data); } catch (e) { return; }
      if (m.type === 'exit') {
        setState('bad', '会话已结束' + (m.code ? '（退出码 ' + m.code + '）' : ''));
      } else if (m.type === 'error') {
        setState('bad', m.msg || '出错');
        term.write('\r\n\x1b[31m' + (m.msg || '出错') + '\x1b[0m\r\n');
      }
      return;
    }
    const buf = new Uint8Array(ev.data);
    term.write(buf);
  };
  ws.onclose = async () => {
    if (sess.dead) return;
    sess.dead = true;
    if (TM.sess === sess) TM.sess = null;
    if (!gotAny) {
      // 握手前失败：服务端是用普通 HTTP 状态码回的原因，抓一次试连把话说清楚
      setState('bad', '连不上');
      term.write('\r\n\x1b[31m连不上这台主机。\x1b[0m\r\n');
      try {
        await api('/api/ssh/test', { method: 'POST', body: JSON.stringify({
          id, password: cred.password || '', passphrase: cred.passphrase || '',
        }) });
        term.write('\x1b[31m原因不明，稍后再试一次。\x1b[0m\r\n');
      } catch (e) {
        const msg = e.message || '原因未知';
        // 私钥带口令：现场问一次口令再连，口令同样不保存
        if (!cred.passphrase && msg.indexOf('口令') >= 0) {
          const pp = await tmAskSecret({ title: '输入私钥口令', label: `私钥口令（${h.name}）`, placeholder: '没有口令就留空' });
          if (pp) {
            if (sess.cleanup) sess.cleanup();
            await tmConnect(id, { password: '', passphrase: pp });
            return;
          }
        }
        term.write('\x1b[31m' + msg + '\x1b[0m\r\n');
        setState('bad', msg);
      }
    } else if (!sess.exitShown) {
      setState('bad', '连接已断开');
    }  };

  term.onData((d) => { if (ws.readyState === 1) ws.send(new TextEncoder().encode(d)); });
  term.onResize(({ cols, rows }) => {
    if (ws.readyState === 1) ws.send(JSON.stringify({ type: 'resize', cols, rows }));
  });

  // 窗口尺寸变了要重算行列，否则远端还按旧宽度换行
  let raf = 0;
  const onWin = () => {
    cancelAnimationFrame(raf);
    raf = requestAnimationFrame(() => { fitShell(); try { fit.fit(); } catch (e) { /* ignore */ } });
  };
  window.addEventListener('resize', onWin);
  const ro = new ResizeObserver(onWin);
  ro.observe(host.parentElement);
  sess.cleanup = () => {
    sess.dead = true;
    window.removeEventListener('resize', onWin);
    ro.disconnect();
    try { ws.close(); } catch (e) { /* ignore */ }
    try { term.dispose(); } catch (e) { /* ignore */ }
  };
  term.focus();
}

function tmTeardown() {
  if (TM.sess && TM.sess.cleanup) TM.sess.cleanup();
  TM.sess = null;
}

/* ---------------- 页面 ---------------- */
PAGES.term = async (view) => {
  tmTeardown();
  // 页头单独包一层：下面的主机卡片要有间距，不能和标题栏贴在一起
  view.innerHTML = `<div class="tm-head">${pageHead('SSH 终端', '从面板直连远端 shell，密码每次输入、不落盘',
    `<button class="btn btn-primary" data-act="tm-new">${ico('plus', 13)}新增主机</button>`)}</div>` +
    '<div id="tmBody"></div>';
  await tmRenderList();
};

/* ---------------- 事件 ---------------- */
document.addEventListener('click', async (e) => {
  const t = e.target.closest('[data-act]');
  if (!t) return;
  const act = t.dataset.act;
  if (act.indexOf('tm-') !== 0) return;

  if (act === 'tm-new') { tmOpenForm(null); return; }
  if (act === 'tm-cancel') { tmCloseForm(); return; }
  if (act === 'tm-auth') {
    document.querySelectorAll('.tm-seg-b').forEach((b) => b.classList.toggle('on', b === t));
    const key = document.querySelector('.tm-key');
    if (key) key.style.display = t.dataset.v === 'key' ? '' : 'none';
    return;
  }
  if (act === 'tm-save') { tmSave(t.dataset.id || ''); return; }
  if (act === 'tm-edit') {
    const h = TM.hosts.find((x) => x.id === t.dataset.id);
    if (h) tmOpenForm(h);
    return;
  }
  if (act === 'tm-del') {
    const h = TM.hosts.find((x) => x.id === t.dataset.id);
    if (!h) return;
    const root = document.querySelector('#modalRoot');
    root.innerHTML = `<div class="mask"><div class="modal"><div class="modal-h">删除主机</div>
      <div class="modal-b">确定删除「${esc(h.name)}」（${esc(h.user)}@${esc(h.host)}）？只删这条配置，不影响远端机器。</div>
      <div class="modal-f"><button class="btn" data-act="tm-cancel">取消</button>
      <button class="btn btn-primary" data-act="tm-del-ok" data-id="${esc(h.id)}">删除</button></div></div></div>`;
    root.querySelector('.mask').addEventListener('click', (ev) => {
      if (ev.target.classList.contains('mask')) root.innerHTML = '';
    });
    return;
  }
  if (act === 'tm-del-ok') {
    try {
      await api('/api/ssh/host/delete', { method: 'POST', body: JSON.stringify({ id: t.dataset.id }) });
      tmCloseForm();
      toast('已删除');
      tmRenderList();
    } catch (err) { toast('删除失败：' + err.message, 3000); }
    return;
  }
  if (act === 'tm-test') {
    const h = TM.hosts.find((x) => x.id === t.dataset.id);
    if (!h) return;
    const cred = await tmAskCred(h);
    if (!cred) return;
    const old = t.textContent;
    const run = async (c) => {
      t.disabled = true;
      t.textContent = '连接中…';
      try {
        const r = await api('/api/ssh/test', { method: 'POST', body: JSON.stringify({
          id: h.id, password: c.password || '', passphrase: c.passphrase || '',
        }) });
        toast(`通了：${r.ms} ms · ${r.banner || '无系统信息'}`, 4000);
        if (r.fp && !h.host_key_fp) h.host_key_fp = r.fp;
      } catch (err) {
        const msg = err.message || '原因未知';
        if (!c.passphrase && msg.indexOf('口令') >= 0) {
          const pp = await tmAskSecret({ title: '输入私钥口令', label: `私钥口令（${h.name}）`, placeholder: '没有口令就留空' });
          if (pp) { await run({ password: '', passphrase: pp }); return; }
        }
        toast('连不上：' + msg, 6000);
      } finally {
        t.disabled = false;
        t.textContent = old;
      }
    };
    await run(cred);
    return;
  }
  if (act === 'tm-conn') { tmConnect(t.dataset.id); return; }
  if (act === 'tm-close') {
    tmTeardown();
    tmRenderList();
    return;
  }
  if (act === 'tm-fit') {
    if (TM.sess) { try { TM.sess.fit.fit(); } catch (err) { /* ignore */ } }
    return;
  }
  if (act === 'tm-copy') {
    const sel = TM.sess && TM.sess.term.getSelection();
    if (!sel) { toast('先在终端里选中一段'); return; }
    try {
      await navigator.clipboard.writeText(sel);
      toast('已复制 ' + sel.length + ' 个字符');
    } catch (err) { toast('浏览器不让复制，手动选中吧'); }
    return;
  }
});
