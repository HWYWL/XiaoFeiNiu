/* scripts/regression/lib.mjs —— 三个 CDP 验收脚本共用的小工具
 *
 * 目标：每个脚本都能单独跑（自己起 headless Edge），也能被 run_all.sh 复用
 * （外部起好 Edge，脚本通过 CDP_URL 连上去）。
 *
 * 约定：
 *   --cdp=http://127.0.0.1:8922   已有 CDP 端点；不给就自己起一个
 *   --url=http://127.0.0.1:8900/#/remote   目标页面
 *   --edge=<path>                 浏览器可执行文件路径
 *   --json                        机器可读输出（写到 stdout 最后一行 JSON，方便 jq）
 *   --out=<dir>                   产物目录（截图 / 抓下来的 HTML），默认 scripts/regression/.out
 *
 * 环境变量同义：CDP_URL / PAGE_URL / EDGE_PATH / OUT_DIR
 * 断言失败一律以非零码退出，不许「打印个 WARN 就算过」。
 */

import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export const HERE = path.dirname(fileURLToPath(import.meta.url));
// --out=<dir> 优先，其次 OUT_DIR 环境变量，最后默认 .out/
export const OUT = (() => {
  const hit = process.argv.find((a) => a.startsWith('--out='));
  return (hit && hit.slice(6)) || process.env.OUT_DIR || path.join(HERE, '.out');
})();
export const DEFAULT_EDGE =
  process.env.EDGE_PATH ||
  'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe';
export const DEFAULT_CDP = process.env.CDP_URL || 'http://127.0.0.1:8922';
export const DEFAULT_URL = process.env.PAGE_URL || 'http://127.0.0.1:8900/#/remote';

const argv = process.argv.slice(2);

/** 取命令行参数：--name 是开关，--name=value 带值 */
export function arg(name, def = undefined) {
  const hit = argv.find((a) => a === `--${name}` || a.startsWith(`--${name}=`));
  if (hit === undefined) return def;
  if (hit === `--${name}`) return true;
  return hit.slice(name.length + 3);
}

export function flag(name) {
  return argv.includes(`--${name}`);
}

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

/* ---------------- CDP ---------------- */

async function httpJSON(url, timeoutMs = 5000) {
  const ac = new AbortController();
  const t = setTimeout(() => ac.abort(), timeoutMs);
  try {
    const r = await fetch(url, { signal: ac.signal });
    if (!r.ok) throw new Error(`HTTP ${r.status} ${url}`);
    return await r.json();
  } finally {
    clearTimeout(t);
  }
}

export async function cdpVersion(base) {
  try {
    return await httpJSON(base + '/json/version', 1500);
  } catch {
    return null;
  }
}

/**
 * 连上一个 CDP 端点。返回 { send, page(url, opts, fn), newTarget, close }
 */
export async function connect(base) {
  const ver = await cdpVersion(base);
  if (!ver) throw new Error(`CDP 端点连不上：${base}（先跑 scripts/regression/run_all.sh，或确认 Edge 带 --remote-debugging-port 在跑）`);

  const pend = new Map();
  const events = [];
  let id = 0;
  const ws = new WebSocket(ver.webSocketDebuggerUrl);
  await new Promise((res, rej) => {
    ws.onopen = res;
    ws.onerror = () => rej(new Error('CDP WebSocket 握手失败'));
    ws.onmessage = (ev) => {
      const m = JSON.parse(ev.data);
      if (m.id && pend.has(m.id)) {
        const p = pend.get(m.id);
        pend.delete(m.id);
        m.error ? p.rej(new Error(JSON.stringify(m.error))) : p.res(m.result);
        return;
      }
      if (m.method) events.push(m);
    };
  });

  const send = (method, params = {}, sessionId) =>
    new Promise((res, rej) => {
      const msgId = ++id;
      pend.set(msgId, { res, rej });
      ws.send(JSON.stringify({ id: msgId, method, params, sessionId }));
    });

  const targets = [];
  async function openTarget() {
    const { targetId } = await send('Target.createTarget', { url: 'about:blank' });
    const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true });
    targets.push(targetId);
    const S = (m, p) => send(m, p, sessionId);
    const evaluate = async (expression, awaitPromise = false) => {
      const r = await S('Runtime.evaluate', { expression, returnByValue: true, awaitPromise });
      if (r.exceptionDetails) {
        throw new Error('页面内 JS 异常：' + JSON.stringify(r.exceptionDetails.exception?.description || r.exceptionDetails.text));
      }
      return r.result.value;
    };
    return { targetId, S, evaluate };
  }

  async function close() {
    for (const t of targets) {
      try {
        await send('Target.closeTarget', { targetId: t });
      } catch {
        /* 目标可能已随浏览器退出 */
      }
    }
    try {
      ws.close();
    } catch {
      /* ignore */
    }
  }

  return { send, openTarget, close, events };
}

/* ---------------- 浏览器 ---------------- */

async function portOpen(base) {
  return (await cdpVersion(base)) !== null;
}

/**
 * 确保有 CDP 可用：已有就复用，没有就自己起一个 headless Edge。
 * 返回 { base, stop() }
 */
export async function ensureBrowser({ cdp = DEFAULT_CDP, edge = DEFAULT_EDGE, profile } = {}) {
  if (await portOpen(cdp)) return { base: cdp, spawned: false, stop: async () => {} };

  if (!fs.existsSync(edge)) {
    throw new Error(`浏览器不存在：${edge}\n  可用 --edge=<path> 或 EDGE_PATH 指定 Edge/Chrome 路径`);
  }
  const port = Number(new URL(cdp).port || 9222);
  const prof = profile || fs.mkdtempSync(path.join(os.tmpdir(), 'xfn-cdp-'));
  const child = spawn(
    edge,
    [
      '--headless=new',
      `--remote-debugging-port=${port}`,
      `--user-data-dir=${prof}`,
      '--disable-gpu',
      '--hide-scrollbars',
      '--no-first-run',
      '--no-default-browser-check',
      '--disable-extensions',
      '--disable-background-networking',
      'about:blank',
    ],
    { stdio: 'ignore' }
  );
  let exited = false;
  child.on('exit', () => {
    exited = true;
  });

  for (let i = 0; i < 100; i++) {
    if (await portOpen(cdp)) break;
    if (exited) throw new Error(`浏览器启动后立即退出（${edge}）`);
    await sleep(150);
  }
  if (!(await portOpen(cdp))) {
    try {
      child.kill();
    } catch {
      /* ignore */
    }
    throw new Error(`等了 15 秒，CDP 端口 ${port} 仍未就绪：${cdp}`);
  }

  return {
    base: cdp,
    spawned: true,
    stop: async () => {
      try {
        child.kill();
      } catch {
        /* ignore */
      }
      await sleep(300);
      try {
        fs.rmSync(prof, { recursive: true, force: true });
      } catch {
        /* ignore */
      }
    },
  };
}

/* ---------------- 页面操作 ---------------- */

/**
 * 开一个新标签页 → 设视口 → 导航 → 等 ready 表达式 → 执行 fn → 关页
 */
export async function withPage(conn, { url, width = 390, height = 900, mobile = true, ready, readyTimeout = 12000, beforeNavigate }, fn) {
  const page = await conn.openTarget();
  try {
    await page.S('Page.enable');
    await page.S('Runtime.enable');
    await page.S('Emulation.setDeviceMetricsOverride', {
      width, height, deviceScaleFactor: 1, mobile,
    });
    if (beforeNavigate) await beforeNavigate(page);
    await page.S('Page.navigate', { url });
    if (ready) {
      const ok = await page.evaluate(
        `(async () => {
          for (let i = 0; i < ${Math.ceil(readyTimeout / 100)}; i++) {
            try { if (${ready}) return true; } catch (e) {}
            await new Promise((r) => setTimeout(r, 100));
          }
          return false;
        })()`,
        true
      );
      if (!ok) throw new Error(`等待页面就绪超时：${ready}`);
    }
    await page.evaluate(
      `(async () => {
        try { await document.fonts.ready; } catch (e) {}
        document.getAnimations().forEach((a) => { try { a.finish(); } catch (e) {} });
        return 1;
      })()`,
      true
    );
    return await fn(page);
  } finally {
    try {
      await conn.send('Target.closeTarget', { targetId: page.targetId });
    } catch {
      /* ignore */
    }
  }
}

/* ---------------- 结果收集与输出 ---------------- */

export class Checks {
  constructor(title) {
    this.title = title;
    this.rows = [];
  }

  add(name, ok, detail = '') {
    this.rows.push({ name, ok, detail: String(detail) });
    const mark = ok === true ? 'ok  ' : ok === 'skip' ? 'skip' : 'FAIL';
    console.log(`  [${mark}] ${name}${detail ? '  ' + detail : ''}`);
    return ok;
  }

  /** 数值比较，自带容差 */
  near(name, got, want, tol = 1, unit = '') {
    const ok = Math.abs(got - want) <= tol;
    return this.add(name, ok, `${got}${unit} 期望 ${want}±${tol}${unit}`);
  }

  eq(name, got, want) {
    return this.add(name, got === want, `${JSON.stringify(got)} 期望 ${JSON.stringify(want)}`);
  }

  get failed() {
    return this.rows.filter((r) => r.ok !== true && r.ok !== 'skip');
  }

  get skipped() {
    return this.rows.filter((r) => r.ok === 'skip');
  }

  summary() {
    const pass = this.rows.filter((r) => r.ok === true).length;
    const fail = this.failed.length;
    const skip = this.skipped.length;
    console.log(`\n${this.title}: ${pass} 通过 / ${fail} 失败 / ${skip} 跳过`);
    if (fail) {
      console.log('失败项：');
      for (const r of this.failed) console.log(`  - ${r.name}  ${r.detail}`);
    }
    return { pass, fail, skip };
  }

  emitJSON(extra = {}) {
    if (!flag('json')) return;
    console.log('\n@@JSON@@' + JSON.stringify({ title: this.title, rows: this.rows, ...extra }));
  }
}

export function ensureOutDir() {
  fs.mkdirSync(OUT, { recursive: true });
  return OUT;
}

export function saveArtifact(name, data) {
  const p = path.join(ensureOutDir(), name);
  fs.writeFileSync(p, data);
  return p;
}
