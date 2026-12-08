package main

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type AppInfo struct {
	Name     string `json:"name"`
	Title    string `json:"title"`
	Version  string `json:"version"`
	Desc     string `json:"desc"`
	Maintain string `json:"maintainer"`
	Source   string `json:"source"`
	Port     string `json:"port"`
	Running  bool   `json:"running"`
	Icon     string `json:"icon"`
	URL      string `json:"url"`
	Installed string `json:"installed"`
}

func parseManifest(p string) map[string]string {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	m := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		i := strings.Index(line, "=")
		if i <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:i])
		v := strings.TrimSpace(line[i+1:])
		if k == "changelog" {
			continue
		}
		if _, exists := m[k]; !exists {
			m[k] = v
		}
	}
	return m
}

func installedApps() []AppInfo {
	entries, _ := os.ReadDir("/var/apps")
	ports := listeningPorts()
	portSet := map[string]bool{}
	for _, p := range ports {
		portSet[p.Port] = true
	}
	var out []AppInfo
	for _, e := range entries {
		name := e.Name()
		base := filepath.Join("/var/apps", name)
		m := parseManifest(filepath.Join(base, "manifest"))
		if m == nil {
			continue
		}
		a := AppInfo{
			Name:      name,
			Title:     m["display_name"],
			Version:   m["version"],
			Desc:      m["desc"],
			Maintain:  m["maintainer"],
			Source:    m["source"],
			Port:      m["service_port"],
			Installed: m["install_time"],
		}
		if a.Title == "" {
			a.Title = name
		}
		if a.Port != "" && portSet[a.Port] {
			a.Running = true
		}
		if fi, err := os.Stat(filepath.Join(base, "target", "app.sock")); err == nil && fi.Mode()&os.ModeSocket != 0 {
			a.Running = true
		}
		if _, err := os.Stat(filepath.Join(base, "ICON.PNG")); err == nil {
			a.Icon = "/api/appicon?name=" + name + "&size=64"
		} else if _, err := os.Stat(filepath.Join(base, "ui", "images", "icon_64.png")); err == nil {
			a.Icon = "/api/appicon?name=" + name + "&size=ui"
		}
		if p := m["service_port"]; p != "" {
			a.URL = "http://" + localIP() + ":" + p
		}
		out = append(out, a)
	}
	return out
}

func localIP() string {
	for _, i := range interfaces() {
		if i.HasV4 && i.Kind == "eth" && i.IP != "" {
			return i.IP
		}
	}
	for _, i := range interfaces() {
		if i.HasV4 && i.IP != "" {
			return i.IP
		}
	}
	return "127.0.0.1"
}

func apiApps(w http.ResponseWriter, r *http.Request) {
	apps := installedApps()
	running := 0
	for _, a := range apps {
		if a.Running {
			running++
		}
	}
	ok(w, map[string]any{"apps": apps, "total": len(apps), "running": running})
}

func apiAppIcon(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !safeToken(name) {
		http.NotFound(w, r)
		return
	}
	size := r.URL.Query().Get("size")
	var path string
	switch size {
	case "256":
		path = filepath.Join("/var/apps", name, "ICON_256.PNG")
	case "ui":
		path = filepath.Join("/var/apps", name, "ui", "images", "icon_64.png")
	default:
		path = filepath.Join("/var/apps", name, "ICON.PNG")
		if _, err := os.Stat(path); err != nil {
			path = filepath.Join("/var/apps", name, "ICON_256.PNG")
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(b)
}

func apiAbout(w http.ResponseWriter, r *http.Request) {
	st, _ := os.Stat("/var/apps/xiaofeiniu")
	var inst string
	if st != nil {
		inst = st.ModTime().Format("2006-01-02 15:04")
	}
	ok(w, map[string]any{
		"version":   version,
		"build":     buildNum,
		"installed": inst,
		"go":        goVersion(),
		"host":      hostname(),
		"os":        osPrettyName(),
		"kernel":    kernelRelease(),
		"arch":      archName(),
		"uptime":    uptimeText(),
		"cores":     cpuCores(),
		"mem":       fmtBytes(readMemInfo().Total),
		"data_dir":  dataDir,
	})
}

func goVersion() string {
	// 构建期注入的常量即可，避免运行时依赖
	return "1.22"
}

func atoi(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}
