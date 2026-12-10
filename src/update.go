package main

// 检查更新：直接问 GitHub Releases（软件源收录不了第三方包，这条路才靠谱），
// 失败时前端再退回软件源比对。

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const updateRepoAPI = "https://api.github.com/repos/HWYWL/XiaoFeiNiu/releases/latest"

type updateInfo struct {
	OK        bool   `json:"ok"`
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Tag       string `json:"tag"`
	URL       string `json:"url"`
	Published string `json:"published"`
	Newer     bool   `json:"newer"`
	Error     string `json:"error,omitempty"`
}

var (
	updMu   sync.Mutex
	updVal  updateInfo
	updAt   time.Time
	updBusy bool
)

func verCmp(a, b string) int {
	re := regexp.MustCompile(`\d+`)
	pa := re.FindAllString(strings.TrimPrefix(a, "v"), -1)
	pb := re.FindAllString(strings.TrimPrefix(b, "v"), -1)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

func fetchLatestRelease() updateInfo {
	info := updateInfo{Current: version}
	req, err := http.NewRequest("GET", updateRepoAPI, nil)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "xiaofeiniu/"+version)
	// 走设置页里那个代理：文案写明「面板联网（AI / 检查更新）走这个代理」，
	// 用裸 client 只会认环境变量，用户配了代理也白配
	cli := httpClientFor(true)
	cli.Timeout = 8 * time.Second
	resp, err := cli.Do(req)
	if err != nil {
		info.Error = "连不上 GitHub：" + err.Error()
		return info
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		info.Error = "GitHub 返回 " + strconv.Itoa(resp.StatusCode)
		return info
	}
	var rel struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Draft       bool   `json:"draft"`
		Prerelease  bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		info.Error = "解析响应失败：" + err.Error()
		return info
	}
	if rel.TagName == "" {
		info.Error = "响应里没有版本号"
		return info
	}
	info.OK = true
	info.Tag = rel.TagName
	info.Latest = strings.TrimPrefix(rel.TagName, "v")
	info.URL = rel.HTMLURL
	if rel.PublishedAt != "" {
		if t, err := time.Parse(time.RFC3339, rel.PublishedAt); err == nil {
			info.Published = t.Format("2006-01-02")
		}
	}
	info.Newer = verCmp(info.Latest, version) > 0
	return info
}

// apiUpdateCheck 带 10 分钟缓存：GitHub 对未带 token 的调用有速率限制，
// 用户连点几次「检查更新」不应该打十几次接口。
func apiUpdateCheck(w http.ResponseWriter, r *http.Request) {
	updMu.Lock()
	if !updAt.IsZero() && time.Since(updAt) < 10*time.Minute {
		v := updVal
		updMu.Unlock()
		ok(w, v)
		return
	}
	updMu.Unlock()

	info := fetchLatestRelease()
	updMu.Lock()
	updVal, updAt = info, time.Now()
	updMu.Unlock()
	ok(w, info)
}
