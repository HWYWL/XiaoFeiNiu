package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type CleanItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Size  uint64 `json:"size"`
	Count int    `json:"count"`
	Safe  bool   `json:"safe"`
	Hint  string `json:"hint"`
	Level string `json:"level"`
}

type CleanScan struct {
	Items []CleanItem `json:"items"`
	Total uint64      `json:"total"`
	Time  int64       `json:"time"`
}

func dirSize(dir string, pattern string, olderThanDays int) (uint64, int) {
	var size uint64
	n := 0
	cut := time.Now().AddDate(0, 0, -olderThanDays)
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if olderThanDays > 0 && info.ModTime().After(cut) {
			return nil
		}
		if pattern != "" {
			okp, _ := filepath.Match(pattern, filepath.Base(p))
			if !okp {
				return nil
			}
		}
		size += uint64(info.Size())
		n++
		if n > 20000 {
			return filepath.SkipAll
		}
		return nil
	})
	return size, n
}

func dockerReclaim(kind string, _ int) (uint64, int) {
	if !dockerAvailable() {
		return 0, 0
	}
	switch kind {
	case "images":
		out, err := exec.Command("docker", "images", "-f", "dangling=true", "-q").Output()
		if err != nil {
			return 0, 0
		}
		ids := strings.Fields(string(out))
		var size uint64
		for _, id := range ids {
			if b, err := exec.Command("docker", "image", "inspect", id, "--format", "{{.Size}}").Output(); err == nil {
				if v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64); err == nil {
					size += v
				}
			}
		}
		return size, len(ids)
	case "stopped":
		out, err := exec.Command("docker", "ps", "-a", "-f", "status=exited", "-q").Output()
		if err != nil {
			return 0, 0
		}
		return 0, len(strings.Fields(string(out)))
	case "build":
		out, err := exec.Command("docker", "system", "df", "--format", "{{json .}}").Output()
		if err != nil {
			return 0, 0
		}
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(strings.ToLower(line), "build cache") {
				if i := strings.Index(line, "\"Size\":"); i >= 0 {
					s := line[i+7:]
					if j := strings.Index(s, "\""); j > 0 {
						return parseHumanSize(s[:j]), 1
					}
				}
			}
		}
	}
	return 0, 0
}

func parseHumanSize(s string) uint64 {
	s = strings.TrimSpace(s)
	mult := uint64(1)
	switch {
	case strings.HasSuffix(s, "kB"), strings.HasSuffix(s, "KB"):
		s, mult = strings.TrimSuffix(strings.TrimSuffix(s, "kB"), "KB"), 1000
	case strings.HasSuffix(s, "MB"):
		s, mult = strings.TrimSuffix(s, "MB"), 1000*1000
	case strings.HasSuffix(s, "GB"):
		s, mult = strings.TrimSuffix(s, "GB"), 1000*1000*1000
	case strings.HasSuffix(s, "B"):
		s = strings.TrimSuffix(s, "B")
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return uint64(v * float64(mult))
}

func journalSize() uint64 {
	out, err := runCmd("journalctl", "--disk-usage")
	if err != nil {
		return 0
	}
	// "Archived and active journals take up 123.4M in the file system."
	for _, f := range strings.Fields(out) {
		if strings.HasSuffix(f, "M") || strings.HasSuffix(f, "G") || strings.HasSuffix(f, "K") || strings.HasSuffix(f, "B") {
			return parseHumanSize(f)
		}
	}
	return 0
}

func cleanupScan() CleanScan {
	var items []CleanItem
	var total uint64

	aptSize, aptN := dirSize("/var/cache/apt/archives", "*.deb", 0)
	if aptSize > 0 {
		items = append(items, CleanItem{ID: "apt", Name: "软件包缓存", Desc: "已下载的 .deb 安装包，安装完成后就不再需要", Size: aptSize, Count: aptN, Safe: true, Hint: "删除后可释放空间，需要时会重新下载", Level: "safe"})
		total += aptSize
	}

	if js := journalSize(); js > 0 {
		items = append(items, CleanItem{ID: "journal", Name: "系统日志（journal）", Desc: "systemd 日志按天累积，保留最近 200MB 即可", Size: js, Count: 1, Safe: true, Hint: "只保留最近 200MB 日志", Level: "safe"})
		total += js
	}

	tmpSize, tmpN := dirSize("/tmp", "", 7)
	if tmpSize > 0 {
		items = append(items, CleanItem{ID: "tmp", Name: "临时文件", Desc: "7 天以前的 /tmp 文件", Size: tmpSize, Count: tmpN, Safe: true, Hint: "只删 7 天前的文件", Level: "safe"})
		total += tmpSize
	}

	logSize, logN := dirSize("/var/log", "*.log", 0)
	if logSize > 1024*1024 {
		items = append(items, CleanItem{ID: "logs", Name: "应用日志", Desc: "/var/log 下的 .log 文本日志", Size: logSize, Count: logN, Safe: false, Hint: "建议先确认没有正在排查的问题", Level: "careful"})
	}

	if dockerAvailable() {
		if sz, n := dockerReclaim("images", 0); n > 0 {
			items = append(items, CleanItem{ID: "docker-images", Name: "Docker 悬空镜像", Desc: "没有标签、没有容器引用的中间镜像", Size: sz, Count: n, Safe: true, Hint: "docker image prune", Level: "safe"})
			total += sz
		}
		if _, n := dockerReclaim("stopped", 0); n > 0 {
			items = append(items, CleanItem{ID: "docker-stopped", Name: "已停止的容器", Desc: "退出状态的容器记录，删除后不影响运行中的服务", Size: 0, Count: n, Safe: true, Hint: "docker container prune", Level: "safe"})
		}
		if sz, n := dockerReclaim("build", 0); n > 0 && sz > 0 {
			items = append(items, CleanItem{ID: "docker-build", Name: "Docker 构建缓存", Desc: "镜像构建留下的中间层", Size: sz, Count: n, Safe: true, Hint: "docker builder prune", Level: "safe"})
			total += sz
		}
	}

	return CleanScan{Items: items, Total: total, Time: time.Now().Unix()}
}

func apiCleanupScan(w http.ResponseWriter, r *http.Request) {
	ok(w, cleanupScan())
}

type CleanResult struct {
	Freed uint64   `json:"freed"`
	Logs  []string `json:"logs"`
}

func apiCleanupRun(w http.ResponseWriter, r *http.Request) {
	ids := r.URL.Query().Get("ids")
	if ids == "" {
		fail(w, errString("没有选择要清理的项目"))
		return
	}
	res := CleanResult{}
	for _, id := range strings.Split(ids, ",") {
		switch strings.TrimSpace(id) {
		case "apt":
			sz, _ := dirSize("/var/cache/apt/archives", "*.deb", 0)
			ms, _ := filepath.Glob("/var/cache/apt/archives/*.deb")
			for _, m := range ms {
				_ = os.Remove(m)
			}
			res.Freed += sz
			res.Logs = append(res.Logs, "已清理软件包缓存 "+fmtBytes(sz))
		case "journal":
			before := journalSize()
			out, err := runCmd("journalctl", "--vacuum-size=200M")
			if err != nil {
				res.Logs = append(res.Logs, "日志清理失败："+out)
			} else {
				after := journalSize()
				if before > after {
					res.Freed += before - after
				}
				res.Logs = append(res.Logs, "已收缩日志至 200MB 以内")
			}
		case "tmp":
			sz, n := dirSize("/tmp", "", 7)
			cut := time.Now().AddDate(0, 0, -7)
			_ = filepath.Walk("/tmp", func(p string, info os.FileInfo, err error) error {
				if err != nil || info == nil || info.IsDir() {
					return nil
				}
				if info.ModTime().Before(cut) {
					_ = os.Remove(p)
				}
				return nil
			})
			res.Freed += sz
			res.Logs = append(res.Logs, "已清理临时文件 "+strconv.Itoa(n)+" 个，约 "+fmtBytes(sz))
		case "docker-images":
			out, err := runCmd("docker", "image", "prune", "-f")
			if err != nil {
				res.Logs = append(res.Logs, "镜像清理失败："+out)
			} else {
				res.Logs = append(res.Logs, "已清理悬空镜像")
			}
		case "docker-stopped":
			out, err := runCmd("docker", "container", "prune", "-f")
			if err != nil {
				res.Logs = append(res.Logs, "容器清理失败："+out)
			} else {
				res.Logs = append(res.Logs, "已清理停止的容器")
			}
		case "docker-build":
			out, err := runCmd("docker", "builder", "prune", "-f")
			if err != nil {
				res.Logs = append(res.Logs, "构建缓存清理失败："+out)
			} else {
				res.Logs = append(res.Logs, "已清理构建缓存")
			}
		default:
			res.Logs = append(res.Logs, "忽略未知项目："+id)
		}
	}
	addNotify("ok", "系统清理完成", "本次释放约 "+fmtBytes(res.Freed)+"。", "cleanup", "clean")
	invalidateDockerCache()
	ok(w, res)
}
