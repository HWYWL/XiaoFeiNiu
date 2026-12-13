package main

/* 权限与能力降级的回归测试（perm.go）。
 *
 * 契约（前端依赖）：
 *   GET /api/perm 返回 {root,docker,journal,fnos,data,uid,user,note}，字段名不能少
 *   permCheck(path) 命中 rootRoutes 且非 root   -> (true, "root",  中文说明)
 *   permCheck(path) 命中 dockerRoutes 且无 docker -> (true, "docker", 中文说明)
 *   其余                                         -> (false, "", "")
 *   说明里必须带「怎么做」（去飞牛系统 / 加入 docker 组），否则用户只会看到一句不可用
 *
 * 不依赖 root / docker / 真实 NAS：直接给全局 perm 赋值。
 */

import (
	"encoding/json"
	"strings"
	"testing"
)

func setPerm(t *testing.T, p permSet) {
	t.Helper()
	old := perm
	perm = p
	t.Cleanup(func() { perm = old })
}

// permSet 的 JSON 结构就是前端 /api/perm 的读取契约
func TestPermSetJSONStructure(t *testing.T) {
	p := permSet{Root: true, Docker: false, Journal: true, FnOS: true, Data: true, UID: 1000, User: "yi"}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"root", "docker", "journal", "fnos", "data", "uid", "user"} {
		if _, ok := m[k]; !ok {
			t.Errorf("permSet 缺 JSON 字段 %q", k)
		}
	}
	if len(m) != 7 {
		t.Errorf("permSet 字段数 %d，期望 7，实际 JSON=%s", len(m), b)
	}
	if m["fnos"] != true || m["docker"] != false || m["user"] != "yi" {
		t.Errorf("字段值不符：%s", b)
	}

	// 全 false 也要把每个 key 都发出去（前端用 !!p.docker 判定，缺 key 会当成 undefined）
	b, _ = json.Marshal(permSet{})
	var zero map[string]any
	if err := json.Unmarshal(b, &zero); err != nil {
		t.Fatal(err)
	}
	if len(zero) != 7 {
		t.Errorf("零值 permSet 应发出 7 个字段，实际 %s", b)
	}
	for _, k := range []string{"root", "docker", "journal", "fnos", "data"} {
		v, ok := zero[k]
		if !ok {
			t.Errorf("零值 permSet 缺 %q（不能 omitempty）：%s", k, b)
			continue
		}
		if _, isBool := v.(bool); !isBool {
			t.Errorf("%q 应是 bool，实际 %T", k, v)
		}
	}
}

/* ---------------- root 拦截 ---------------- */

func TestPermCheckRootRoutesDeniedForAppUser(t *testing.T) {
	setPerm(t, permSet{Root: false, Docker: true, Journal: true, User: "yi"})

	for path, what := range rootRoutes {
		denied, cap, msg := permCheck(path)
		if !denied {
			t.Errorf("%s 应被 root 拦截", path)
			continue
		}
		if cap != "root" {
			t.Errorf("%s 的能力 key 应为 %q，实际 %q", path, "root", cap)
		}
		if !strings.Contains(msg, what) {
			t.Errorf("%s 的说明没写清楚要做什么（缺 %q）：%s", path, what, msg)
		}
		if !strings.Contains(msg, "yi") && !strings.Contains(msg, "应用用户") {
			t.Errorf("%s 的说明没提运行用户：%s", path, msg)
		}
		if !strings.Contains(msg, "飞牛") {
			t.Errorf("%s 的说明没告诉用户去哪儿操作：%s", path, msg)
		}
	}
}

func TestPermCheckRootRoutesAllowedForRoot(t *testing.T) {
	setPerm(t, permSet{Root: true, Docker: false, User: "root"})
	for path := range rootRoutes {
		if denied, _, msg := permCheck(path); denied {
			t.Errorf("root 下 %s 不该被拦：%s", path, msg)
		}
	}
}

/* ---------------- docker 拦截 ---------------- */

func TestPermCheckDockerRoutesDeniedWithoutSock(t *testing.T) {
	setPerm(t, permSet{Root: true, Docker: false, User: "root"})
	for path, what := range dockerRoutes {
		denied, cap, msg := permCheck(path)
		if !denied {
			t.Errorf("%s 应被 docker 拦截", path)
			continue
		}
		if cap != "docker" {
			t.Errorf("%s 的能力 key 应为 %q，实际 %q", path, "docker", cap)
		}
		if !strings.Contains(msg, what) {
			t.Errorf("%s 的说明缺动作名 %q：%s", path, what, msg)
		}
		if !strings.Contains(msg, "docker.sock") || !strings.Contains(msg, "docker 用户组") {
			t.Errorf("%s 的说明没给解决办法：%s", path, msg)
		}
	}
}

func TestPermCheckDockerRoutesAllowedWithSock(t *testing.T) {
	setPerm(t, permSet{Root: false, Docker: true, User: "yi"})
	for path := range dockerRoutes {
		if denied, _, msg := permCheck(path); denied {
			t.Errorf("有 docker 权限时 %s 不该被拦：%s", path, msg)
		}
	}
}

/* ---------------- 只读接口不能被拦 ---------------- */

func TestPermCheckAllowsReadOnlyRoutes(t *testing.T) {
	setPerm(t, permSet{Root: false, Docker: false, Journal: false, User: "yi"})
	for _, path := range []string{
		"/api/settings", "/api/remote/overview", "/api/cleanup/scan", "/api/perm",
		"/api/notify", "/api/docker/containers", "/api/hardware", "/api/st",
		"/api/storage", "/api/netdiag", "/", "", "/api/space",
	} {
		denied, cap, msg := permCheck(path)
		if denied {
			t.Errorf("只读接口 %q 被拦了（cap=%q：%s）", path, cap, msg)
		}
		if cap != "" || msg != "" {
			t.Errorf("放行时不应返回能力/说明：%q %q", cap, msg)
		}
	}
}

/* ---------------- 路由表本身的卫生 ---------------- */

func TestPermRouteTablesSane(t *testing.T) {
	if len(rootRoutes) == 0 || len(dockerRoutes) == 0 || len(dataRoutes) == 0 {
		t.Fatal("路由表不能为空")
	}
	for name, tbl := range map[string]map[string]string{"rootRoutes": rootRoutes, "dockerRoutes": dockerRoutes, "dataRoutes": dataRoutes} {
		for path, what := range tbl {
			if !strings.HasPrefix(path, "/api/") {
				t.Errorf("%s 的 %q 不是 /api/ 开头", name, path)
			}
			if strings.TrimSpace(path) != path {
				t.Errorf("%s 的 %q 前后有空白（永远匹配不上）", name, path)
			}
			if strings.TrimSpace(what) == "" {
				t.Errorf("%s 的 %q 没写中文说明", name, path)
			}
		}
	}
	// 同一路径同时出现在两张表里：root 那条永远先命中，docker 说明就成了死代码
	for path := range rootRoutes {
		if _, both := dockerRoutes[path]; both {
			t.Errorf("%q 同时在 rootRoutes 与 dockerRoutes 里，docker 判定不可达", path)
		}
		if _, both := dataRoutes[path]; both {
			t.Errorf("%q 同时在 rootRoutes 与 dataRoutes 里，data 判定不可达", path)
		}
	}
	// 已知会破坏系统的动作必须在表里
	for _, must := range []string{"/api/cleanup/run", "/api/services/act", "/api/st/smart", "/api/st/scrub"} {
		if _, ok := rootRoutes[must]; !ok {
			t.Errorf("危险动作 %q 没登记 rootRoutes，非 root 下会被放过", must)
		}
	}
	// 这些是「要数据卷权限」而不是 root：扫描、隔离、回收站——归到 dataRoutes，
	// 报错才会指去「授权目录」而不是「请到飞牛系统页面」。
	for _, must := range []string{"/api/sec/scan", "/api/sec/quarantine", "/api/space/trash"} {
		if _, ok := dataRoutes[must]; !ok {
			t.Errorf("%q 应该登记在 dataRoutes（需要授权目录，不是 root）", must)
		}
		if _, ok := rootRoutes[must]; ok {
			t.Errorf("%q 不该同时留在 rootRoutes：会给出错误的去处", must)
		}
	}
	// 误拦会被用户当成「功能坏了」：这几条实测非特权，必须在 rootRoutes 之外
	for _, mustNot := range []string{"/api/nd/speed/start", "/api/nd/trace", "/api/st/speed", "/api/space/maint", "/api/hardware/stress/start"} {
		if _, ok := rootRoutes[mustNot]; ok {
			t.Errorf("%q 实测不需要 root，留在 rootRoutes 会让功能白丢", mustNot)
		}
	}
	for _, must := range []string{"/api/docker/action", "/api/docker/images/pull"} {
		if _, ok := dockerRoutes[must]; !ok {
			t.Errorf("%q 没登记 dockerRoutes", must)
		}
	}
}

/* ---------------- 给前端的一句说明 ---------------- */

func TestPermNote(t *testing.T) {
	setPerm(t, permSet{Root: true, User: "root"})
	if n := permNote(); n != "" {
		t.Errorf("root 下不该有降级提示，实际 %q", n)
	}
	setPerm(t, permSet{Root: false, User: "yi"})
	n := permNote()
	if !strings.Contains(n, "yi") || !strings.Contains(n, "root") {
		t.Errorf("降级提示应点名运行用户与 root：%q", n)
	}
}

// 能力 key 的字符串是对前端的契约（前端按 == 'root' / == 'docker' 匹配文案）
func TestPermCapStrings(t *testing.T) {
	const capRoot, capDocker = "root", "docker"
	setPerm(t, permSet{Root: false, Docker: false, User: "u"})
	if _, cap, _ := permCheck("/api/services/act"); cap != capRoot {
		t.Errorf("root 拦截的 cap = %q，期望 %q", cap, capRoot)
	}
	if _, cap, _ := permCheck("/api/docker/action"); cap != capDocker {
		t.Errorf("docker 拦截的 cap = %q，期望 %q", cap, capDocker)
	}
}
