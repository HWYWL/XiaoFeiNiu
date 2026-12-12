package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type DiskUsage struct {
	Mount   string  `json:"mount"`
	Device  string  `json:"device"`
	FSType  string  `json:"fstype"`
	Total   uint64  `json:"total"`
	Used    uint64  `json:"used"`
	Avail   uint64  `json:"avail"`
	Percent float64 `json:"percent"`
	Kind    string  `json:"kind"`
}

type DiskDev struct {
	Name       string      `json:"name"`
	Model      string      `json:"model"`
	Vendor     string      `json:"vendor"`
	Rev        string      `json:"rev"`
	Serial     string      `json:"serial"`
	Bus        string      `json:"bus"`
	Size       uint64      `json:"size"`
	Rotational bool        `json:"rotational"`
	Kind       string      `json:"kind"`
	Temp       float64     `json:"temp"`
	Health     string      `json:"health"`
	HealthNote string      `json:"health_note"`
	Wear       string      `json:"wear"`
	Mounts     string      `json:"mounts"`
	FSType     string      `json:"fstype"`
	Smart      *SmartProbe `json:"smart,omitempty"`
}

var realFS = map[string]bool{
	"ext4": true, "ext3": true, "xfs": true, "btrfs": true, "f2fs": true,
	"trimafs": true, "vfat": true, "ntfs": true, "exfat": true, "zfs": true,
}

func diskUsages() []DiskUsage {
	f, err := os.Open("/proc/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []DiskUsage
	seen := map[string]bool{}
	seenDev := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		dev, mount, fstype := fields[0], fields[1], fields[2]
		if !realFS[fstype] || seen[mount] {
			continue
		}
		if strings.HasPrefix(mount, "/vol1/docker") || strings.HasPrefix(mount, "/var/apps") {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(mount, &st); err != nil {
			continue
		}
		total := st.Blocks * uint64(st.Bsize)
		avail := st.Bavail * uint64(st.Bsize)
		used := (st.Blocks - st.Bfree) * uint64(st.Bsize)
		if total == 0 {
			continue
		}
		d := DiskUsage{
			Mount: mount, Device: dev, FSType: fstype,
			Total: total, Used: used, Avail: avail,
			Percent: round2(float64(used) / float64(total) * 100),
			Kind:    mountKind(mount),
		}
		if prev, exists := seenDev[dev]; exists {
			// 同一设备重复挂载：优先保留 /vol* 这种短路径
			if len(mount) < len(prev) {
				for i := range out {
					if out[i].Mount == prev {
						out[i].Mount = mount
						out[i].Percent = round2(float64(out[i].Used) / float64(out[i].Total) * 100)
					}
				}
				seenDev[dev] = mount
			}
			continue
		}
		seenDev[dev] = mount
		out = append(out, d)
	}
	// trimafs 是 fnOS 给存储卷做的 fuse 视图（/fs 与 /vol1 同容量同用量）。
	// /proc/mounts 里两者的先后顺序不固定，因此统一在收集完后按容量去重，
	// 避免汇总容量时把同一块卷算两遍。
	out = dropFuseMirror(out)
	// 系统盘排前面，其余按挂载点
	sortDisks(out)
	return out
}

// dropFuseMirror 去掉与真实块设备容量相同的 fuse 镜像挂载（如 trimafs 的 /fs）。
func dropFuseMirror(l []DiskUsage) []DiskUsage {
	if len(l) < 2 {
		return l
	}
	keep := make([]DiskUsage, 0, len(l))
	for i, d := range l {
		mirror := false
		if d.FSType == "trimafs" || d.FSType == "fuse.trimafs" {
			for j, o := range l {
				if i == j || o.FSType == "trimafs" || o.FSType == "fuse.trimafs" {
					continue
				}
				if o.Total == d.Total {
					mirror = true
					break
				}
			}
		}
		if !mirror {
			keep = append(keep, d)
		}
	}
	return keep
}

func sortDisks(l []DiskUsage) {
	for i := 0; i < len(l); i++ {
		for j := i + 1; j < len(l); j++ {
			if l[j].Kind < l[i].Kind || (l[j].Kind == l[i].Kind && l[j].Mount < l[i].Mount) {
				l[i], l[j] = l[j], l[i]
			}
		}
	}
}

func mountKind(mount string) string {
	switch {
	case mount == "/" || mount == "/boot" || mount == "/boot/efi":
		return "0-system"
	case strings.HasPrefix(mount, "/vol"):
		return "1-storage"
	default:
		return "2-other"
	}
}

func diskDevices() []DiskDev {
	entries, _ := os.ReadDir("/sys/block")
	mounts := diskUsages()
	var out []DiskDev
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "zram") ||
			strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "dm-") ||
			strings.HasPrefix(name, "md") || strings.HasPrefix(name, "sr") ||
			strings.HasSuffix(name, "boot0") || strings.HasSuffix(name, "boot1") ||
			strings.HasSuffix(name, "rpmb") {
			continue
		}
		base := filepath.Join("/sys/block", name)
		if _, err := os.Stat(filepath.Join(base, "device")); err != nil {
			continue
		}
		d := DiskDev{Name: name, Kind: "disk"}
		if b, err := os.ReadFile(filepath.Join(base, "size")); err == nil {
			if v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64); err == nil {
				d.Size = v * 512
			}
		}
		if b, err := os.ReadFile(filepath.Join(base, "queue/rotational")); err == nil {
			d.Rotational = strings.TrimSpace(string(b)) == "1"
		}
		switch {
		case strings.HasPrefix(name, "nvme"):
			d.Kind = "nvme"
		case strings.HasPrefix(name, "mmc"):
			d.Kind = "emmc"
		case strings.HasPrefix(name, "sd"):
			if d.Rotational {
				d.Kind = "hdd"
			} else {
				d.Kind = "ssd"
			}
		}
		for _, f := range []string{"device/model", "device/name"} {
			if b, err := os.ReadFile(filepath.Join(base, f)); err == nil {
				if s := strings.TrimSpace(string(b)); s != "" {
					d.Model = s
					break
				}
			}
		}
		if b, err := os.ReadFile(filepath.Join(base, "device/serial")); err == nil {
			d.Serial = strings.TrimSpace(string(b))
		}
		// 厂商 / 固件版本：SATA、USB 桥接盒都会把厂商标识写在这里，eMMC 没有
		if b, err := os.ReadFile(filepath.Join(base, "device/vendor")); err == nil {
			d.Vendor = strings.TrimSpace(string(b))
		}
		for _, f := range []string{"device/rev", "device/firmware_rev"} {
			if b, err := os.ReadFile(filepath.Join(base, f)); err == nil {
				if s := strings.TrimSpace(string(b)); s != "" {
					d.Rev = s
					break
				}
			}
		}
		// 总线类型用 sysfs 真实路径判断（nvme / mmc / usb / ata / scsi），比猜设备名前缀可靠
		d.Bus = stInterface(name)
		// eMMC 寿命（JEDEC 0x01-0x0A → 10%-100%，0x0B 表示超出额定寿命）
		for _, f := range []string{"device/life_time", "device/health"} {
			if b, err := os.ReadFile(filepath.Join(base, f)); err == nil {
				raw := strings.TrimSpace(string(b))
				if f == "device/life_time" {
					parts := strings.Fields(raw)
					if len(parts) >= 2 {
						if v, ok := parseJEDEC(parts[1]); ok {
							if v >= 0x0B {
								d.Wear = "已超出额定寿命"
								d.HealthNote = "eMMC 写入寿命已耗尽，建议尽快备份重要数据"
							} else if v >= 0x01 && v <= 0x0A {
								pct := int(v) * 10
								// JEDEC 是区间值：0x01 = 已用 0–10%，0x02 = 10–20%…
								d.Wear = "已用 " + strconv.Itoa(pct-10) + "–" + strconv.Itoa(pct) + "%"
								if pct >= 80 {
									d.HealthNote = "eMMC 寿命消耗较高"
								}
							}
						}
					}
				}
			}
		}
		if b, err := os.ReadFile(filepath.Join(base, "device/pre_eol_info")); err == nil {
			if v, ok := parseJEDEC(string(b)); ok && v > 1 {
				d.HealthNote = "eMMC 已进入寿命预警状态"
			}
		}
		fsSet := []string{}
		for _, m := range mounts {
			if strings.Contains(m.Device, name) {
				if d.Mounts != "" {
					d.Mounts += " · "
				}
				d.Mounts += m.Mount
				dupFS := false
				for _, f := range fsSet {
					if f == m.FSType {
						dupFS = true
						break
					}
				}
				if !dupFS {
					fsSet = append(fsSet, m.FSType)
				}
			}
		}
		if len(fsSet) > 0 {
			d.FSType = strings.Join(fsSet, " · ")
		}
		if d.Temp == 0 {
			d.Temp = blockTemp(name)
		}
		if d.HealthNote != "" {
			d.Health = "warn"
		} else {
			d.Health = "ok"
		}
		// SMART 是实测结论：读得到就给属性，读不到就把原因写清楚（前端据此决定显示什么）
		if sm := smartProbeOf(name); sm != nil {
			d.Smart = sm
			if sm.OK && sm.Health == "fail" {
				d.Health = "warn"
				d.HealthNote = "SMART 自检失败"
			}
			if sm.OK && d.Temp == 0 && sm.Temp > 0 {
				d.Temp = sm.Temp
			}
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		// 容器/虚拟化环境兜底
		for _, m := range mounts {
			out = append(out, DiskDev{Name: m.Device, Kind: "disk", Mounts: m.Mount, FSType: m.FSType, Health: "ok"})
		}
	}
	return out
}

func blockTemp(name string) float64 {
	paths, _ := filepath.Glob("/sys/block/" + name + "/device/hwmon/hwmon*/temp1_input")
	var max float64
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil {
			if v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil {
				if v/1000 > max {
					max = v / 1000
				}
			}
		}
	}
	return round2(max)
}

// parseJEDEC 解析 eMMC 的 JEDEC 字节（sysfs 里是 "0x01 0x01" 这种带前缀的十六进制）
func parseJEDEC(s string) (uint64, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimPrefix(s, "0x")
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 8)
	if err != nil {
		return 0, false
	}
	return v, true
}

/* ---------------- SMART 实测结论 ----------------
 *
 * 飞牛上应用以包用户运行（uid≠0），SMART 大概率读不到，但「读不到」有三种完全不同的
 * 原因，前端要能分开说：设备根本没有 SMART 通道（eMMC/MMC）、没有 CAP_SYS_RAWIO、
 * USB 桥接芯片不认。这里跑一次 smartctl -a -j 拿到真实原因，并缓存 10 分钟
 * ——硬件页会反复打开，不能每次都去戳一遍磁盘。
 */

type SmartProbe struct {
	OK      bool    `json:"ok"`     // 真的读到了 SMART 结构
	Msg     string  `json:"msg"`    // 读不到时的人话原因（读到了为空）
	Health  string  `json:"health"` // ok / fail / ""（未知）
	Temp    float64 `json:"temp"`
	PowerOn int     `json:"power_on"` // 小时
	At      string  `json:"at"`
}

var (
	smartMu     sync.Mutex
	smartCache  = map[string]SmartProbe{}
	smartExpire = map[string]time.Time{}
	smartTTL    = 10 * time.Minute
)

// smartWhy 把 smartctl 的原始一句翻成中文，翻不了就原样返回（带设备名的那半截去掉）
func smartWhy(msg string) string {
	m := strings.TrimSpace(msg)
	if i := strings.Index(m, ": "); i >= 0 && strings.HasPrefix(m, "/dev/") {
		m = strings.TrimSpace(m[i+2:])
	}
	low := strings.ToLower(m)
	switch {
	case m == "":
		return "smartctl 没有返回任何数据"
	case strings.Contains(low, "unable to detect device type"):
		return "这块是 eMMC/MMC 设备，smartctl 没有对应的读取通道"
	case strings.Contains(low, "permission denied"), strings.Contains(low, "operation not permitted"):
		return "读 SMART 需要 root（CAP_SYS_RAWIO），应用用户拿不到"
	case strings.Contains(low, "unknown usb bridge"), strings.Contains(low, "usb bridge"):
		return "USB 硬盘盒的桥接芯片不被 smartctl 识别"
	case strings.Contains(low, "unsupported"), strings.Contains(low, "not supported"):
		return "这块盘不支持标准 SMART"
	}
	return m
}

func smartProbeOf(name string) *SmartProbe {
	if name == "" {
		return nil
	}
	now := time.Now()
	smartMu.Lock()
	if t, ok := smartExpire[name]; ok && now.Before(t) {
		v := smartCache[name]
		smartMu.Unlock()
		return &v
	}
	smartMu.Unlock()

	p := SmartProbe{At: now.Format("15:04:05")}
	if _, err := exec.LookPath("smartctl"); err != nil {
		p.Msg = "系统没有 smartctl（smartmontools），读不到 SMART"
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		out, _ := exec.CommandContext(ctx, "smartctl", "-a", "-j", "/dev/"+name).Output()
		cancel()
		var raw struct {
			SmartStatus *struct {
				Passed bool `json:"passed"`
			} `json:"smart_status"`
			Temperature struct {
				Current int `json:"current"`
			} `json:"temperature"`
			PowerOnTime struct {
				Hours int `json:"hours"`
			} `json:"power_on_time"`
			Smartctl struct {
				Messages []struct {
					String string `json:"string"`
				} `json:"messages"`
			} `json:"smartctl"`
		}
		if len(strings.TrimSpace(string(out))) == 0 || json.Unmarshal(out, &raw) != nil {
			p.Msg = "smartctl 没有返回可解析的数据"
		} else if raw.SmartStatus == nil {
			// 没有 smart_status 就是没读到，不是「自检失败」——别把 eMMC 报成坏盘
			var msgs []string
			for _, m := range raw.Smartctl.Messages {
				if s := strings.TrimSpace(m.String); s != "" {
					msgs = append(msgs, s)
				}
			}
			if len(msgs) == 0 {
				p.Msg = "smartctl 认不出这块设备，没有 SMART 数据"
			} else {
				p.Msg = smartWhy(msgs[0])
			}
		} else {
			p.OK = true
			p.Health = "fail"
			if raw.SmartStatus.Passed {
				p.Health = "ok"
			}
			p.Temp = float64(raw.Temperature.Current)
			p.PowerOn = raw.PowerOnTime.Hours
		}
	}

	smartMu.Lock()
	smartCache[name] = p
	smartExpire[name] = now.Add(smartTTL)
	smartMu.Unlock()
	return &p
}

type SmartInfo struct {
	Available bool              `json:"available"`
	Error     string            `json:"error,omitempty"`
	Model     string            `json:"model"`
	Serial    string            `json:"serial"`
	Firmware  string            `json:"firmware"`
	Health    string            `json:"health"`
	Temp      float64           `json:"temp"`
	PowerOn   string            `json:"power_on"`
	Attrs     map[string]string `json:"attrs"`
}

func readSmart(dev string) SmartInfo {
	si := SmartInfo{Attrs: map[string]string{}}
	if _, err := exec.LookPath("smartctl"); err != nil {
		si.Error = "系统未安装 smartctl，无法读取 SMART"
		return si
	}
	out, err := exec.Command("smartctl", "-a", "-j", "/dev/"+dev).Output()
	if err != nil && len(out) == 0 {
		si.Error = err.Error()
		return si
	}
	si.Available = true
	s := string(out)
	if v := jsonString(s, "model_name"); v != "" {
		si.Model = v
	}
	if v := jsonString(s, "serial_number"); v != "" {
		si.Serial = v
	}
	if v := jsonString(s, "firmware_version"); v != "" {
		si.Firmware = v
	}
	if v := jsonString(s, "power_on_time"); v != "" {
		si.PowerOn = v
	}
	if strings.Contains(s, "\"passed\": true") || strings.Contains(s, "PASSED") {
		si.Health = "ok"
	} else if strings.Contains(s, "\"passed\": false") || strings.Contains(s, "FAILED") {
		si.Health = "fail"
	}
	return si
}

func jsonString(s, key string) string {
	i := strings.Index(s, "\""+key+"\"")
	if i < 0 {
		return ""
	}
	rest := s[i+len(key)+2:]
	c := strings.Index(rest, ":")
	if c < 0 {
		return ""
	}
	rest = strings.TrimSpace(rest[c+1:])
	if strings.HasPrefix(rest, "\"") {
		end := strings.Index(rest[1:], "\"")
		if end > 0 {
			return rest[1 : end+1]
		}
	}
	f := strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || r == '\n' || r == '}' })
	if len(f) > 0 {
		return strings.TrimSpace(f[0])
	}
	return ""
}

type DiskIO struct {
	Name  string  `json:"name"`
	Read  float64 `json:"read"`
	Write float64 `json:"write"`
}

func diskIO() []DiskIO {
	b, err := os.ReadFile("/proc/diskstats")
	if err != nil {
		return nil
	}
	var out []DiskIO
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		name := f[2]
		if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") {
			continue
		}
		r, _ := strconv.ParseFloat(f[5], 64)
		w, _ := strconv.ParseFloat(f[9], 64)
		out = append(out, DiskIO{Name: name, Read: r * 512, Write: w * 512})
	}
	return out
}

func apiDisk(w http.ResponseWriter, r *http.Request) {
	dev := strings.TrimPrefix(r.URL.Query().Get("smart"), "")
	resp := map[string]any{
		"usages":  diskUsages(),
		"devices": diskDevices(),
		"io":      diskIO(),
		"fs":      fsOverview(),
	}
	if dev != "" {
		resp["smart"] = readSmart(dev)
	}
	ok(w, resp)
}

type FsRow struct {
	Mount   string  `json:"mount"`
	Device  string  `json:"device"`
	FSType  string  `json:"fstype"`
	Total   uint64  `json:"total"`
	Used    uint64  `json:"used"`
	Percent float64 `json:"percent"`
	Inodes  string  `json:"inodes"`
}

func fsOverview() []FsRow {
	var out []FsRow
	for _, d := range diskUsages() {
		row := FsRow{Mount: d.Mount, Device: d.Device, FSType: d.FSType, Total: d.Total, Used: d.Used, Percent: d.Percent}
		var st syscall.Statfs_t
		if err := syscall.Statfs(d.Mount, &st); err == nil && st.Files > 0 {
			row.Inodes = strconv.FormatUint(st.Files-st.Ffree, 10) + " / " + strconv.FormatUint(st.Files, 10)
		}
		out = append(out, row)
	}
	return out
}
