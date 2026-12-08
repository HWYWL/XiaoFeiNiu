package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type SpaceEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Size  uint64 `json:"size"`
	IsDir bool   `json:"is_dir"`
	Files int    `json:"files"`
	Ext   string `json:"ext"`
	MTime int64  `json:"mtime"`
}

type SpaceResp struct {
	Path    string       `json:"path"`
	Total   uint64       `json:"total"`
	Entries []SpaceEntry `json:"entries"`
	Big     []SpaceEntry `json:"big"`
	Elapsed string       `json:"elapsed"`
	Error   string       `json:"error,omitempty"`
}

func apiSpace(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		path = "/vol1"
	}
	path = filepath.Clean(path)
	if !strings.HasPrefix(path, "/vol") && path != "/" {
		fail(w, errString("只允许浏览存储卷"))
		return
	}
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		fail(w, errString("目录不存在"))
		return
	}
	start := time.Now()
	resp := SpaceResp{Path: path}

	ctx, cancel := contextWithTimeout(15 * time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "du", "-x", "-d", "1", "-B1", path).Output()
	var entries []SpaceEntry
	if err != nil && len(out) == 0 {
		resp.Error = "读取目录失败：" + err.Error()
	} else {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		for _, line := range lines {
			f := strings.SplitN(line, "\t", 2)
			if len(f) != 2 {
				continue
			}
			size, _ := strconv.ParseUint(f[0], 10, 64)
			p := f[1]
			if p == path {
				resp.Total = size
				continue
			}
			fi, err := os.Stat(p)
			if err != nil {
				continue
			}
			e := SpaceEntry{Name: filepath.Base(p), Path: p, Size: size, IsDir: fi.IsDir(), MTime: fi.ModTime().Unix()}
			if !e.IsDir {
				e.Ext = strings.ToLower(filepath.Ext(p))
			}
			entries = append(entries, e)
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Size > entries[j].Size })
		resp.Entries = entries
		if resp.Total == 0 {
			for _, e := range entries {
				resp.Total += e.Size
			}
		}
	}

	// 大文件：只扫一层子目录数量可控的卷，10 秒超时后返回已找到的部分
	ctx2, cancel2 := contextWithTimeout(10 * time.Second)
	defer cancel2()
	bout, _ := exec.CommandContext(ctx2, "find", path, "-xdev", "-type", "f", "-size", "+200M", "-printf", "%s\t%p\n").Output()
	for _, line := range strings.Split(strings.TrimSpace(string(bout)), "\n") {
		f := strings.SplitN(line, "\t", 2)
		if len(f) != 2 {
			continue
		}
		size, _ := strconv.ParseUint(f[0], 10, 64)
		resp.Big = append(resp.Big, SpaceEntry{Name: filepath.Base(f[1]), Path: f[1], Size: size,
			Ext: strings.ToLower(filepath.Ext(f[1])), IsDir: false})
	}
	sort.Slice(resp.Big, func(i, j int) bool { return resp.Big[i].Size > resp.Big[j].Size })
	if len(resp.Big) > 12 {
		resp.Big = resp.Big[:12]
	}
	resp.Elapsed = time.Since(start).Round(time.Millisecond).String()
	ok(w, resp)
}
