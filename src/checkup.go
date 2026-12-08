package main

import (
	"net/http"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type CheckItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level string `json:"level"` // ok / warn / danger / info
	Value string `json:"value"`
	Title string `json:"title"`
	Desc  string `json:"desc"`
	Page  string `json:"page"`
	Fix   string `json:"fix"`
}

type CheckupResult struct {
	Score    int            `json:"score"`
	Level    string         `json:"level"`
	Time     int64          `json:"time"`
	Duration string         `json:"duration"`
	Items    []CheckItem    `json:"items"`
	Counts   map[string]int `json:"counts"`
}

var (
	checkMu   sync.RWMutex
	lastCheck *CheckupResult
)

func checkupResult() CheckupResult {
	start := time.Now()
	items := []CheckItem{}

	// 温度
	t := maxTemp()
	if t > 0 {
		it := CheckItem{ID: "temp", Name: "CPU 温度", Value: ftoa(t) + "℃", Page: "hardware"}
		switch {
		case t >= 78:
			it.Level, it.Title, it.Desc = "danger", "温度过高", "CPU 温度 " + ftoa(t) + "℃，可能触发降频，检查散热与风道。"
		case t >= 66:
			it.Level, it.Title, it.Desc = "warn", "温度偏高", "CPU 温度 " + ftoa(t) + "℃，负载高时注意散热。"
		default:
			it.Level, it.Title, it.Desc = "ok", "温度正常", "CPU 温度 " + ftoa(t) + "℃，散热良好。"
		}
		items = append(items, it)
	}

	// 内存
	m := readMemInfo()
	if m.Total > 0 {
		it := CheckItem{ID: "mem", Name: "内存", Value: ftoa(m.Percent) + "%", Page: "services"}
		switch {
		case m.Percent >= 90:
			it.Level, it.Title, it.Desc = "danger", "内存吃紧", "已用 "+fmtBytes(m.Used)+" / "+fmtBytes(m.Total)+"，系统可能开始使用交换分区。"
		case m.Percent >= 78:
			it.Level, it.Title, it.Desc = "warn", "内存占用偏高", "已用 "+fmtBytes(m.Used)+" / "+fmtBytes(m.Total)+"。"
		default:
			it.Level, it.Title, it.Desc = "ok", "内存充足", "已用 "+fmtBytes(m.Used)+" / "+fmtBytes(m.Total)+"，可用 "+fmtBytes(m.Available)+"。"
		}
		items = append(items, it)
	}

	// 磁盘空间
	disks := diskUsages()
	var worst *DiskUsage
	for i := range disks {
		// /boot 这种几百兆的分区天然占用高，不代表数据盘有风险
		if disks[i].Mount == "/boot" || disks[i].Mount == "/boot/efi" {
			continue
		}
		if worst == nil || disks[i].Percent > worst.Percent {
			worst = &disks[i]
		}
	}
	if worst != nil {
		it := CheckItem{ID: "space", Name: "存储空间", Value: ftoa(worst.Percent) + "%", Page: "disk"}
		switch {
		case worst.Percent >= 92:
			it.Level, it.Title, it.Desc = "danger", "空间告急", worst.Mount+" 已用 "+ftoa(worst.Percent)+"%，仅剩 "+fmtBytes(worst.Avail)+"。"
		case worst.Percent >= 82:
			it.Level, it.Title, it.Desc = "warn", "空间偏紧", worst.Mount+" 已用 "+ftoa(worst.Percent)+"%，剩余 "+fmtBytes(worst.Avail)+"。"
		default:
			it.Level, it.Title, it.Desc = "ok", "空间充足", worst.Mount+" 已用 "+ftoa(worst.Percent)+"，剩余 "+fmtBytes(worst.Avail)+"。"
		}
		items = append(items, it)
	}

	// 硬盘健康
	devs := diskDevices()
	badDisc := 0
	var badNames []string
	for _, d := range devs {
		if d.Health == "warn" || d.Health == "fail" {
			badDisc++
			badNames = append(badNames, d.Name)
		}
	}
	it := CheckItem{ID: "diskhealth", Name: "硬盘健康", Value: strconv.Itoa(len(devs)) + " 块", Page: "disk"}
	if badDisc > 0 {
		it.Level, it.Title, it.Desc = "warn", "硬盘需要留意", strings.Join(badNames, "、") + " 报告了寿命或健康告警，建议尽快备份。"
	} else {
		it.Level, it.Title, it.Desc = "ok", "硬盘健康", "共 "+strconv.Itoa(len(devs))+" 块存储设备，未发现异常。"
	}
	items = append(items, it)

	// 系统服务
	failed := failedServices()
	it = CheckItem{ID: "services", Name: "系统服务", Value: strconv.Itoa(len(failed)) + " 个异常", Page: "services"}
	if len(failed) > 0 {
		more := ""
		if len(failed) > 4 {
			more = " 等 " + strconv.Itoa(len(failed)) + " 个"
		}
		it.Level, it.Title, it.Desc = "warn", "有服务处于失败状态", "失败的单元：" + strings.Join(head(failed, 4), "、") + more + "。"
	} else {
		it.Level, it.Title, it.Desc = "ok", "服务运行正常", "systemd 没有失败的单元。"
	}
	items = append(items, it)

	// Docker
	if dockerAvailable() {
		cs := dockerContainers()
		exited := 0
		for _, c := range cs {
			if c.State == "exited" || c.State == "dead" {
				exited++
			}
		}
		it = CheckItem{ID: "docker", Name: "Docker", Value: strconv.Itoa(len(cs)) + " 个容器", Page: "docker"}
		if exited > 0 {
			it.Level, it.Title, it.Desc = "warn", strconv.Itoa(exited)+" 个容器未运行", "容器已退出，若不是刻意停止，建议查看日志。"
		} else {
			it.Level, it.Title, it.Desc = "ok", "容器全部正常", "共 "+strconv.Itoa(len(cs))+" 个容器。"
		}
		items = append(items, it)
	}

	// SSH 安全
	ssh := sshConfig()
	it = CheckItem{ID: "ssh", Name: "SSH 安全", Value: sshLevelText(ssh), Page: "security"}
	if ssh.RootLogin || ssh.PasswordAuth {
		it.Level = "warn"
		var bits []string
		if ssh.RootLogin {
			bits = append(bits, "允许 root 直接登录")
		}
		if ssh.PasswordAuth {
			bits = append(bits, "开启密码登录")
		}
		it.Title, it.Desc = "SSH 配置可以更严", strings.Join(bits, "，")+"。建议改用密钥登录并禁止 root 远程登录。"
	} else {
		it.Level, it.Title, it.Desc = "ok", "SSH 配置良好", "已禁止 root 直接登录，使用密钥认证。"
	}
	items = append(items, it)

	// 防火墙
	fw := firewallState()
	it = CheckItem{ID: "firewall", Name: "防火墙", Value: fw.Label, Page: "security"}
	if !fw.Active {
		it.Level, it.Title, it.Desc = "warn", "未检测到防火墙规则", "系统没有生效的过滤规则，暴露在局域网的端口都可被访问。"
	} else {
		it.Level, it.Title, it.Desc = "ok", "防火墙已启用", "当前共有 "+strconv.Itoa(fw.Rules)+" 条过滤规则。"
	}
	items = append(items, it)

	// 对外监听端口
	ports := listeningPorts()
	exposed := 0
	for _, p := range ports {
		if p.Addr == "0.0.0.0" || p.Addr == "::" || p.Addr == "*" {
			exposed++
		}
	}
	it = CheckItem{ID: "ports", Name: "监听端口", Value: strconv.Itoa(exposed) + " 个对外", Page: "network"}
	if exposed > 12 {
		it.Level, it.Title, it.Desc = "warn", "对外端口较多", "有 "+strconv.Itoa(exposed)+" 个端口监听在所有网卡上，确认是否都需要对外。"
	} else {
		it.Level, it.Title, it.Desc = "ok", "端口暴露可控", "共 "+strconv.Itoa(len(ports))+" 个监听端口，其中 "+strconv.Itoa(exposed)+" 个对外。"
	}
	items = append(items, it)

	// 系统更新
	upd := upgradableCount()
	it = CheckItem{ID: "update", Name: "系统更新", Value: strconv.Itoa(upd) + " 个可更新", Page: "settings"}
	if upd > 0 {
		it.Level, it.Title, it.Desc = "info", "有可用更新", "包管理器报告 "+strconv.Itoa(upd)+" 个可更新的软件包。"
	} else {
		it.Level, it.Title, it.Desc = "ok", "系统为最新", "没有待安装的更新。"
	}
	items = append(items, it)

	// 运行时长 / 稳定性
	up := uptimeSeconds()
	it = CheckItem{ID: "uptime", Name: "运行状态", Value: durationText(time.Duration(up) * time.Second), Page: "hardware"}
	zombies := zombieCount()
	if zombies > 0 {
		it.Level, it.Title, it.Desc = "info", "存在僵尸进程", "有 "+strconv.Itoa(zombies)+" 个僵尸进程，通常无害，重启对应服务即可回收。"
	} else {
		it.Level, it.Title, it.Desc = "ok", "运行稳定", "系统已连续运行 "+durationText(time.Duration(up)*time.Second)+"，无异常进程。"
	}
	items = append(items, it)

	// 评分
	counts := map[string]int{"ok": 0, "warn": 0, "danger": 0, "info": 0}
	penalty := 0
	for _, it := range items {
		counts[it.Level]++
		switch it.Level {
		case "danger":
			penalty += 14
		case "warn":
			penalty += 6
		case "info":
			penalty += 1
		}
	}
	score := 100 - penalty
	if score < 30 {
		score = 30
	}
	level := "ok"
	if counts["danger"] > 0 {
		level = "danger"
	} else if counts["warn"] > 0 {
		level = "warn"
	}
	res := CheckupResult{
		Score: score, Level: level, Time: time.Now().Unix(),
		Duration: time.Since(start).Round(time.Millisecond).String(),
		Items:    items, Counts: counts,
	}
	return res
}

func head(l []string, n int) []string {
	if len(l) > n {
		return l[:n]
	}
	return l
}

func checkupSummary() CheckupSummary {
	checkMu.RLock()
	c := lastCheck
	checkMu.RUnlock()
	if c == nil {
		return CheckupSummary{Score: -1}
	}
	return CheckupSummary{Score: c.Score, Level: c.Level, Time: c.Time,
		Issues: c.Counts["warn"] + c.Counts["danger"]}
}

type CheckupSummary struct {
	Score  int   `json:"score"`
	Level  string `json:"level"`
	Time   int64  `json:"time"`
	Issues int    `json:"issues"`
}

func apiCheckup(w http.ResponseWriter, r *http.Request) {
	checkMu.RLock()
	c := lastCheck
	checkMu.RUnlock()
	if c == nil {
		ok(w, map[string]any{"report": nil})
		return
	}
	ok(w, map[string]any{"report": c, "history": checkHistory()})
}

func apiCheckupRun(w http.ResponseWriter, r *http.Request) {
	res := checkupResult()
	checkMu.Lock()
	lastCheck = &res
	checkMu.Unlock()
	persistCheck(&res)
	ok(w, map[string]any{"report": res, "history": checkHistory()})
}

func persistCheck(res *CheckupResult) {
	b, _ := json.MarshalIndent(res, "", "  ")
	_ = os.WriteFile(dataPath("checkup.json"), b, 0o644)
	var hist []CheckupSummary
	if hb, err := os.ReadFile(dataPath("checkup_history.json")); err == nil {
		_ = json.Unmarshal(hb, &hist)
	}
	hist = append([]CheckupSummary{{Score: res.Score, Level: res.Level, Time: res.Time,
		Issues: res.Counts["warn"] + res.Counts["danger"]}}, hist...)
	if len(hist) > 30 {
		hist = hist[:30]
	}
	hb, _ := json.MarshalIndent(hist, "", "  ")
	_ = os.WriteFile(dataPath("checkup_history.json"), hb, 0o644)
}

func checkHistory() []CheckupSummary {
	var hist []CheckupSummary
	if hb, err := os.ReadFile(dataPath("checkup_history.json")); err == nil {
		_ = json.Unmarshal(hb, &hist)
	}
	return hist
}

func initCheckCache() {
	if b, err := os.ReadFile(dataPath("checkup.json")); err == nil {
		var res CheckupResult
		if json.Unmarshal(b, &res) == nil {
			lastCheck = &res
		}
	}
}

func failedServices() []string {
	out, err := runCmd("systemctl", "list-units", "--state=failed", "--no-legend", "--no-pager", "--plain")
	if err != nil && out == "" {
		return nil
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && strings.Contains(f[0], ".") {
			names = append(names, f[0])
		}
	}
	return names
}

func upgradableCount() int {
	out, err := runCmd("apt", "list", "--upgradable")
	if err != nil || out == "" {
		return 0
	}
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "/") && strings.Contains(line, "[") {
			n++
		}
	}
	return n
}

func zombieCount() int {
	entries, _ := os.ReadDir("/proc")
	n := 0
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		s := string(b)
		if i := strings.LastIndex(s, ")"); i > 0 {
			f := strings.Fields(s[i+1:])
			if len(f) > 0 && f[0] == "Z" {
				n++
			}
		}
	}
	return n
}
