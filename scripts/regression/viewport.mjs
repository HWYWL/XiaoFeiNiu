/* scripts/regression/viewport.mjs —— 响应式布局验收（原 .tmp/assert.mjs）
 *
 * 测什么：
 *   1) 八档宽度（默认 320/360/390/820/821/900/1240/1241）documentElement 不横向溢出
 *   2) `#view *` 里没有「自身溢出、祖辈也没裁掉」的游离元素（表格/门卡塞爆卡片的典型症状）
 *   3) 移动端（≤820）几何：底部 tabbar 悬浮胶囊贴底 8px、高 58、落在视口内且是命中目标；
 *      页头 .sf-bar 高 56 且不超出视口；侧栏隐藏
 *   4) 桌面端（>820）：tabbar 隐藏、侧栏可见
 *   5) 821 / 1241 两点的表格 CSS 基线（thead 视觉隐藏、th/td padding）——改样式最容易碰坏的地方
 *
 * 用法：
 *   node scripts/regression/viewport.mjs                       # 自己起 headless Edge
 *   node scripts/regression/viewport.mjs --cdp=http://127.0.0.1:8922 --url=http://127.0.0.1:8900/#/remote
 *   node scripts/regression/viewport.mjs --widths=320,390,1241 --json --shot
 *
 * 退出码：0 全过；1 有断言失败；2 环境问题（浏览器/CDP/页面起不来）。
 */

import path from 'node:path';
import {
  arg, flag, connect, ensureBrowser, withPage, Checks, sleep, saveArtifact, DEFAULT_CDP, DEFAULT_URL, DEFAULT_EDGE,
} from './lib.mjs';

const URL_ = arg('url', DEFAULT_URL);
const WIDTHS = String(arg('widths', '320,360,390,820,821,900,1240,1241'))
  .split(',')
  .map((x) => parseInt(x.trim(), 10))
  .filter((n) => n > 0);
const MOBILE_MAX = parseInt(arg('mobile-max', '820'), 10);
const EXPECT = arg('expect', 'green'); // red = 故意指向改前的构建，用来证明这套断言抓得住 bug

const WAIT = `!!(document.querySelector('#rmBody .rm-doors') &&
              document.querySelector('#rmBody table.rm-cert') &&
              document.querySelector('#rmBody .rm-nums'))`;

const OVERFLOW = `(() => {
  const de = document.documentElement;
  const cs = getComputedStyle.bind(window);
  const loose = [];
  for (const el of document.querySelectorAll('#view *')) {
    if (el.scrollWidth - el.clientWidth <= 1) continue;
    if (cs(el).overflowX !== 'visible') continue;
    let clipped = false;
    for (let p = el.parentElement; p && p.id !== 'view'; p = p.parentElement) {
      if (cs(p).overflowX !== 'visible') { clipped = true; break; }
    }
    if (!clipped) {
      loose.push(el.tagName.toLowerCase() + '.' + (el.getAttribute('class') || '').split(/\\s+/).filter(Boolean).join('.'));
    }
  }
  return { sw: de.scrollWidth, cw: de.clientWidth, vw: innerWidth, loose: loose.slice(0, 20), looseCount: loose.length };
})()`;

const MOBILE_GEO = `(() => {
  const vw = innerWidth, vh = innerHeight;
  const tab = document.querySelector('#mtab');
  const cs = getComputedStyle(tab);
  const r = tab.getBoundingClientRect();
  const mid = document.elementFromPoint(Math.round(r.left + r.width / 2), Math.round(r.top + r.height / 2));
  const bar = document.querySelector('#view > .sf-bar');
  const br = bar && bar.getBoundingClientRect();
  const side = document.querySelector('.sidebar');
  const view = document.querySelector('#view');
  return {
    vw, vh,
    tabDisplay: cs.display, tabPosition: cs.position, tabZ: parseInt(cs.zIndex || '0', 10),
    tabH: +r.height.toFixed(1), tabW: +r.width.toFixed(1), tabLeft: +r.left.toFixed(1),
    tabRight: +r.right.toFixed(1), tabBottomGap: +(vh - r.bottom).toFixed(1),
    tabLinks: tab.querySelectorAll('a').length,
    tabHit: !!(mid && tab.contains(mid)),
    barH: br ? +br.height.toFixed(1) : null,
    barW: br ? +br.width.toFixed(1) : null,
    barTop: br ? +br.top.toFixed(1) : null,
    sidebarDisplay: side ? getComputedStyle(side).display : null,
    viewScrollW: view.scrollWidth,
  };
})()`;

const DESKTOP_GEO = `(() => {
  const tab = document.querySelector('#mtab');
  const side = document.querySelector('.sidebar');
  return {
    vw: innerWidth,
    tabDisplay: getComputedStyle(tab).display,
    sidebarDisplay: side ? getComputedStyle(side).display : null,
    barH: (() => { const b = document.querySelector('#view > .sf-bar'); return b ? +b.getBoundingClientRect().height.toFixed(1) : null; })(),
  };
})()`;

const TABLE_CSS = `(() => {
  const cs = getComputedStyle.bind(window);
  const thead = document.querySelector('.rm-tb thead');
  const th = document.querySelector('.rm-tb th');
  const td = document.querySelector('.rm-tb tbody td');
  const row = document.querySelector('.rm-tb tbody tr');
  if (!thead || !th || !td || !row) return null;
  return {
    theadPosition: cs(thead).position,
    theadClip: cs(thead).clipPath,
    thPadding: cs(th).padding,
    thWhiteSpace: cs(th).whiteSpace,
    tdPadding: cs(td).padding,
    trDisplay: cs(row).display,
  };
})()`;

const REGION = `(() => {
  const panels = [...document.querySelectorAll('#rmBody > .panel')];
  const proxy = panels.find((p) => p.querySelector('table.rm-proxy')) || panels[panels.length - 2];
  const cert = panels.find((p) => p.querySelector('table.rm-cert')) || panels[panels.length - 1];
  if (!proxy || !cert) return null;
  const a = proxy.getBoundingClientRect(), b = cert.getBoundingClientRect();
  return { x: Math.floor(a.x), y: Math.floor(a.y + scrollY), w: Math.ceil(a.width), h: Math.ceil(b.bottom - a.top) };
})()`;

const checks = new Checks('viewport');
let browser;

try {
  browser = await ensureBrowser({ cdp: arg('cdp', DEFAULT_CDP), edge: arg('edge', DEFAULT_EDGE) });
  const conn = await connect(browser.base);

  const out = { url: URL_, widths: {}, css: {}, geo: {} };

  await withPage(conn, { url: URL_, width: 390, height: 900, mobile: true, ready: WAIT }, async (page) => {
    for (const w of WIDTHS) {
      await page.S('Emulation.setDeviceMetricsOverride', {
        width: w, height: 900, deviceScaleFactor: 1, mobile: w <= MOBILE_MAX,
      });
      await sleep(250);
      const m = await page.evaluate(OVERFLOW);
      out.widths[w] = m;

      const label = String(w).padStart(5);
      const overflow = m.sw - m.cw;
      console.log(`\n== ${label}  scrollWidth ${m.sw} / clientWidth ${m.cw}  溢出 ${overflow}  游离元素 ${m.looseCount}`);
      checks.add(`${w}: 无横向溢出`, overflow <= 1 && m.sw <= m.vw + 1, `溢出 ${overflow}px`);
      checks.add(`${w}: 无游离溢出元素`, m.looseCount === 0, m.loose.slice(0, 4).join(' , ') || 'clean');

      if (w <= MOBILE_MAX) {
        const g = await page.evaluate(MOBILE_GEO);
        out.geo[w] = g;
        checks.eq(`${w}: tabbar display`, g.tabDisplay, 'flex');
        checks.eq(`${w}: tabbar position`, g.tabPosition, 'fixed');
        checks.near(`${w}: tabbar 高度`, g.tabH, 58, 1, 'px');
        checks.near(`${w}: tabbar 宽度 = 视口-20`, g.tabW, g.vw - 20, 1, 'px');
        checks.near(`${w}: tabbar 左边距 10`, g.tabLeft, 10, 1, 'px');
        checks.near(`${w}: tabbar 贴底 8`, g.tabBottomGap, 8, 1, 'px');
        checks.add(`${w}: tabbar 在视口内`, g.tabRight <= g.vw + 1 && g.tabBottomGap >= -1, `right=${g.tabRight} vw=${g.vw}`);
        checks.add(`${w}: tabbar 有 ≥3 个入口`, g.tabLinks >= 3, `${g.tabLinks} 个`);
        checks.add(`${w}: tabbar 未被遮挡（命中测试）`, g.tabHit, g.tabHit ? '' : 'elementFromPoint 落点不在 tabbar 里');
        checks.add(`${w}: z-index ≥ 10`, g.tabZ >= 10, `z=${g.tabZ}`);
        checks.near(`${w}: 页头 .sf-bar 高 56`, g.barH, 56, 1, 'px');
        checks.add(`${w}: 页头不超出视口`, g.barW !== null && g.barW <= g.vw - 8 + 1 && g.barTop >= 0,
          `barW=${g.barW} barTop=${g.barTop} vw=${g.vw}`);
        checks.eq(`${w}: 侧栏隐藏`, g.sidebarDisplay, 'none');
      } else {
        const g = await page.evaluate(DESKTOP_GEO);
        out.geo[w] = g;
        checks.eq(`${w}: tabbar 隐藏`, g.tabDisplay, 'none');
        checks.add(`${w}: 侧栏可见`, g.sidebarDisplay !== 'none', `display=${g.sidebarDisplay}`);
        checks.near(`${w}: 页头 .sf-bar 高 56`, g.barH, 56, 1, 'px');
      }

      if (w === 820 || w === 821 || w === 1241) {
        const css = await page.evaluate(TABLE_CSS);
        out.css[w] = css;
        if (!css) {
          checks.add(`${w}: 表格 CSS 基线`, false, '页面里找不到 .rm-tb thead/th/td');
        } else {
          console.log(`         th padding=${css.thPadding}  td padding=${css.tdPadding}  tr=${css.trDisplay}  thead=${css.theadPosition}/${css.theadClip}`);
          if (w <= 820) {
            // ≤820：表头视觉隐藏、行改 grid 卡、td 内边距清零（否则长 URL 顶破轨道）
            checks.add(`${w}: 表头视觉隐藏`, css.theadPosition === 'absolute' && css.theadClip !== 'none',
              `position=${css.theadPosition} clip-path=${css.theadClip}`);
            checks.add(`${w}: 行改 grid 布局`, css.trDisplay === 'grid', `tr display=${css.trDisplay}`);
            checks.add(`${w}: td 内边距清零`, css.tdPadding === '0px', `td padding=${css.tdPadding}`);
          } else {
            // 821 起回到真表格：表头可见、行 table-row、td 回 10px（table.tb 特异性更高）、th 8px 10px
            checks.add(`${w}: 表头可见`, css.theadPosition === 'static' && css.theadClip === 'none',
              `position=${css.theadPosition} clip-path=${css.theadClip}`);
            checks.add(`${w}: 行用表格布局`, css.trDisplay === 'table-row', `tr display=${css.trDisplay}`);
            checks.add(`${w}: td 基线内边距`, css.tdPadding === '10px', `td padding=${css.tdPadding}`);
          }
          checks.add(`${w}: th 不换行`, css.thWhiteSpace === 'nowrap', `white-space=${css.thWhiteSpace}`);
          checks.add(`${w}: th 基线内边距`, css.thPadding === '8px 10px', `th padding=${css.thPadding}`);
        }
      }
    }

    if (flag('shot')) {
      await page.S('Emulation.setDeviceMetricsOverride', { width: 1241, height: 1000, deviceScaleFactor: 1, mobile: false });
      await sleep(300);
      await page.evaluate(`document.getAnimations().forEach((a) => { try { a.finish(); } catch (e) {} }); 1`);
      await sleep(200);
      const box = await page.evaluate(REGION);
      if (box && box.w > 0 && box.h > 0) {
        const shot = await page.S('Page.captureScreenshot', {
          format: 'png', captureBeyondViewport: true, fromSurface: true,
          clip: { x: box.x, y: box.y, width: box.w, height: box.h, scale: 1 },
        });
        const f = saveArtifact('region-1241.png', Buffer.from(shot.data, 'base64'));
        console.log(`\n区域截图：${f}`);
        out.shot = path.relative(process.cwd(), f);
      }
    }
  });

  if (flag('shot') || flag('json')) {
    saveArtifact('viewport.json', JSON.stringify(out, null, 1));
  }

  await conn.close();
} catch (e) {
  console.error('环境错误：' + (e?.stack || e));
  if (browser) await browser.stop();
  process.exit(2);
}

const s = checks.summary();
checks.emitJSON({ url: URL_, widths: WIDTHS });
if (browser.spawned) await browser.stop();

// --expect=red：脚本应该抓到问题才算「按预期工作」
if (EXPECT === 'red') {
  process.exit(s.fail > 0 ? 0 : 1);
}
process.exit(s.fail === 0 ? 0 : 1);
