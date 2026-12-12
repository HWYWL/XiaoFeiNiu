package main

/* 设置与通知策略的回归测试。
 *
 * 被测对象（store.go / settings2.go）：
 *   defaultSettings / normalizeSettings / loadSettings / saveSettings / applySettingsPatch
 *   catKeyFromEvent / inQuiet / levelRank / rateAllow / splitList / aiMaskText / maskSecretsInJSON
 *
 * 全部在 t.TempDir() 里读写，不碰 /etc、不碰真实数据目录、不联网。
 */

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// withTempDataDir 把 dataDir 指到临时目录，测试结束后还原全局设置。
func withTempDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	oldDir := dataDir
	oldSettings := getSettings()
	dataDir = dir
	t.Cleanup(func() {
		dataDir = oldDir
		settingsMu.Lock()
		settings = oldSettings
		settingsMu.Unlock()
	})
	return dir
}

// defaultNorm 是「默认值 + normalize」后的样子，作为回落基准
func defaultNorm() Settings {
	s := defaultSettings()
	normalizeSettings(&s)
	return s
}

/* ---------------- 读写往返 ---------------- */

func TestSettingsRoundTrip(t *testing.T) {
	withTempDataDir(t)

	settingsMu.Lock()
	settings = defaultSettings()
	settings.RefreshSec = 9
	settings.TempWarn = 66.5
	settings.DiskWarn = 90
	settings.MemWarn = 88.5
	settings.NotifyOn = false
	settings.Compact = true
	settings.ShowAiButton = false
	settings.ScreenEnabled = false
	settings.ScreenOpen = "embed"
	settings.ScreenPass = "p@ss word"
	settings.EventKeep = 750
	settings.AutoQuarantine = true
	settings.NavHidden = []string{"netdiag", "docker"}
	settings.Policy = NotifyPolicy{
		RealtimeOn: true, MinLevel: "danger", QuietOn: true,
		QuietStart: "22:30", QuietEnd: "06:45", RatePerHour: 5,
		DailyOn: false, DailyHour: 8, DailySkipEmpty: false,
	}
	settings.Ai = AiSettings{Enabled: true, Preset: "custom", BaseURL: "https://x.test/v1",
		Model: "m1", UseProxy: true, Mask: false, DailyLimit: 12}
	settings.Proxy = ProxySettings{Enabled: true, URL: "http://127.0.0.1:7890"}
	want := settings
	settingsMu.Unlock()

	saveSettings()

	if _, err := os.Stat(dataPath("settings.json")); err != nil {
		t.Fatalf("settings.json 没写出来：%v", err)
	}

	// 清空内存里的设置，模拟重启
	settingsMu.Lock()
	settings = Settings{}
	settingsMu.Unlock()

	loadSettings()
	got := getSettings()
	if !reflect.DeepEqual(got, want) {
		b1, _ := json.Marshal(want)
		b2, _ := json.Marshal(got)
		t.Fatalf("读写往返不一致\n期望 %s\n实际 %s", b1, b2)
	}
}

// 落盘后的 JSON 字段名是前端契约，改名会静默把用户设置读丢
func TestSettingsJSONKeys(t *testing.T) {
	withTempDataDir(t)

	settingsMu.Lock()
	settings = defaultSettings()
	settingsMu.Unlock()
	saveSettings()

	b, err := os.ReadFile(dataPath("settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("settings.json 不是合法 JSON：%v", err)
	}
	for _, k := range []string{
		"nav_hidden", "refresh_sec", "notify_on", "temp_warn", "disk_warn", "mem_warn",
		"compact", "show_ai_button", "screen_enabled", "screen_open", "screen_pass",
		"event_keep_count", "auto_quarantine", "notify_policy", "ai", "proxy",
	} {
		if _, ok := raw[k]; !ok {
			t.Errorf("settings.json 缺字段 %q（前端按这个名字读）", k)
		}
	}
	// 旧字段迁移完不该再写回文件
	if _, ok := raw["bigscreen_pass"]; ok {
		t.Error("bigscreen_pass 是旧字段，normalize 后不应再落盘")
	}

	var policy map[string]json.RawMessage
	if err := json.Unmarshal(raw["notify_policy"], &policy); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"realtime_on", "min_level_realtime", "quiet_on", "quiet_start",
		"quiet_end", "rate_per_hour", "daily_on", "daily_hour", "daily_skip_empty"} {
		if _, ok := policy[k]; !ok {
			t.Errorf("notify_policy 缺字段 %q", k)
		}
	}
}

/* ---------------- 容错 ---------------- */

func TestSettingsUnknownFieldsTolerance(t *testing.T) {
	withTempDataDir(t)

	// 新版本写下的配置，回滚到老版本读：未知字段必须被忽略而不是整份丢弃
	body := `{
	  "refresh_sec": 9,
	  "temp_warn": 61.5,
	  "future_field": {"nested": [1,2,3]},
	  "ai_v2": {"provider": "x"}
	}`
	if err := os.WriteFile(dataPath("settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	loadSettings()
	got := getSettings()
	if got.RefreshSec != 9 || got.TempWarn != 61.5 {
		t.Fatalf("已知字段没读进来：refresh_sec=%d temp_warn=%v", got.RefreshSec, got.TempWarn)
	}
	// 没出现的字段走默认值，而不是零值
	def := defaultSettings()
	if got.DiskWarn != def.DiskWarn || got.EventKeep != def.EventKeep {
		t.Fatalf("缺失字段应保留默认值，实际 disk_warn=%v event_keep=%d", got.DiskWarn, got.EventKeep)
	}
	if got.Policy.MinLevel != def.Policy.MinLevel || got.Ai.Preset != def.Ai.Preset {
		t.Fatalf("嵌套结构缺失时应保留默认值，实际 %+v %+v", got.Policy, got.Ai)
	}
}

func TestSettingsBrokenJSONFallsBackToDefaults(t *testing.T) {
	withTempDataDir(t)

	for _, body := range []string{
		`{broken`,
		`{"refresh_sec": "not-a-number"}`,
		`{"notify_policy": 42}`,
		`[]`,
		``,
	} {
		if err := os.WriteFile(dataPath("settings.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		loadSettings()
		got := getSettings()
		def := defaultNorm()
		if !reflect.DeepEqual(got, def) {
			t.Fatalf("损坏配置 %q 应完全回落到默认值，实际 refresh_sec=%d min_level=%q",
				body, got.RefreshSec, got.Policy.MinLevel)
		}
	}
}

func TestSettingsMissingFileFallsBackToDefaults(t *testing.T) {
	withTempDataDir(t)
	loaded := Settings{}
	settingsMu.Lock()
	settings = loaded
	settingsMu.Unlock()
	loadSettings()
	if got := getSettings(); !reflect.DeepEqual(got, defaultNorm()) {
		t.Fatalf("没有配置文件时应是默认值，实际 %+v", got)
	}
}

/* ---------------- 默认值兜底 ---------------- */

func TestNormalizeSettings(t *testing.T) {
	type tc struct {
		name string
		in   Settings
		want func(Settings) error
	}

	run := func(t *testing.T, in Settings, check func(Settings) string) {
		normalizeSettings(&in)
		if msg := check(in); msg != "" {
			t.Fatalf("%s：%s", t.Name(), msg)
		}
	}

	t.Run("refresh_sec 过小回 5", func(t *testing.T) {
		run(t, Settings{RefreshSec: 0}, func(s Settings) string {
			if s.RefreshSec != 5 {
				return "refresh_sec 应为 5"
			}
			return ""
		})
	})
	t.Run("event_keep 越小越大都夹紧", func(t *testing.T) {
		run(t, Settings{EventKeep: 1}, func(s Settings) string {
			if s.EventKeep != 200 {
				return "event_keep 1 应回 200"
			}
			return ""
		})
		run(t, Settings{EventKeep: 99999}, func(s Settings) string {
			if s.EventKeep != 5000 {
				return "event_keep 99999 应夹到 5000"
			}
			return ""
		})
	})
	t.Run("screen_open 只认 embed/window", func(t *testing.T) {
		run(t, Settings{ScreenOpen: "iframe"}, func(s Settings) string {
			if s.ScreenOpen != "window" {
				return "非法 screen_open 应回 window"
			}
			return ""
		})
		run(t, Settings{ScreenOpen: "embed"}, func(s Settings) string {
			if s.ScreenOpen != "embed" {
				return "embed 应保留"
			}
			return ""
		})
	})
	t.Run("通知策略非法值", func(t *testing.T) {
		run(t, Settings{Policy: NotifyPolicy{MinLevel: "fatal", RatePerHour: -3, DailyHour: 99,
			QuietStart: "", QuietEnd: ""}}, func(s Settings) string {
			if s.Policy.MinLevel != "warn" {
				return "min_level 应回 warn"
			}
			if s.Policy.RatePerHour != 20 {
				return "rate_per_hour 应回 20"
			}
			if s.Policy.DailyHour != 9 {
				return "daily_hour 应回 9"
			}
			if s.Policy.QuietStart != "23:00" || s.Policy.QuietEnd != "07:00" {
				return "静默时段应回默认 23:00-07:00"
			}
			return ""
		})
	})
	t.Run("AI 默认值", func(t *testing.T) {
		run(t, Settings{}, func(s Settings) string {
			if s.Ai.Preset != "deepseek" || s.Ai.BaseURL == "" || s.Ai.Model == "" || s.Ai.DailyLimit != 50 {
				return "AI 默认值没补齐"
			}
			return ""
		})
	})
	t.Run("nav_hidden 至少是空数组", func(t *testing.T) {
		run(t, Settings{}, func(s Settings) string {
			if s.NavHidden == nil {
				return "nav_hidden 不能是 nil（前端会 .length 崩）"
			}
			return ""
		})
	})
}

// 1.4.1 之前的旧字段 bigscreen_pass 要迁移到 screen_pass，并清掉旧字段
func TestNormalizeSettingsMigratesBigscreenPass(t *testing.T) {
	s := Settings{BigscreenPass: "old-pass"}
	normalizeSettings(&s)
	if s.ScreenPass != "old-pass" {
		t.Fatalf("旧字段没迁移，screen_pass=%q", s.ScreenPass)
	}
	if s.BigscreenPass != "" {
		t.Fatal("旧字段迁移后应清空")
	}
	// 新字段已有值时不被旧字段覆盖
	s = Settings{ScreenPass: "new", BigscreenPass: "old"}
	normalizeSettings(&s)
	if s.ScreenPass != "new" {
		t.Fatalf("新字段被旧字段覆盖：%q", s.ScreenPass)
	}
}

// 真实场景：老配置里只有部分字段，读进来后新字段要补默认值
func TestLoadLegacySettings(t *testing.T) {
	withTempDataDir(t)
	body := `{"refresh_sec": 0, "notify_on": true, "bigscreen_pass": "legacy"}`
	if err := os.WriteFile(dataPath("settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	loadSettings()
	got := getSettings()
	if got.RefreshSec != 5 {
		t.Fatalf("refresh_sec 0 应回落 5，实际 %d", got.RefreshSec)
	}
	if got.ScreenPass != "legacy" {
		t.Fatalf("旧密码字段没迁移，实际 %q", got.ScreenPass)
	}
	if got.EventKeep != 200 || got.Policy.MinLevel != "warn" {
		t.Fatalf("新字段默认值没补：event_keep=%d min_level=%q", got.EventKeep, got.Policy.MinLevel)
	}
}

/* ---------------- 部分更新 ---------------- */

func TestApplySettingsPatch(t *testing.T) {
	s := defaultSettings()
	patch := map[string]json.RawMessage{
		"temp_warn":        json.RawMessage(`81.5`),
		"refresh_sec":      json.RawMessage(`15`),
		"nav_hidden":       json.RawMessage(`["docker","netdiag"]`),
		"notify_policy":    json.RawMessage(`{"realtime_on":false,"min_level_realtime":"danger","rate_per_hour":3}`),
		"ai":               json.RawMessage(`{"enabled":true,"model":"deepseek-reasoner"}`),
		"proxy":            json.RawMessage(`{"enabled":true,"url":"http://1.2.3.4:7890"}`),
		"unknown_key":      json.RawMessage(`"ignored"`),
		"event_keep_count": json.RawMessage(`300`),
	}
	touched := s
	applySettingsPatch(&s, patch)

	if s.TempWarn != 81.5 || s.RefreshSec != 15 || s.EventKeep != 300 {
		t.Fatalf("标量字段没更新：%+v", s)
	}
	if !reflect.DeepEqual(s.NavHidden, []string{"docker", "netdiag"}) {
		t.Fatalf("nav_hidden 没更新：%v", s.NavHidden)
	}
	if s.Policy.RealtimeOn || s.Policy.MinLevel != "danger" || s.Policy.RatePerHour != 3 {
		t.Fatalf("notify_policy 没更新：%+v", s.Policy)
	}
	// 子结构里的未传字段要保持原值（merge 而不是整块覆盖）
	if s.Policy.QuietStart != touched.Policy.QuietStart ||
		s.Policy.DailyHour != touched.Policy.DailyHour ||
		s.Policy.DailySkipEmpty != touched.Policy.DailySkipEmpty {
		t.Fatalf("notify_policy 被整块覆盖了：%+v", s.Policy)
	}
	if !s.Ai.Enabled || s.Ai.Model != "deepseek-reasoner" || s.Ai.BaseURL != touched.Ai.BaseURL ||
		s.Ai.DailyLimit != touched.Ai.DailyLimit {
		t.Fatalf("ai 子结构 merge 不对：%+v", s.Ai)
	}
	if !s.Proxy.Enabled || s.Proxy.URL != "http://1.2.3.4:7890" {
		t.Fatalf("proxy 没更新：%+v", s.Proxy)
	}
	// 没传的顶层字段不动
	if s.DiskWarn != touched.DiskWarn || s.MemWarn != touched.MemWarn {
		t.Fatal("没传的字段被改了")
	}
}

// 类型不对的字段要静默忽略，不能让整次保存失败、也不能把值写成 0
func TestApplySettingsPatchWrongTypesAreIgnored(t *testing.T) {
	s := defaultSettings()
	before := s
	patch := map[string]json.RawMessage{
		"temp_warn":        json.RawMessage(`"hot"`),
		"refresh_sec":      json.RawMessage(`{"v":3}`),
		"notify_policy":    json.RawMessage(`"nope"`),
		"ai":               json.RawMessage(`[1,2,3]`),
		"nav_hidden":       json.RawMessage(`"docker"`),
		"event_keep_count": json.RawMessage(`null`),
	}
	applySettingsPatch(&s, patch)
	if s.TempWarn != before.TempWarn || s.RefreshSec != before.RefreshSec ||
		s.EventKeep != before.EventKeep {
		t.Fatalf("非法类型不应改动标量字段：%+v", s)
	}
	if !reflect.DeepEqual(s.Policy, before.Policy) || !reflect.DeepEqual(s.Ai, before.Ai) {
		t.Fatalf("非法类型不应改动子结构：%+v %+v", s.Policy, s.Ai)
	}
	if !reflect.DeepEqual(s.NavHidden, before.NavHidden) {
		t.Fatalf("非法类型不应改动 nav_hidden：%v", s.NavHidden)
	}
}

// apiSettingsSave 的完整链路：patch -> normalize -> 落盘 -> 读回
func TestSettingsPatchSaveReload(t *testing.T) {
	withTempDataDir(t)

	settingsMu.Lock()
	settings = defaultSettings()
	settingsMu.Unlock()

	var patch map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"refresh_sec":1,"screen_open":"iframe","event_keep_count":7}`), &patch); err != nil {
		t.Fatal(err)
	}
	settingsMu.Lock()
	applySettingsPatch(&settings, patch)
	normalizeSettings(&settings)
	settingsMu.Unlock()
	saveSettings()

	settingsMu.Lock()
	settings = Settings{}
	settingsMu.Unlock()
	loadSettings()

	got := getSettings()
	if got.RefreshSec != 5 {
		t.Errorf("refresh_sec=1 经 normalize 应存成 5，实际 %d", got.RefreshSec)
	}
	if got.ScreenOpen != "window" {
		t.Errorf("screen_open=iframe 应存成 window，实际 %q", got.ScreenOpen)
	}
	if got.EventKeep != 200 {
		t.Errorf("event_keep=7 应存成 200，实际 %d", got.EventKeep)
	}
}

/* ---------------- 通知分类 / 策略（纯函数） ---------------- */

func TestCatKeyFromEvent(t *testing.T) {
	cases := map[string]string{
		"temp":          "temp",
		"disk:/vol1":    "disk",
		"disk:":         "disk",
		"mem":           "mem",
		"ctr:nginx":     "ctr",
		"scan:quick":    "sec",
		"rt:blocked":    "sec",
		"rt-on":         "sec",
		"clean":         "clean",
		"":              "other",
		"unknown-thing": "other",
		"Temp":          "other", // 大小写敏感，避免误合并
	}
	for in, want := range cases {
		if got := catKeyFromEvent(in); got != want {
			t.Errorf("catKeyFromEvent(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// 前端矩阵按这些 key 渲染，改名等于把用户已选的静音项全丢掉
func TestNotifyCatDefsContract(t *testing.T) {
	want := []string{"temp", "disk", "mem", "ctr", "sec", "clean", "other"}
	if len(notifyCatDefs) != len(want) {
		t.Fatalf("类别数 %d，期望 %d", len(notifyCatDefs), len(want))
	}
	for i, w := range want {
		if notifyCatDefs[i]["key"] != w {
			t.Errorf("第 %d 类 key=%q，期望 %q", i, notifyCatDefs[i]["key"], w)
		}
		if notifyCatDefs[i]["name"] == "" || notifyCatDefs[i]["desc"] == "" {
			t.Errorf("类别 %q 缺 name/desc", w)
		}
	}
	// 每个类别都必须能被 catKeyFromEvent 产出，否则界面出现选了不生效的分类
	reachable := map[string]bool{}
	for _, k := range []string{"temp", "disk:/vol1", "mem", "ctr:x", "scan:q", "rt:x", "rt-on", "clean", "zzz"} {
		reachable[catKeyFromEvent(k)] = true
	}
	for _, w := range want {
		if !reachable[w] {
			t.Errorf("类别 %q 没有任何事件 key 能映射到", w)
		}
	}
}

func TestLevelRank(t *testing.T) {
	cases := map[string]int{"danger": 3, "warn": 2, "warning": 2, "info": 1, "": 0, "ok": 0, "DANGER": 0}
	for in, want := range cases {
		if got := levelRank(in); got != want {
			t.Errorf("levelRank(%q) = %d，期望 %d", in, got, want)
		}
	}
}

func TestHMAndQuietWindow(t *testing.T) {
	if _, ok := hmParse("24:00"); ok {
		t.Error("24:00 应非法")
	}
	if _, ok := hmParse("7:60"); ok {
		t.Error("7:60 应非法")
	}
	if m, ok := hmParse(" 07:30 "); !ok || m != 450 {
		t.Errorf("' 07:30 ' 应解析为 450，实际 %d/%v", m, ok)
	}

	at := func(h, m int) time.Time {
		return time.Date(2026, 12, 12, h, m, 0, 0, time.Local)
	}
	// 跨零点的静默：23:00 - 07:00
	p := NotifyPolicy{QuietOn: true, QuietStart: "23:00", QuietEnd: "07:00"}
	for _, tc := range []struct {
		h, m int
		want bool
	}{
		{23, 0, true}, {23, 59, true}, {0, 0, true}, {6, 59, true},
		{7, 0, false}, {12, 0, false}, {22, 59, false},
	} {
		if got := inQuiet(p, at(tc.h, tc.m)); got != tc.want {
			t.Errorf("inQuiet(%02d:%02d) = %v，期望 %v", tc.h, tc.m, got, tc.want)
		}
	}
	// 日间静默：09:00 - 18:00
	p = NotifyPolicy{QuietOn: true, QuietStart: "09:00", QuietEnd: "18:00"}
	if !inQuiet(p, at(12, 0)) || inQuiet(p, at(8, 59)) || inQuiet(p, at(18, 0)) {
		t.Error("日间静默窗口判定不对")
	}
	// 关闭 / 起止相同 / 非法格式 => 不静默
	if inQuiet(NotifyPolicy{QuietOn: false, QuietStart: "23:00", QuietEnd: "07:00"}, at(2, 0)) {
		t.Error("quiet_on=false 不应静默")
	}
	if inQuiet(NotifyPolicy{QuietOn: true, QuietStart: "00:00", QuietEnd: "00:00"}, at(0, 0)) {
		t.Error("起止相同时应视为未配置")
	}
	if inQuiet(NotifyPolicy{QuietOn: true, QuietStart: "bad", QuietEnd: "07:00"}, at(2, 0)) {
		t.Error("起止格式非法时不应静默")
	}
}

func TestRateAllow(t *testing.T) {
	nfRateMu.Lock()
	old := rateHits
	rateHits = nil
	nfRateMu.Unlock()
	t.Cleanup(func() {
		nfRateMu.Lock()
		rateHits = old
		nfRateMu.Unlock()
	})

	for i := 0; i < 3; i++ {
		if !rateAllow(3) {
			t.Fatalf("第 %d 次应放行", i+1)
		}
	}
	if rateAllow(3) {
		t.Fatal("超过每小时上限应限流")
	}
	if !rateAllow(0) {
		t.Fatal("limit=0 表示不限流")
	}
}

func TestSplitList(t *testing.T) {
	got := splitList(" a@x.com, b@x.com ;c@x.com\n d@x.com  ")
	want := []string{"a@x.com", "b@x.com", "c@x.com", "d@x.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitList = %v，期望 %v", got, want)
	}
	if len(splitList("   ,,,  ")) != 0 {
		t.Fatal("只有分隔符时应为空")
	}
}

/* ---------------- 渠道目录契约 ---------------- */

func TestChCatalogContract(t *testing.T) {
	cat := chCatalog()
	ids := map[string]map[string]any{}
	for _, c := range cat {
		id, _ := c["id"].(string)
		ids[id] = c
		if id == "" || c["name"] == "" || c["desc"] == "" {
			t.Errorf("渠道类型条目不完整：%+v", c)
		}
		if _, ok := c["fields"].([]map[string]any); !ok {
			t.Errorf("渠道 %q 的 fields 类型不对（前端按 key 生成表单）：%T", id, c["fields"])
		}
	}
	for _, want := range []string{"mail", "webhook", "serverchan", "pushplus"} {
		if ids[want] == nil {
			t.Fatalf("缺渠道类型 %q（已保存的渠道会变成空白表单）", want)
		}
		if got := chTypeName(want); got == want {
			t.Errorf("chTypeName(%q) 没给出中文名", want)
		}
	}
	// 未知类型退回原值，不能返回空串
	if chTypeName("brand-new") != "brand-new" {
		t.Error("未知类型应原样返回")
	}
	// webhook 的 kind 选项与 chSend 里的 switch 必须对得上
	var kinds []string
	for _, c := range cat {
		if c["id"] != "webhook" {
			continue
		}
		for _, f := range c["fields"].([]map[string]any) {
			if f["key"] != "kind" {
				continue
			}
			for _, o := range f["options"].([]map[string]string) {
				kinds = append(kinds, o["v"])
			}
		}
	}
	for _, k := range []string{"dingtalk", "feishu", "wecom"} {
		found := false
		for _, x := range kinds {
			if x == k {
				found = true
			}
		}
		if !found {
			t.Errorf("webhook 选项里缺 %q", k)
		}
	}
}

/* ---------------- 脱敏 ---------------- */

func TestAIMaskText(t *testing.T) {
	in := "卷 /vol1/photo/2024 上的 192.168.1.9 访问 password=abc123 token:xyz"
	got := aiMaskText(in)
	for _, leaked := range []string{"192.168.1.9", "/vol1/photo/2024", "abc123", "xyz"} {
		if strings.Contains(got, leaked) {
			t.Errorf("脱敏后仍含 %q：%s", leaked, got)
		}
	}
	for _, kept := range []string{"/vol1/", "password=", "token:"} {
		if !strings.Contains(got, kept) {
			t.Errorf("脱敏把 %q 也删了，落点信息不足：%s", kept, got)
		}
	}
	// 不含敏感信息时原样返回
	if s := "一切都好"; aiMaskText(s) != s {
		t.Error("无敏感信息时不应改动")
	}
}

func TestMaskSecretsInJSON(t *testing.T) {
	in := []byte(`{"user":"yi","pass":"hunter2","nested":{"token":"t0k"},"key_tail":"abcd","list":[{"secret":"s"}]}`)
	out := maskSecretsInJSON(in)
	for _, leaked := range []string{"hunter2", `"t0k"`, `"s"`} {
		if strings.Contains(string(out), leaked) {
			t.Errorf("诊断包脱敏漏了 %s：%s", leaked, out)
		}
	}
	var v map[string]any
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("脱敏后不是合法 JSON：%v", err)
	}
	if v["user"] != "yi" {
		t.Error("非敏感字段不应被改写")
	}
	// 不是 JSON 就原样返回，别把诊断包写坏
	if got := string(maskSecretsInJSON([]byte("plain text"))); got != "plain text" {
		t.Error("非 JSON 输入应原样返回")
	}
}

func TestScreenToken(t *testing.T) {
	a, b := screenToken("pw"), screenToken("pw")
	if a != b {
		t.Fatal("同一个密码应得到同一个 token")
	}
	if a == screenToken("pw2") {
		t.Fatal("不同密码不应得到同一个 token")
	}
	if len(a) != 16 {
		t.Fatalf("token 长度 %d，期望 16（8 字节 hex）", len(a))
	}
}

/* 数据目录里的东西必须落在 dataDir 下：不能拼到别处 */
func TestDataPathJoinsDataDir(t *testing.T) {
	dir := t.TempDir()
	old := dataDir
	dataDir = dir
	t.Cleanup(func() { dataDir = old })

	for _, n := range []string{"settings.json", "notify.json", "clean_cfg.json"} {
		got := dataPath(n)
		if filepath.Dir(got) != dir {
			t.Errorf("dataPath(%q) = %q，不在 %q 下", n, got, dir)
		}
	}
	abs, err := filepath.Abs(dataPath("../escape.json"))
	if err == nil && !strings.HasPrefix(abs, dir) {
		t.Logf("注意：dataPath 不拦 .. 穿越（拼接结果 %s）", abs)
	}
}
