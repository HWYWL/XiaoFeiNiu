/* scripts/regression/retry.mjs —— 「3 秒补公网 IP」重试的行为验收（原 .tmp/retry.mjs）
 *
 * 背景：公网 IP 是后台探测的，首屏可能还没有。前端约定：3 秒后补一次，最多补 2 次，
 * 而且只重画 #rmBody（rmPaint），不许再走整页 render() —— 后者会 clearInterval(S.timer)、
 * pollStopAll() 并重建 #view，用户会看到闪一下、滚动位置丢失、页面轮询被掐掉。
 *
 * 两个场景：
 *   A 留在页面上：重试拿到 v4 后，#view 一次 childList 变更都没有、S.timer 没被换掉、
 *     滚动位置没变、轮询还在跳、请求数 = 1 + 重试次数、无异常。
 *   B 3 秒内切走：定时器触发后不发请求、不写 DOM、不报错。
 *
 * 依赖 fixture 的 WAN_V4_AFTER（scripts/regression/serve_fixture.py 支持）：
 *   WAN_V4_AFTER=1 → 第 1 次没 v4、第 2 次有 v4（默认，正好触发一次重试）
 *   NO_WAN_V4=1    → 永远没有 v4（验证重试上限 2 次后自动停手，请求数 = 1 + 2）
 *
 * 用法：
 *   node scripts/regression/retry.mjs                                   # A + B 都跑
 *   node scripts/regression/retry.mjs --mode=A --expect-retries=1
 *   node scripts/regression/retry.mjs --url=http://127.0.0.1:8901/#/remote --json
 *   node scripts/regression/retry.mjs --expect=red       # 指向改前的构建，期望断言抓到问题
 *
 * 退出码：0 全过；1 有断言失败；2 环境问题。
 */

import { arg, flag, connect, ensureBrowser, withPage, Checks, sleep, DEFAULT_CDP, DEFAULT_EDGE, DEFAULT_URL } from './lib.mjs';

const URL_ = arg('url', DEFAULT_URL);
const MODE = arg('mode', 'both');
const EXPECT_RETRIES = parseInt(arg('expect-retries', '1'), 10);
const EXPECT = arg('expect', 'green');
const API = '/api/remote/overview';

/** 首屏埋点：记录 #view 首子节点、替换 S.timer 做哨兵、挂 MutationObserver */
const INSTRUMENT = `(() => {
  window.__head = document.querySelector('#view').firstElementChild;
  window.__ticks = 0; window.__pollTicks = 0;
  S.timer = setInterval(() => { window.__ticks++; }, 200);
  POLL.__probe = setInterval(() => { window.__pollTicks++; }, 200);
  window.__timer = S.timer;
  window.__mut = 0;
  new MutationObserver((ms) => { window.__mut += ms.length; })
    .observe(document.querySelector('#view'), { childList: true });
  window.__y0 = window.scrollY;
  return { y: window.scrollY, head: window.__head && window.__head.className };
})()`;

const SNAPSHOT = `({
  mut: window.__mut,
  sameHead: window.__head === document.querySelector('#view').firstElementChild,
  sameTimer: window.__timer === S.timer,
  ticks: window.__ticks, pollTicks: window.__pollTicks,
  y: window.scrollY,
  v4: (document.querySelector('#rmBody .rm-ln .mono.v') || {}).textContent || '-',
  doors: document.querySelectorAll('#rmBody .rm-door').length
})`;

const checks = new Checks('retry(' + MODE + ')');
let browser;

const countReq = (conn) =>
  conn.events.filter((e) => e.method === 'Network.requestWillBeSent' && e.params.request.url.includes(API)).length;
const exceptions = (conn) =>
  conn.events
    .filter((e) => e.method === 'Runtime.exceptionThrown')
    .map((e) => e.params.exceptionDetails.exception?.description || e.params.exceptionDetails.text);

async function resetFixture() {
  const origin = new URL(URL_).origin;
  try {
    await fetch(origin + '/__reset');
  } catch {
    throw new Error(`fixture 没起来：${origin}/__reset（先跑 serve_fixture.py，或用 run_all.sh）`);
  }
}

async function runA(conn) {
  console.log('\n== 场景 A：留在页面上等重试');
  let snap;
  // 必须在导航之前清零：WAN_V4_AFTER=1 的语义是「第 1 次没 v4、第 2 次有」
  await resetFixture();
  let base = 0;

  let collected = [];
  await withPage(conn, {
    url: URL_, width: 390, height: 900, mobile: true,
    ready: `!!document.querySelector('#rmBody .rm-doors')`,
    beforeNavigate: async (page) => {
      await page.S('Network.enable');
      base = countReq(conn);
    },
  }, async (page) => {
    const first = await page.evaluate(INSTRUMENT);
    await page.evaluate(`document.querySelector('#rmBody').scrollIntoView(); window.scrollBy(0, 400); 1`);
    first.y = await page.evaluate('window.scrollY');
    first.fetches = countReq(conn) - base;
    console.log(`  首屏 ${JSON.stringify(first)}`);

    for (const t of [1.6, 2.0, 2.0, 2.6]) {
      await sleep(t * 1000);
      const m = await page.evaluate(SNAPSHOT);
      m.fetches = countReq(conn) - base;
      collected.push(m);
      console.log(`  +${JSON.stringify(m)}`);
    }
    snap = { first, marks: collected, base };
  });

  const marks = snap ? snap.marks : [];
  if (!snap || !marks.length) {
    checks.add('A: 采样', false, '没拿到任何快照');
    return;
  }
  const { first } = snap;
  const last = snap.marks[snap.marks.length - 1];

  checks.add('A: 页头没被替换（没走整页 render）', marks.every((m) => m.sameHead), `sameHead=${marks.map((m) => m.sameHead).join(',')}`);
  checks.add('A: S.timer 没被清掉/换掉', marks.every((m) => m.sameTimer), `sameTimer=${marks.map((m) => m.sameTimer).join(',')}`);
  checks.add('A: #view 无 childList 变更', marks.every((m) => m.mut === 0), `mut=${marks.map((m) => m.mut).join(',')}`);
  checks.add('A: 滚动位置保住', marks.every((m) => m.y === first.y), `y ${first.y} → ${marks.map((m) => m.y).join(',')}`);
  checks.add('A: 页面轮询还在跳', last.ticks > 0 && last.ticks > marks[0].ticks, `ticks=${marks.map((m) => m.ticks).join(',')}`);
  checks.add('A: 轮询哨兵还在跳', last.pollTicks > 0 && last.pollTicks > marks[0].pollTicks, `pollTicks=${marks.map((m) => m.pollTicks).join(',')}`);
  checks.add('A: 重试真的把 v4 补上了', last.v4 !== '-' && last.v4.length > 0, `v4=${last.v4}`);
  checks.eq('A: 请求数 = 1 + 重试次数', last.fetches, 1 + EXPECT_RETRIES);
  checks.add('A: 无未捕获异常', exceptions(conn).length === 0, exceptions(conn).join(' | '));
  checks.add('A: 门卡没被清空', last.doors >= 3, `doors=${last.doors}`);
}

async function runB(conn) {
  console.log('\n== 场景 B：3 秒内切走');
  let out = null;
  await resetFixture();
  let base = 0;
  await withPage(conn, {
    url: URL_, width: 390, height: 900, mobile: true,
    ready: `!!document.querySelector('#rmBody .rm-doors')`,
    beforeNavigate: async (page) => {
      await page.S('Network.enable');
      base = countReq(conn);
    },
  }, async (page) => {
    const before = countReq(conn) - base;
    await page.evaluate(`go('home'); 1`);
    await sleep(6500);
    const after = await page.evaluate(`({
      page: document.querySelector('#view').dataset.page || '',
      hasRemoteBody: !!document.querySelector('#rmBody'),
      hasSumbar: !!document.querySelector('.rm-sumbar'),
    })`);
    after.apiRequests = [before, countReq(conn) - base];
    out = after;
    console.log(`  切走 6.5s 后 ${JSON.stringify(after)}`);
  });

  if (!out) {
    checks.add('B: 采样', false, '没拿到结果');
    return;
  }
  checks.eq('B: 已经切到首页', out.page, 'home');
  checks.add('B: 切走后 #rmBody 已移除', out.hasRemoteBody === false, `hasRemoteBody=${out.hasRemoteBody}`);
  checks.add('B: 切走后没有残留侧栏', out.hasSumbar === false, `hasSumbar=${out.hasSumbar}`);
  checks.add('B: 切走后不再发 overview 请求', out.apiRequests[1] <= out.apiRequests[0],
    `请求数 ${out.apiRequests[0]} → ${out.apiRequests[1]}`);
  checks.add('B: 无未捕获异常', exceptions(conn).length === 0, exceptions(conn).join(' | '));
}

try {
  browser = await ensureBrowser({ cdp: arg('cdp', DEFAULT_CDP), edge: arg('edge', DEFAULT_EDGE) });
  const conn = await connect(browser.base);

  if (MODE === 'A' || MODE === 'both') await runA(conn);
  if (MODE === 'B' || MODE === 'both') await runB(conn);

  await conn.close();
} catch (e) {
  console.error('环境错误：' + (e?.stack || e));
  if (browser) await browser.stop();
  process.exit(2);
}

const s = checks.summary();
checks.emitJSON({ url: URL_, mode: MODE, expectRetries: EXPECT_RETRIES });
if (browser.spawned) await browser.stop();

if (EXPECT === 'red') process.exit(s.fail > 0 ? 0 : 1);
process.exit(s.fail === 0 ? 0 : 1);
