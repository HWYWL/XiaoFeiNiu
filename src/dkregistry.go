package main

// 镜像仓库探测（不依赖 docker manifest）
//
// 背景：`docker manifest inspect` 走的是它自己的 registry 客户端，**不读**
// daemon.json 里的 registry-mirrors，也不吃网络层的加速配置。国内机器上
// registry-1.docker.io 常常 TLS 直接被掐，于是「6 个镜像 0 个能连上」。
// 这里改成直接说 registry v2 HTTP API：先试启用的加速源，再试原仓库，
// 拿到 Docker-Content-Digest 与本地 RepoDigest 比对，能真正判断有没有新版本。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// dkUpdItem 单个镜像的检查结果
type dkUpdItem struct {
	Ref    string `json:"ref"`
	Repo   string `json:"repo"`
	Tag    string `json:"tag"`
	Status string `json:"status"` // latest / update / local / offline / denied / missing
	Local  string `json:"local,omitempty"`
	Remote string `json:"remote,omitempty"`
	Host   string `json:"host,omitempty"`
	Via    string `json:"via,omitempty"`
	Note   string `json:"note"`
	Err    string `json:"err,omitempty"`
	MS     int    `json:"ms"`
}

// dkUpdStatusText 状态的一句话说明
func dkUpdStatusText(s string) string {
	switch s {
	case "latest":
		return "已是最新"
	case "update":
		return "有更新"
	case "local":
		return "本地镜像"
	case "denied":
		return "需要登录"
	case "missing":
		return "仓库无此标签"
	case "offline":
		return "连不上仓库"
	}
	return "未知"
}

var dkManifestAccept = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ", ")

// dkRefParts 把 "repo@sha256:xxx"（docker 的 RepoDigests 形态）拆成 registry / 仓库路径 / digest
func dkRefParts(digestRef string) (host, repo, digest string, ok bool) {
	i := strings.Index(digestRef, "@")
	if i <= 0 || i == len(digestRef)-1 {
		return "", "", "", false
	}
	name, digest := digestRef[:i], digestRef[i+1:]
	host = "registry-1.docker.io"
	path := name
	if j := strings.Index(name, "/"); j > 0 {
		first := name[:j]
		if strings.ContainsAny(first, ".:") || first == "localhost" {
			host = first
			path = name[j+1:]
		}
	}
	if host == "registry-1.docker.io" && !strings.Contains(path, "/") {
		path = "library/" + path
	}
	if path == "" {
		return "", "", "", false
	}
	return host, path, digest, true
}

// dkRegistryBases 探测顺序：启用的加速源（按上次探测延迟排，快的先）→ 原仓库
func dkRegistryBases(host string, set DkSet) []string {
	if host != "registry-1.docker.io" {
		return []string{"https://" + host}
	}
	type cand struct {
		u  string
		ms int
	}
	var cs []cand
	seen := map[string]bool{}
	add := func(u string, ms int) {
		u = strings.TrimSuffix(strings.TrimSpace(u), "/")
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		cs = append(cs, cand{u, ms})
	}
	for _, m := range set.Mirrors {
		if !m.On {
			continue
		}
		ms := 0
		if t, ok := set.Tests[m.ID]; ok && t.Err == "" {
			ms = t.MS
		}
		add(m.URL, ms)
	}
	for _, u := range dkDaemonMirrors() {
		add(u, 0)
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].ms < cs[j].ms })
	out := make([]string, 0, 4)
	for _, c := range cs {
		out = append(out, c.u)
		if len(out) >= 3 { // 加速源最多试 3 个，避免一个镜像卡太久
			break
		}
	}
	return append(out, "https://registry-1.docker.io")
}

// dkAuthParams 解 WWW-Authenticate: Bearer realm="…",service="…",scope="…"
func dkAuthParams(h string) map[string]string {
	out := map[string]string{}
	if !strings.Contains(strings.ToLower(h), "bearer") {
		return out
	}
	for _, part := range strings.Split(h, ",") {
		part = strings.TrimSpace(part)
		// 第一段形如 `Bearer realm="…"`，先把认证方案这个词剥掉
		if sp := strings.Index(part, " "); sp > 0 {
			if eq := strings.Index(part, "="); eq < 0 || eq > sp {
				part = strings.TrimSpace(part[sp+1:])
			}
		}
		if k := strings.Index(part, "="); k > 0 {
			key := strings.ToLower(strings.TrimSpace(part[:k]))
			val := strings.Trim(strings.TrimSpace(part[k+1:]), `"`)
			out[key] = val
		}
	}
	return out
}

// dkRegistryToken 匿名 token（公开仓库不需要账号）
func dkRegistryToken(wwwAuth, repo string) string {
	p := dkAuthParams(wwwAuth)
	realm := p["realm"]
	if realm == "" {
		return ""
	}
	scope := p["scope"]
	if scope == "" {
		scope = "repository:" + repo + ":pull"
	}
	u := realm + "?scope=" + url.QueryEscape(scope)
	if s := p["service"]; s != "" {
		u += "&service=" + url.QueryEscape(s)
	}
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(u)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ""
	}
	var v struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	if v.Token != "" {
		return v.Token
	}
	return v.AccessToken
}

func dkNetErrText(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "no such host"):
		return "域名解析失败"
	case strings.Contains(s, "x509"), strings.Contains(s, "tls"), strings.Contains(s, "EOF"),
		strings.Contains(s, "reset by peer"), strings.Contains(s, "handshake"):
		return "TLS/连接被中断（常见于直连 Docker Hub）"
	case strings.Contains(s, "timeout"), strings.Contains(s, "deadline"):
		return "超时"
	}
	return dkFirstLine(s)
}

// dkFetchManifest 取远端 manifest 的 digest；返回 digest / HTTP 码 / 失败说明
func dkFetchManifest(base, repo, tag string) (string, int, string) {
	u := strings.TrimSuffix(base, "/") + "/v2/" + repo + "/manifests/" + tag
	c := &http.Client{Timeout: 7 * time.Second}
	do := func(method, token string) (*http.Response, error) {
		req, err := http.NewRequest(method, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", dkManifestAccept)
		req.Header.Set("User-Agent", "xiaofeiniu")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return c.Do(req)
	}
	resp, err := do("HEAD", "")
	if err != nil {
		return "", 0, dkNetErrText(err)
	}
	if resp.StatusCode == 401 {
		tok := dkRegistryToken(resp.Header.Get("Www-Authenticate"), repo)
		resp.Body.Close()
		if tok == "" {
			return "", 401, "需要登录（私有仓库或该源没有匿名权限）"
		}
		resp, err = do("HEAD", tok)
		if err != nil {
			return "", 0, dkNetErrText(err)
		}
	}
	code := resp.StatusCode
	digest := resp.Header.Get("Docker-Content-Digest")
	resp.Body.Close()

	// 有的加速源 HEAD 直接 405/404 或干脆不返回 digest 头 → 再用 GET 兜一次
	if code != 200 || digest == "" {
		tok := ""
		g, err := do("GET", tok)
		if err != nil {
			if code == 0 || code == 200 {
				return "", 0, dkNetErrText(err)
			}
			return "", code, ""
		}
		defer g.Body.Close()
		if g.StatusCode == 401 {
			if t := dkRegistryToken(g.Header.Get("Www-Authenticate"), repo); t != "" {
				g.Body.Close()
				g, err = do("GET", t)
				if err != nil {
					return "", 0, dkNetErrText(err)
				}
				defer g.Body.Close()
			}
		}
		code = g.StatusCode
		digest = g.Header.Get("Docker-Content-Digest")
		if code == 200 && digest == "" {
			body, err := io.ReadAll(io.LimitReader(g.Body, 8<<20))
			if err == nil && len(body) > 0 {
				sum := sha256.Sum256(body)
				digest = "sha256:" + hex.EncodeToString(sum[:])
			}
		}
	}
	switch code {
	case 200:
		if digest == "" {
			return "", 200, "远端没有返回 digest"
		}
		return digest, 200, ""
	case 401, 403:
		return "", code, "需要登录（私有仓库或该源没有匿名权限）"
	case 404:
		return "", code, "仓库里没有这个标签"
	case 429:
		return "", code, "仓库限流（稍后再试）"
	}
	return "", code, "仓库返回 HTTP " + strconv.Itoa(code)
}

// dkProbeImage 检查单个镜像：本地有没有远端仓库、远端 digest 是多少
func dkProbeImage(im DkImg, set DkSet) dkUpdItem {
	ref := im.Repo + ":" + im.Tag
	it := dkUpdItem{Ref: ref, Repo: im.Repo, Tag: im.Tag}
	start := time.Now()

	out, _ := exec.Command("docker", "image", "inspect", "--format", "{{json .RepoDigests}}", ref).Output()
	var digests []string
	if len(out) > 0 {
		_ = json.Unmarshal(out, &digests)
	}
	if len(digests) == 0 {
		it.Status = "local"
		it.Note = "本地构建或 docker import 的镜像，没有远端仓库可比"
		it.MS = int(time.Since(start).Milliseconds())
		return it
	}
	host, repo, digest, ok := dkRefParts(digests[0])
	if !ok {
		it.Status = "local"
		it.Note = "本地 digest 形态不认识，跳过比对"
		it.MS = int(time.Since(start).Milliseconds())
		return it
	}
	it.Local = digest
	it.Host = host
	if host != "registry-1.docker.io" {
		it.Note = "仓库：" + host
	}

	var lastErr string
	lastCode := 0
	for _, base := range dkRegistryBases(host, set) {
		remote, code, msg := dkFetchManifest(base, repo, im.Tag)
		it.Via = strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
		if code == 200 && remote != "" {
			it.Remote = remote
			it.Status = "latest"
			if remote != digest {
				it.Status = "update"
				it.Note = "远端 digest 与本地不同（源自 " + it.Via + "），可以拉新版本"
			} else {
				it.Note = "远端 digest 与本地一致（源自 " + it.Via + "）"
			}
			it.MS = int(time.Since(start).Milliseconds())
			return it
		}
		lastErr, lastCode = msg, code
		if code == 401 || code == 403 {
			break // 鉴权问题换源也一样；404 可能是该源没代理这个仓库，继续试下一个
		}
	}
	switch lastCode {
	case 401, 403:
		it.Status = "denied"
	case 404:
		it.Status = "missing"
	default:
		it.Status = "offline"
	}
	it.Err = lastErr
	it.Note = lastErr
	if it.Status == "offline" {
		it.Note = "所有加速源和原仓库都没读到清单：" + lastErr
	}
	it.MS = int(time.Since(start).Milliseconds())
	return it
}

// dkUpdSummarize 汇总各状态数量
func dkUpdSummarize(items []dkUpdItem) map[string]int {
	s := map[string]int{"total": len(items), "latest": 0, "update": 0, "local": 0, "offline": 0, "denied": 0, "missing": 0}
	for _, i := range items {
		s[i.Status]++
	}
	s["comparable"] = s["latest"] + s["update"]
	s["reachable"] = s["comparable"]
	return s
}
