package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDkRefParts(t *testing.T) {
	cases := []struct {
		in     string
		host   string
		repo   string
		digest string
		ok     bool
	}{
		{"busybox@sha256:aaa", "registry-1.docker.io", "library/busybox", "sha256:aaa", true},
		{"coolsnowwolf/qwrt@sha256:bbb", "registry-1.docker.io", "coolsnowwolf/qwrt", "sha256:bbb", true},
		{"ghcr.io/foo/bar@sha256:ccc", "ghcr.io", "foo/bar", "sha256:ccc", true},
		{"localhost:5000/a/b@sha256:ddd", "localhost:5000", "a/b", "sha256:ddd", true},
		{"registry.example.com/x@sha256:eee", "registry.example.com", "x", "sha256:eee", true},
		{"busybox", "", "", "", false},
		{"busybox@", "", "", "", false},
		{"", "", "", "", false},
	}
	for _, c := range cases {
		host, repo, digest, ok := dkRefParts(c.in)
		if ok != c.ok || host != c.host || repo != c.repo || digest != c.digest {
			t.Fatalf("dkRefParts(%q) = (%q,%q,%q,%v)，期望 (%q,%q,%q,%v)",
				c.in, host, repo, digest, ok, c.host, c.repo, c.digest, c.ok)
		}
	}
}

func TestDkAuthParams(t *testing.T) {
	p := dkAuthParams(`Bearer realm="https://auth.docker.io/token",service="registry.docker.io",scope="repository:library/busybox:pull"`)
	if p["realm"] != "https://auth.docker.io/token" {
		t.Fatalf("realm 解析错：%q", p["realm"])
	}
	if p["service"] != "registry.docker.io" {
		t.Fatalf("service 解析错：%q", p["service"])
	}
	if p["scope"] != "repository:library/busybox:pull" {
		t.Fatalf("scope 解析错：%q", p["scope"])
	}
	if got := dkAuthParams("Basic realm=x"); len(got) != 0 {
		t.Fatalf("非 Bearer 不该解析出参数：%v", got)
	}
}

func TestDkUpdSummarize(t *testing.T) {
	items := []dkUpdItem{
		{Status: "latest"}, {Status: "update"}, {Status: "update"},
		{Status: "local"}, {Status: "local"}, {Status: "offline"},
	}
	s := dkUpdSummarize(items)
	want := map[string]int{"total": 6, "latest": 1, "update": 2, "local": 2, "offline": 1, "comparable": 3, "reachable": 3}
	for k, v := range want {
		if s[k] != v {
			t.Fatalf("%s = %d，期望 %d（全部：%v）", k, s[k], v, s)
		}
	}
	// 本地镜像不该被算成失败，也不该算成"能连上"
	if s["denied"] != 0 || s["missing"] != 0 {
		t.Fatalf("denied/missing 应为 0：%v", s)
	}
}

func TestDkUpdStatusText(t *testing.T) {
	if dkUpdStatusText("local") != "本地镜像" || dkUpdStatusText("update") != "有更新" {
		t.Fatal("状态文案映射不对")
	}
}

func TestDkRegistryBases(t *testing.T) {
	// 用一个临时 daemon.json，避免读到宿主机真实配置
	f := t.TempDir() + "/daemon.json"
	if err := os.WriteFile(f, []byte(`{"registry-mirrors":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DK_DAEMON_JSON", f)

	set := DkSet{
		Mirrors: []DkMirror{
			{ID: "a", URL: "https://slow.example", On: true},
			{ID: "b", URL: "https://fast.example", On: true},
			{ID: "c", URL: "https://off.example", On: false},
			{ID: "d", URL: "https://mid.example", On: true},
		},
		Tests: map[string]DkMirrorTest{
			"a": {MS: 900}, "b": {MS: 40}, "d": {MS: 300},
			"off": {MS: 1},
		},
	}
	got := dkRegistryBases("registry-1.docker.io", set)
	if len(got) != 4 { // 3 个启用源（按延迟排）+ 原仓库
		t.Fatalf("候选数 = %d，期望 4：%v", len(got), got)
	}
	if got[0] != "https://fast.example" || got[2] != "https://slow.example" {
		t.Fatalf("加速源没按延迟排序：%v", got)
	}
	if got[3] != "https://registry-1.docker.io" {
		t.Fatalf("最后一项应该是原仓库：%v", got)
	}
	for _, u := range got {
		if strings.Contains(u, "off.example") {
			t.Fatalf("关掉的源不该参与：%v", got)
		}
	}
	if g := dkRegistryBases("ghcr.io", set); len(g) != 1 || g[0] != "https://ghcr.io" {
		t.Fatalf("非 Docker Hub 仓库不该走加速源：%v", g)
	}

	// daemon.json 里的镜像源也要参与（排在自定义源之前）
	if err := os.WriteFile(f, []byte(`{"registry-mirrors":["https://daemon.example"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	g2 := dkRegistryBases("registry-1.docker.io", set)
	if len(g2) != 4 || g2[0] != "https://daemon.example" {
		t.Fatalf("daemon.json 的加速源没被用上：%v", g2)
	}
}

func TestDkFetchManifestAuth(t *testing.T) {
	var base string
	var authed bool
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("scope") != "repository:library/busybox:pull" {
			t.Errorf("token 请求少了 scope：%s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"token":"tk"}`))
	})
	mux.HandleFunc("/v2/library/busybox/manifests/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tk" {
			w.Header().Set("Www-Authenticate", `Bearer realm="`+base+`/token",service="test",scope="repository:library/busybox:pull"`)
			w.WriteHeader(401)
			return
		}
		authed = true
		w.Header().Set("Docker-Content-Digest", "sha256:feedface")
		w.WriteHeader(200)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	base = srv.URL

	digest, code, msg := dkFetchManifest(srv.URL, "library/busybox", "latest")
	if !authed {
		t.Fatalf("401 之后没有带 token 重试（msg=%q）", msg)
	}
	if code != 200 || digest != "sha256:feedface" {
		t.Fatalf("拿到的 digest/code = %q/%d", digest, code)
	}
}

func TestDkFetchManifestMissing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
	}))
	defer srv.Close()
	_, code, msg := dkFetchManifest(srv.URL, "a/b", "nope")
	if code != 404 {
		t.Fatalf("404 应该原样返回，得到 %d（%s）", code, msg)
	}
}
