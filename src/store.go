package main

import (
	"net/http"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"
)

// ---------------- 设置 ----------------

type Settings struct {
	NavHidden    []string `json:"nav_hidden"`
	RefreshSec   int      `json:"refresh_sec"`
	NotifyOn     bool     `json:"notify_on"`
	TempWarn     float64  `json:"temp_warn"`
	DiskWarn     float64  `json:"disk_warn"`
	MemWarn      float64  `json:"mem_warn"`
	BigscreenPass string  `json:"bigscreen_pass"`
	Compact      bool     `json:"compact"`
	ShowAiButton bool     `json:"show_ai_button"`
}

var (
	settingsMu sync.RWMutex
	settings   = Settings{
		RefreshSec:   5,
		NotifyOn:     true,
		TempWarn:     70,
		DiskWarn:     85,
		MemWarn:      85,
		ShowAiButton: true,
	}
)

func loadSettings() {
	b, err := os.ReadFile(dataPath("settings.json"))
	if err != nil {
		return
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	_ = json.Unmarshal(b, &settings)
	if settings.RefreshSec < 2 {
		settings.RefreshSec = 5
	}
}

func getSettings() Settings {
	settingsMu.RLock()
	defer settingsMu.RUnlock()
	return settings
}

func saveSettings() {
	b, _ := json.MarshalIndent(settings, "", "  ")
	_ = os.WriteFile(dataPath("settings.json"), b, 0o644)
}

func apiSettings(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{
		"settings": getSettings(),
		"version":  version,
		"build":    buildNum,
		"data_dir": dataDir,
	})
}

func apiSettingsSave(w http.ResponseWriter, r *http.Request) {
	var s Settings
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		fail(w, err)
		return
	}
	settingsMu.Lock()
	settings = s
	if settings.RefreshSec < 2 {
		settings.RefreshSec = 5
	}
	settingsMu.Unlock()
	saveSettings()
	ok(w, getSettings())
}

// ---------------- 通知 ----------------

type NotifyEvent struct {
	ID        string `json:"id"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Page      string `json:"page"`
	Time      int64  `json:"time"`
	Read      bool   `json:"read"`
	Processed bool   `json:"processed"`
	Key       string `json:"key"`
}

var (
	notifyMu     sync.Mutex
	notifyEvents []NotifyEvent
)

func loadNotify() {
	b, err := os.ReadFile(dataPath("notify.json"))
	if err != nil {
		return
	}
	notifyMu.Lock()
	defer notifyMu.Unlock()
	_ = json.Unmarshal(b, &notifyEvents)
}

func saveNotify() {
	b, _ := json.MarshalIndent(notifyEvents, "", "  ")
	_ = os.WriteFile(dataPath("notify.json"), b, 0o644)
}

func addNotify(level, title, body, page, key string) {
	notifyMu.Lock()
	defer notifyMu.Unlock()
	now := time.Now().Unix()
	for _, e := range notifyEvents {
		if e.Key == key && now-e.Time < 6*3600 {
			return
		}
	}
	notifyEvents = append([]NotifyEvent{{
		ID: randID(), Level: level, Title: title, Body: body, Page: page, Time: now, Key: key,
	}}, notifyEvents...)
	if len(notifyEvents) > 200 {
		notifyEvents = notifyEvents[:200]
	}
	saveNotify()
}

func randID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func unreadCount() int {
	notifyMu.Lock()
	defer notifyMu.Unlock()
	n := 0
	for _, e := range notifyEvents {
		if !e.Read {
			n++
		}
	}
	return n
}

func apiNotify(w http.ResponseWriter, r *http.Request) {
	notifyMu.Lock()
	list := make([]NotifyEvent, len(notifyEvents))
	copy(list, notifyEvents)
	notifyMu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].Time > list[j].Time })
	ok(w, map[string]any{"events": list, "unread": unreadCount()})
}

func apiNotifyRead(w http.ResponseWriter, r *http.Request) {
	notifyMu.Lock()
	if r.URL.Query().Get("all") == "1" {
		for i := range notifyEvents {
			notifyEvents[i].Read = true
		}
	} else {
		id := r.URL.Query().Get("id")
		for i := range notifyEvents {
			if notifyEvents[i].ID == id {
				notifyEvents[i].Read = true
			}
		}
	}
	saveNotify()
	notifyMu.Unlock()
	ok(w, map[string]any{"unread": unreadCount()})
}

// watcher 定期检查阈值，把异常写进通知中心
func startWatcher() {
	go func() {
		time.Sleep(8 * time.Second)
		for {
			st := getSettings()
			if st.NotifyOn {
				if t := maxTemp(); t >= st.TempWarn {
					addNotify("warn", "CPU 温度偏高", "当前温度 "+ftoa(t)+"℃，超过告警阈值 "+ftoa(st.TempWarn)+"℃。", "hardware", "temp")
				}
				for _, d := range diskUsages() {
					if d.Kind == "0-system" {
						continue
					}
					if d.Percent >= st.DiskWarn {
						addNotify("warn", "存储空间不足", d.Mount+" 已用 "+ftoa(d.Percent)+"%，建议清理。", "cleanup", "disk:"+d.Mount)
					}
				}
				if m := readMemInfo(); m.Percent >= st.MemWarn {
					addNotify("warn", "内存占用偏高", "已用 "+ftoa(m.Percent)+"%，共 "+fmtBytes(m.Total)+"。", "services", "mem")
				}
				if cs := dockerContainers(); len(cs) > 0 {
					for _, c := range cs {
						if c.State == "exited" || c.State == "dead" {
							addNotify("danger", "容器已退出", "容器 "+c.Name+" 处于 "+c.State+" 状态。", "docker", "ctr:"+c.Name)
						}
					}
				}
			}
			time.Sleep(2 * time.Minute)
		}
	}()
}

func ftoa(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}
