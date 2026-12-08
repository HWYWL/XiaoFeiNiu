package main

import (
	"fmt"
	"net/http"
	"encoding/json"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

// cnStatus 把 docker 的英文状态（Up 33 hours / Exited (0) 2 days ago）译成中文。
func cnStatus(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	rep := [][2]string{
		{"Less than a second", "不到 1 秒"},
		{"About a minute", "约 1 分钟"},
		{"About an hour", "约 1 小时"},
		{" seconds", " 秒"}, {" second", " 秒"},
		{" minutes", " 分钟"}, {" minute", " 分钟"},
		{" hours", " 小时"}, {" hour", " 小时"},
		{" days", " 天"}, {" day", " 天"},
		{" weeks", " 周"}, {" week", " 周"},
		{" months", " 个月"}, {" month", " 个月"},
		{" years", " 年"}, {" year", " 年"},
		{"About ", "约 "},
		{" ago", "前"},
	}
	for _, r := range rep {
		s = strings.ReplaceAll(s, r[0], r[1])
	}
	if strings.HasPrefix(s, "Up ") {
		s = "已运行 " + strings.TrimPrefix(s, "Up ")
	}
	if strings.HasPrefix(s, "Exited (") {
		if i := strings.Index(s, ") "); i > 0 {
			s = "已停止 · " + s[i+2:]
		} else {
			s = "已停止"
		}
	}
	if s == "Created" {
		s = "已创建"
	}
	if strings.HasPrefix(s, "Restarting") {
		s = "重启中"
	}
	if strings.HasPrefix(s, "Paused") {
		s = "已暂停"
	}
	return s
}

type Container struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Ports   string `json:"ports"`
	Created string `json:"created"`
	Project string `json:"project"`
	Uptime  string `json:"uptime"`
	CPU     string `json:"cpu"`
	Mem     string `json:"mem"`
}

type DockerSummary struct {
	Running  int    `json:"running"`
	Total    int    `json:"total"`
	Projects int    `json:"projects"`
	Images   int    `json:"images"`
	Updates  int    `json:"updates"`
	ImgText  string `json:"img_text"`
	BuildText string `json:"build_text"`
	CtrText  string `json:"ctr_text"`
	ImgReclaim string `json:"img_reclaim"`
	BuildReclaim string `json:"build_reclaim"`
	DataCount string `json:"data_count"`
}

func dockerAvailable() bool {
	if _, err := exec.LookPath("docker"); err != nil {
		return false
	}
	return exec.Command("docker", "info", "--format", "{{.ServerVersion}}").Run() == nil
}

func dockerContainers() []Container {
	if !dockerAvailable() {
		return nil
	}
	out, err := exec.Command("docker", "ps", "-a", "--format", "{{json .}}").Output()
	if err != nil {
		return nil
	}
	var rows []Container
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]string
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		c := Container{
			ID:      short(m["ID"]),
			Name:    m["Names"],
			Image:   m["Image"],
			State:   m["State"],
			Status:  cnStatus(m["Status"]),
			Ports:   m["Ports"],
			Created: m["RunningFor"],
			Project: m["Label"],
		}
		if c.State == "running" {
			c.Uptime = c.Status
		}
		rows = append(rows, c)
	}
	// 统计编排项目：靠 compose 项目标签
	out2, _ := exec.Command("docker", "ps", "-a", "--format", "{{.Label \"com.docker.compose.project\"}}").Output()
	proj := map[string]bool{}
	for _, l := range strings.Split(string(out2), "\n") {
		if s := strings.TrimSpace(l); s != "" {
			proj[s] = true
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows
}

func short(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func dockerImages() []map[string]any {
	if !dockerAvailable() {
		return nil
	}
	out, err := exec.Command("docker", "images", "--format", "{{json .}}").Output()
	if err != nil {
		return nil
	}
	var rows []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]string
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		rows = append(rows, map[string]any{
			"repo":     m["Repository"],
			"tag":      m["Tag"],
			"id":       short(m["ID"]),
			"size":     m["Size"],
			"created":  m["CreatedSince"],
			"dangling": m["Repository"] == "<none>",
		})
	}
	return rows
}

func dockerDisk() map[string]any {
	res := map[string]any{}
	if !dockerAvailable() {
		return res
	}
	out, err := exec.Command("docker", "system", "df", "--format", "{{json .}}").Output()
	if err != nil {
		return res
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]string
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		key := strings.ToLower(m["Type"])
		res[key] = map[string]any{
			"total":   m["TotalCount"],
			"active":  m["Active"],
			"size":    m["Size"],
			"reclaim": m["Reclaimable"],
		}
	}
	return res
}

func dockerSummary() DockerSummary {
	cs := dockerContainers()
	s := DockerSummary{Total: len(cs)}
	proj := map[string]bool{}
	for _, c := range cs {
		if c.State == "running" {
			s.Running++
		}
	}
	imgs := dockerImages()
	s.Images = len(imgs)
	s.Projects = len(proj)
	if !dockerAvailable() {
		return s
	}
	out, _ := exec.Command("docker", "ps", "-a", "--format", "{{.Label \"com.docker.compose.project\"}}").Output()
	for _, l := range strings.Split(string(out), "\n") {
		if v := strings.TrimSpace(l); v != "" {
			proj[v] = true
		}
	}
	s.Projects = len(proj)

	// 体积口径跟 docker system df 对齐（镜像 / 构建缓存 / 容器可写层）
	df := dockerDisk()
	if v, ok := df["images"].(map[string]any); ok {
		s.ImgText = fmt.Sprint(v["size"])
		s.ImgReclaim = fmt.Sprint(v["reclaim"])
	}
	if v, ok := df["build cache"].(map[string]any); ok {
		s.BuildText = fmt.Sprint(v["size"])
		s.BuildReclaim = fmt.Sprint(v["reclaim"])
	}
	if v, ok := df["containers"].(map[string]any); ok {
		s.CtrText = fmt.Sprint(v["size"])
	}
	if v, ok := df["volumes"].(map[string]any); ok {
		s.DataCount = fmt.Sprint(v["total"]) + " 个"
	}
	if s.ImgText == "" {
		s.ImgText = "—"
	}
	if s.BuildText == "" {
		s.BuildText = "—"
	}
	if s.CtrText == "" {
		s.CtrText = "—"
	}
	if s.ImgReclaim == "" {
		s.ImgReclaim = "—"
	}
	if s.BuildReclaim == "" {
		s.BuildReclaim = "—"
	}
	if s.DataCount == "" {
		s.DataCount = "—"
	}
	return s
}

func dockerStats() map[string][2]string {
	res := map[string][2]string{}
	if !dockerAvailable() {
		return res
	}
	ctx, cancel := contextWithTimeout(3 * time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "stats", "--no-stream", "--format", "{{.Name}}|{{.CPUPerc}}|{{.MemUsage}}").Output()
	if err != nil {
		return res
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, "|")
		if len(f) == 3 {
			res[f[0]] = [2]string{f[1], f[2]}
		}
	}
	return res
}

func apiDocker(w http.ResponseWriter, r *http.Request) {
	if !dockerAvailable() {
		ok(w, map[string]any{"available": false, "error": "没有检测到 Docker 服务（或当前进程无权限访问 docker.sock）"})
		return
	}
	cs := dockerContainers()
	stats := dockerStats()
	for i := range cs {
		if s, okp := stats[cs[i].Name]; okp {
			cs[i].CPU = s[0]
			cs[i].Mem = s[1]
		}
	}
	running := 0
	for _, c := range cs {
		if c.State == "running" {
			running++
		}
	}
	ok(w, map[string]any{
		"available":   true,
		"containers":  cs,
		"images":      dockerImages(),
		"disk":        dockerDisk(),
		"summary":     DockerSummary{Running: running, Total: len(cs), Images: len(dockerImages())},
		"server_info": dockerServerInfo(),
		"networks":    dockerNetworks(),
		"volumes":     dockerVolumes(),
	})
}

func dockerServerInfo() map[string]string {
	out, _ := exec.Command("docker", "info", "--format", "{{.ServerVersion}}|{{.OperatingSystem}}|{{.Architecture}}|{{.NCPU}}|{{.MemTotal}}|{{.Containers}}|{{.Images}}").Output()
	f := strings.Split(strings.TrimSpace(string(out)), "|")
	m := map[string]string{}
	keys := []string{"version", "os", "arch", "cpus", "mem", "containers", "images"}
	for i, k := range keys {
		if i < len(f) {
			m[k] = f[i]
		}
	}
	return m
}

func dockerNetworks() []map[string]string {
	out, err := exec.Command("docker", "network", "ls", "--format", "{{json .}}").Output()
	if err != nil {
		return nil
	}
	var rows []map[string]string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var m map[string]string
		if json.Unmarshal([]byte(line), &m) == nil {
			rows = append(rows, map[string]string{"name": m["Name"], "driver": m["Driver"], "scope": m["Scope"]})
		}
	}
	return rows
}

func dockerVolumes() []map[string]string {
	out, err := exec.Command("docker", "volume", "ls", "--format", "{{json .}}").Output()
	if err != nil {
		return nil
	}
	var rows []map[string]string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var m map[string]string
		if json.Unmarshal([]byte(line), &m) == nil {
			rows = append(rows, map[string]string{"name": m["Name"], "driver": m["Driver"], "mount": m["Mountpoint"]})
		}
	}
	return rows
}

func apiDockerAction(w http.ResponseWriter, r *http.Request) {
	action := r.URL.Query().Get("action")
	name := r.URL.Query().Get("name")
	if !dockerAvailable() {
		fail(w, errString("Docker 不可用"))
		return
	}
	if name == "" || !safeToken(name) {
		fail(w, errString("容器名不合法"))
		return
	}
	var args []string
	switch action {
	case "start", "stop", "restart", "pause", "unpause":
		args = []string{action, name}
	case "remove":
		args = []string{"rm", "-f", name}
	default:
		fail(w, errString("不支持的操作"))
		return
	}
	ctx, cancel := contextWithTimeout(30 * time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		fail(w, errString(strings.TrimSpace(string(out))+" "+err.Error()))
		return
	}
	ok(w, map[string]any{"result": strings.TrimSpace(string(out))})
}

func safeToken(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r == '-' || r == '_' || r == '.' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	return true
}

func atoiSafe(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}

type errString string

func (e errString) Error() string { return string(e) }
