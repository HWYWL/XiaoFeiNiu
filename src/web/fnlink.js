/* 飞牛系统深链（fnLink / fnBtn）
 *
 * 面板以应用用户（run-as: package）运行，SMART、服务启停、防火墙、应用中心写操作、
 * 桌面图标这些系统级动作必然失败。这些位置不再只留一句「需要系统权限」，而是给一个
 * 跳到飞牛自己的页面的按钮，用户在飞牛那边一次点完。
 *
 * 地址是实测出来的，不是猜的（依据写在各 kind 后面）：
 *   storage   /storage   飞牛主包（/usr/trim/www/assets/index-*.js）的路由表里就有
 *                        path:`storage`，子路由 mode / utils，前端组件是 storage-*.js，
 *                        页面即「存储 → 硬盘管理」，S.M.A.R.T 检测、通电时长、健康状态
 *                        都在这里（locale apps/storage.json）。服务端由 nginx 的
 *                        error_page 404 /index.html 兜底返回 SPA，直接打开能正常渲染。
 *   services  /          飞牛没有「服务」独立页面：开关散在各应用自己的设置里；
 *   firewall  /          防火墙在桌面「设置 → 安全 → 防火墙」（locale safety.firewall）；
 *   desktop   /          飞牛桌面本身。
 * 找不到真实地址的一律退化为 origin + '/'，宁可把用户送到桌面，也不给一个打不开的链接。
 *
 * 只有「这一步点下去真能接着做」的 kind 才给按钮（btn: true）。
 * appcenter 属于反例：/app-center 只是后台 API（未登录 401），应用中心是桌面窗口应用，
 * 桌面上的入口没法用 URL 直达，所以它没有按钮，只保留页面里原有的中文说明——
 * 少一个把人送到桌面还得自己找的按钮，比多一个好。
 *
 * 用法（经典脚本，必须在 app.js 之前引入，页面脚本都靠它）：
 *   fnLink('storage')              → 'http://nas:5666/storage'
 *   fnBtn('storage')               → 一个 .btn.btn-sm 的深链按钮（HTML 串）
 *   fnBtn('firewall', '打开飞牛桌面') → 自定义文案
 * 非飞牛环境（PERM.fnos 为假）、或该 kind 没有可用入口时，fnBtn 返回空串。
 */
'use strict';

var FN_LINK = {
  // 飞牛「存储」页：硬盘健康、S.M.A.R.T 检测都在这儿，是真正能解决问题的落点
  storage: { path: '/storage', label: '去飞牛存储页', hint: '飞牛「存储」→ 硬盘管理：S.M.A.R.T 检测、通电时长、健康状态', btn: true },
  // 下面三个只到桌面：飞牛没有对应的独立地址，title 里写清下一步点哪儿
  services: { path: '/', label: '打开飞牛桌面', hint: '服务开关在各应用自己的设置里，桌面上逐个应用点进去改', btn: true },
  firewall: { path: '/', label: '打开飞牛桌面', hint: '桌面 →「设置」→ 安全 → 防火墙', btn: true },
  desktop: { path: '/', label: '打开飞牛桌面', hint: '桌面图标在飞牛桌面上增删，面板这边只能读', btn: true },
  // 应用中心没有可直达的地址，只供 fnLink 取 URL；按钮一律不给
  appcenter: { path: '/', label: '打开飞牛桌面', hint: '应用中心是桌面上的窗口应用，没有可直达的地址', btn: false },
};

/* 是否飞牛环境：boot() 里拿到 /api/perm 之后 PERM.fnos 才有值，
   没拿到（老后端）或还在 TDZ 时按「是」处理，宁可多显示一个按钮。 */
function fnOnFnOS() {
  try {
    return typeof PERM === 'undefined' ? true : !!PERM.fnos;
  } catch (e) {
    return true;
  }
}

function fnLink(kind) {
  var it = FN_LINK[kind] || FN_LINK.desktop;
  return location.origin + it.path;
}

/* 深链按钮：沿用现有 .btn / .btn-sm，不新增颜色字号圆角，图标不掺和。
   onclick 里 stopPropagation 是为了不被外层 data-act 行（比如应用商店的列表行）吃掉。 */
function fnBtn(kind, text) {
  var it = FN_LINK[kind] || FN_LINK.desktop;
  if (!it.btn) return '';
  if (!fnOnFnOS()) return '';
  return '<a class="btn btn-sm" href="' + fnLink(kind) + '" target="_blank" rel="noopener"' +
    ' data-fn-link="' + kind + '" title="' + it.hint + '"' +
    ' onclick="event.stopPropagation()">' + (text || it.label) + '</a>';
}
