/* scripts/regression/paint_identity.mjs —— #rmBody 的 HTML 逐字节比对（原 .tmp/paint_identity.mjs）
 *
 * 用来证明「3 秒补公网 IP 只是搬家，没有悄悄改渲染结果」：
 *   抓 #rmBody.innerHTML，先把会随时间变的文案归一化（同步时间、N 秒/分钟/小时/天前），
 *   再逐字节比较。任何标签结构、class、属性、文案的改动都会被抓出来。
 *
 * 三种用法：
 *   node scripts/regression/paint_identity.mjs                       # 同一次运行抓两遍，要求逐字节一致
 *   node scripts/regression/paint_identity.mjs --save=after          # 存成 .out/rmbody-after.html
 *   node scripts/regression/paint_identity.mjs --baseline=.out/rmbody-before.html
 *
 * 改版验收的标准流程：
 *   1) 改之前：--save=before
 *   2) 改之后：--baseline=.out/rmbody-before.html
 *   有差异会打印首个差异位置和两段上下文，并以非零码退出。
 *
 * 退出码：0 一致；1 不一致或抓不到内容；2 环境问题。
 */

import fs from 'node:fs';
import path from 'node:path';
import {
  arg, flag, connect, ensureBrowser, withPage, Checks, saveArtifact, DEFAULT_CDP, DEFAULT_URL, DEFAULT_EDGE, OUT,
} from './lib.mjs';

const URL_ = arg('url', DEFAULT_URL);
const RUNS = parseInt(arg('runs', '2'), 10);
const SAVE = arg('save', '');
const BASELINE = arg('baseline', '');

const READY = `!!(document.querySelector('#rmBody .rm-doors') &&
                 document.querySelector('#rmBody table.rm-cert') &&
                 document.querySelector('#rmBody .rm-nums'))`;

const CAPTURE = `(() => {
  const box = document.querySelector('#rmBody');
  if (!box) return { ok: false, reason: '没有 #rmBody' };
  let h = box.innerHTML;
  h = h.replace(/同步于 \\d{1,2}:\\d{2}(:\\d{2})?/g, '同步于 <T>')
       .replace(/\\d+ ?(秒|分钟|小时|天)前/g, '<AGO>')
       .replace(/\\d{4}-\\d{2}-\\d{2} \\d{2}:\\d{2}:\\d{2}/g, '<TS>')
       .replace(/\\r\\n/g, '\\n');
  return {
    ok: true,
    html: h,
    len: h.length,
    doors: box.querySelectorAll('.rm-door').length,
    proxyRows: box.querySelectorAll('table.rm-proxy tbody tr').length,
    certRows: box.querySelectorAll('table.rm-cert tbody tr').length,
  };
})()`;

// 行尾统一成 LF 再比对：git 的 autocrlf 会把基线文件存成 CRLF，那不是渲染差异
const lf = (s) => s.replace(/\r\n/g, '\n');const checks = new Checks('paint_identity');
let browser;
const captures = [];
let firstMeta = null;

try {
  browser = await ensureBrowser({ cdp: arg('cdp', DEFAULT_CDP), edge: arg('edge', DEFAULT_EDGE) });
  const conn = await connect(browser.base);

  const runs = SAVE || BASELINE ? 1 : Math.max(1, RUNS);
  for (let i = 0; i < runs; i++) {
    const cap = await withPage(conn, { url: URL_, width: 1241, height: 900, mobile: false, ready: READY }, async (page) => {
      await page.evaluate(`document.getAnimations().forEach((a) => { try { a.finish(); } catch (e) {} }); 1`);
      return await page.evaluate(CAPTURE);
    });
    if (!cap || !cap.ok) throw new Error('抓不到 #rmBody：' + (cap && cap.reason));
    captures.push(cap);
    firstMeta = cap;
    console.log(`  第 ${i + 1} 次抓取：${cap.len} 字符，门卡 ${cap.doors}，代理行 ${cap.proxyRows}，证书行 ${cap.certRows}`);
  }

  await conn.close();
} catch (e) {
  console.error('环境错误：' + (e?.stack || e));
  if (browser) await browser.stop();
  process.exit(2);
}

/* ---------------- 内容完整性 ---------------- */

checks.add('抓到 #rmBody 内容', captures[0].len > 2000, `${captures[0].len} 字符`);
checks.add('门卡 ≥3 张', firstMeta.doors >= 3, `${firstMeta.doors}`);
checks.add('反向代理表有行', firstMeta.proxyRows > 0, `${firstMeta.proxyRows}`);
checks.add('证书表有行', firstMeta.certRows > 0, `${firstMeta.certRows}`);
checks.add('不含未归一化的相对时间', !/\d+ ?(秒|分钟|小时|天)前/.test(captures[0].html),
  (captures[0].html.match(/\d+ ?(秒|分钟|小时|天)前/) || [''])[0]);

/* ---------------- 保存 / 比对 ---------------- */

function describeDiff(a, b) {
  const n = Math.min(a.length, b.length);
  let i = 0;
  while (i < n && a[i] === b[i]) i++;
  const ctx = (s) => JSON.stringify(s.slice(Math.max(0, i - 60), i + 80));
  return [
    `首个差异位置 ${i}（长度 ${a.length} vs ${b.length}）`,
    `  基准：${ctx(a)}`,
    `  本次：${ctx(b)}`,
  ].join('\n');
}

if (SAVE) {
  const p = saveArtifact(`rmbody-${SAVE}.html`, captures[0].html);
  console.log(`\n已保存：${p}`);
}

if (BASELINE) {
  const bp = path.isAbsolute(BASELINE) ? BASELINE : path.resolve(process.cwd(), BASELINE);
  if (!fs.existsSync(bp)) {
    checks.add('基线文件存在', false, bp);
  } else {
    const base = lf(fs.readFileSync(bp, 'utf8'));
    const same = base === captures[0].html;
    checks.add('#rmBody 与基线逐字节一致', same, same ? `${base.length} 字符` : describeDiff(base, captures[0].html));
    if (!same && flag('diff-out')) {
      saveArtifact(`rmbody-diff-${Date.now()}.html`, captures[0].html);
    }
  }
} else if (captures.length > 1) {
  let allSame = true;
  for (let i = 1; i < captures.length; i++) {
    if (lf(captures[i].html) !== captures[0].html) {
      allSame = false;
      checks.add(`第 ${i + 1} 次抓取与第 1 次逐字节一致`, false, describeDiff(captures[0].html, captures[i].html));
    }
  }
  if (allSame) checks.add(`连抓 ${captures.length} 次逐字节一致`, true, `${captures[0].len} 字符`);
}

const s = checks.summary();
checks.emitJSON({ url: URL_, runs: captures.length, len: firstMeta.len, out: OUT });
if (browser.spawned) await browser.stop();
process.exit(s.fail === 0 ? 0 : 1);
