package main

import (
	"net/http"
	"os"
	"strconv"
	"strings"
)

type Sensor struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
	Level string  `json:"level"`
}

func sensors() []Sensor {
	var out []Sensor
	zones, _ := os.ReadDir("/sys/class/thermal")
	for _, z := range zones {
		b, err := os.ReadFile("/sys/class/thermal/" + z.Name() + "/temp")
		if err != nil {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
		if err != nil {
			continue
		}
		v /= 1000
		name := z.Name()
		if tb, err := os.ReadFile("/sys/class/thermal/" + z.Name() + "/type"); err == nil {
			name = strings.TrimSpace(string(tb))
		}
		lv := "ok"
		if v >= 78 {
			lv = "danger"
		} else if v >= 66 {
			lv = "warn"
		}
		out = append(out, Sensor{Name: name, Value: round2(v), Unit: "℃", Level: lv})
	}
	return out
}

func cpuCache() string {
	paths, _ := os.ReadDir("/sys/devices/system/cpu/cpu0/cache")
	var size uint64
	for _, p := range paths {
		b, err := os.ReadFile("/sys/devices/system/cpu/cpu0/cache/" + p.Name() + "/size")
		if err != nil {
			continue
		}
		s := strings.TrimSpace(string(b))
		mult := uint64(1)
		if strings.HasSuffix(s, "K") {
			mult, s = 1024, strings.TrimSuffix(s, "K")
		} else if strings.HasSuffix(s, "M") {
			mult, s = 1024*1024, strings.TrimSuffix(s, "M")
		}
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			size += v * mult
		}
	}
	if size == 0 {
		return "—"
	}
	return fmtBytes(size)
}

func cpuMaxFreq() float64 {
	paths, _ := os.ReadDir("/sys/devices/system/cpu/cpu0/cpufreq")
	for _, p := range paths {
		if p.Name() == "cpuinfo_max_freq" {
			b, err := os.ReadFile("/sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_max_freq")
			if err == nil {
				if v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil {
					return round2(v / 1000)
				}
			}
		}
	}
	return 0
}

func apiHardware(w http.ResponseWriter, r *http.Request) {
	ls := loadAvgSlice()
	ok(w, map[string]any{
		"host": map[string]any{
			"hostname": hostname(),
			"os":       osPrettyName(),
			"kernel":   kernelRelease(),
			"arch":     archName(),
			"uptime":   uptimeText(),
			"board":    boardName(),
		},
		"cpu": map[string]any{
			"model":    cpuModel(),
			"cores":    cpuCores(),
			"freq":     cpuFreq(),
			"freq_max": cpuMaxFreq(),
			"cache":    cpuCache(),
			"percent":  lastSample().CPU,
			"load":     ls,
			"temp":     maxTemp(),
			"history":  history(),
		},
		"mem":     readMemInfo(),
		"sensors": sensors(),
		"disks":   diskDevices(),
		"nics":    interfaces(),
		"kernel_modules": len(kernelModules()),
		"gpu":     gpuInfo(),
	})
}

func kernelModules() []string {
	b, err := os.ReadFile("/proc/modules")
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}

func gpuInfo() string {
	for _, p := range []string{"/sys/class/drm/card0/device/uevent", "/sys/class/drm/card0/device/driver/module/drivers"} {
		if b, err := os.ReadFile(p); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if strings.HasPrefix(line, "DRIVER=") {
					return strings.TrimPrefix(line, "DRIVER=")
				}
			}
		}
	}
	return "集成显卡"
}

// ---------------- 服务进程 ----------------

type Unit struct {
	Name   string `json:"name"`
	Load   string `json:"load"`
	Active string `json:"active"`
	Sub    string `json:"sub"`
	Desc   string `json:"desc"`
}

func systemdUnits() []Unit {
	out, err := runCmd("systemctl", "list-units", "--type=service", "--all", "--no-legend", "--no-pager", "--plain")
	if err != nil && out == "" {
		return nil
	}
	var rows []Unit
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		name := strings.TrimPrefix(f[0], "●")
		if !strings.Contains(name, ".") {
			continue
		}
		desc := strings.Join(f[4:], " ")
		rows = append(rows, Unit{Name: name, Load: f[1], Active: f[2], Sub: f[3], Desc: desc})
	}
	return rows
}

func apiServices(w http.ResponseWriter, r *http.Request) {
	procs := topProcs(200)
	total := 0
	if entries, err := os.ReadDir("/proc"); err == nil {
		for _, e := range entries {
			if _, err := strconv.Atoi(e.Name()); err == nil {
				total++
			}
		}
	}
	units := systemdUnits()
	running := 0
	for _, u := range units {
		if u.Active == "active" {
			running++
		}
	}
	ok(w, map[string]any{
		"procs":   procs,
		"total":   total,
		"units":   units,
		"running": running,
		"failed":  failedServices(),
		"mem":     readMemInfo(),
		"cpu":     lastSample().CPU,
	})
}
