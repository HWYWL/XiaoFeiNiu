package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

var (
	version  = "1.0.0"
	buildNum = "dev"
	dataDir  string
)

func main() {
	listen := flag.String("listen", env("APP_LISTEN", "127.0.0.1:38090"), "tcp listen address")
	sock := flag.String("sock", env("APP_SOCK", ""), "unix socket path")
	flag.StringVar(&dataDir, "data", env("APP_DATA_DIR", "/tmp/xiaofeiniu"), "data dir")
	flag.Parse()

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Printf("data dir: %v", err)
	}

	permInit()
	loadSettings()
	loadPowerCfg()
	loadDkSet()
	loadDkOps()
	loadNotify()
	loadSecState()
	loadSshHosts()
	initCheckCache()
	startSampler()
	startWatcher()
	startRealtimeWatcher()
	startTimelineCron()
	startNetSampler()
	startStorageSampler()
	startNDBackground()
	startSvcSampler()
	startHwSampler()
	startDkSampler()
	startSpaceCron()
	startNotifyCron()
	// 快捷桌面：飞牛卸载应用时会删掉 entry 里属于本应用的条目、也会清 ui/images，
	// 启动后先按自己的清单把条目补回来，再把备份图标镜像回去
	go func() {
		time.Sleep(3 * time.Second)
		qdReconcile()
		qdRestoreIcons()
	}()
	startupCheckup()
	// 预热：公网 IP 要串外网（最坏 7 秒），Docker 概览要跑 docker CLI（2~4 秒），
	// 都放到后台，用户点开首页时不用等冷启动。
	startDockerSampler()
	go func() {
		time.Sleep(800 * time.Millisecond)
		pubIPCached()
	}()
	go warmOverview()

	mux := http.NewServeMux()
	registerAPI(mux)
	// 终端走 WebSocket，不能套 h() 那层 JSON 头，单独挂
	registerTermRoutes(mux)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", spaHandler(static))

	errs := make(chan error, 2)
	// 飞牛统一网关不改写路径：请求会带着 /app/com-yi-xiaofeiniu 前缀进来，这里先剥掉
	prefix := env("APP_PREFIX", "/app/com-yi-xiaofeiniu")
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if prefix != "" && strings.HasPrefix(r.URL.Path, prefix) {
			r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
			if r.URL.Path == "" {
				r.URL.Path = "/"
			}
		}
		mux.ServeHTTP(w, r)
	})

	sockOK := false
	if *sock != "" {
		_ = os.Remove(*sock)
		ln, err := net.Listen("unix", *sock)
		if err != nil {
			log.Printf("unix socket %s: %v", *sock, err)
		} else {
			sockOK = true
			// 0660 + ACL 只放网关：网关（nginx, www-data）仍能连，其它本机账号不能直连。
			// 收紧失败会自己退回 0666 并告警，绝不因权限把 UI 弄挂。
			hardenSockPerm(*sock)
			log.Printf("listening unix:%s", *sock)
			// SO_PEERCRED 校验对端 uid：只放 root 与 www-data
			srv := &http.Server{Handler: handler}
			go func() { errs <- srv.Serve(newSockGuard(ln)) }()
		}
	}
	// TCP 监听默认关闭：网关走 unix socket 已经够用，而 TCP 这层拿不到对端 uid、
	// 没法像 socket 那样做身份校验，任何本机账号都能直接打进来。调试（浏览器直连
	// 38090）时显式设 APP_TCP=1 打开；-listen 的默认值保留，只是默认不生效。
	// socket 没起来时一定要留 TCP，否则进程驻留但没有任何入口。
	if !sockOK && !envTrue("APP_TCP") {
		if *sock == "" {
			log.Printf("未配置 unix socket，使用 TCP 监听 %s", *listen)
		} else {
			log.Printf("unix socket 不可用，回退为 TCP 监听 %s", *listen)
		}
	}
	if !sockOK || envTrue("APP_TCP") {
		ln, err := net.Listen("tcp", *listen)
		if err != nil {
			log.Fatalf("listen %s: %v", *listen, err)
		}
		log.Printf("小肥牛面板 %s listening %s", version, *listen)
		go func() { errs <- (&http.Server{Handler: handler}).Serve(ln) }()
	} else {
		log.Printf("TCP 监听已关闭（仅 unix socket；需调试请设 APP_TCP=1）")
	}
	log.Fatal(<-errs)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// envTrue 只在显式写 1/true/yes/on 时为真（默认关），用于 opt-in 开关。
func envTrue(k string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(k))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func registerAPI(mux *http.ServeMux) {
	h := func(path string, fn func(http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("panic %s: %v", path, rec)
					writeJSON(w, 500, map[string]any{"ok": false, "error": fmt.Sprint(rec)})
				}
			}()
			// 系统级/特权接口：以应用用户运行时直接给可读的拒绝原因，
			// 不让前端收到 permission denied 或一个空对象
			if deny, capKey, why := permCheck(path); deny {
				writeJSON(w, 403, map[string]any{"ok": false, "error": why, "cap": capKey})
				return
			}
			fn(w, r)
		})
	}

	h("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "app": "xiaofeiniu", "version": version, "build": buildNum, "time": time.Now().Unix()})
	})
	h("/api/perm", apiPerm)
	h("/api/overview", apiOverview)
	h("/api/screen", apiScreen)
	h("/api/checkup", apiCheckup)
	h("/api/checkup/run", apiCheckupRun)
	h("/api/hardware", apiHardware)
	h("/api/hardware/live", apiHwLive)
	h("/api/hardware/trend", apiHwTrend)
	h("/api/hardware/power", apiPower)
	h("/api/hardware/power/price", apiPowerPrice)
	h("/api/hardware/stress/status", apiStressStatus)
	h("/api/hardware/stress/start", apiStressStart)
	h("/api/hardware/stress/stop", apiStressStop)
	h("/api/hardware/stress/pause", apiStressPause)
	h("/api/hardware/stress/history", apiStressHistory)
	h("/api/hardware/usb", apiHwUSB)
	h("/api/hardware/usb/verify", apiHwUSBVerify)
	h("/api/hardware/usb/verify/status", apiHwUSBVerifyStatus)
	h("/api/hardware/usb/verify/stop", apiHwUSBVerifyStop)
	h("/api/hardware/klog", apiHwKlog)
	h("/api/hardware/journal", apiHwJournal)
	h("/api/disk", apiDisk)
	h("/api/st", apiStorage)
	h("/api/st/smart", apiStorageSmart)
	h("/api/st/scan", apiStScan)
	h("/api/st/speed", apiStSpeed)
	h("/api/st/scrub", apiStScrub)
	h("/api/st/snap/delete", apiStSnapDelete)
	h("/api/st/selftest", apiStSelfTest)
	h("/api/docker", apiDocker)
	h("/api/docker/action", apiDockerAction)

	// Docker 管理页（七页签）
	h("/api/docker/overview", apiDkOverview)
	h("/api/docker/containers", apiDkContainers)
	h("/api/docker/container", apiDkContainer)
	h("/api/docker/container/logs", apiDkContainerLogs)
	h("/api/docker/container/action", apiDkContainerAction)
	h("/api/docker/container/create", apiDkContainerCreate)
	h("/api/docker/container/auto", apiDkAutoCtr)
	h("/api/docker/images", apiDkImages)
	h("/api/docker/images/action", apiDkImageAction)
	h("/api/docker/images/pull", apiDkPull)
	h("/api/docker/jobs", apiDkJobs)
	h("/api/docker/networks", apiDkNetworks)
	h("/api/docker/projects", apiDkProjects)
	h("/api/docker/project/file", apiDkProjectFile)
	h("/api/docker/project/action", apiDkProjectAction)
	h("/api/docker/project/create", apiDkProjectCreate)
	h("/api/docker/ops", apiDkOps)
	h("/api/docker/ops/clear", apiDkOpsClear)
	h("/api/docker/settings", apiDkSettings)
	h("/api/docker/settings/save", apiDkSettingsSave)
	h("/api/docker/mirrors", apiDkMirrors)
	h("/api/docker/mirrors/save", apiDkMirrorsSave)
	h("/api/docker/mirrors/test", apiDkMirrorsTest)
	h("/api/docker/mirrors/sync", apiDkMirrorsSync)
	h("/api/docker/updates/check", apiDkUpdatesCheck)
	h("/api/docker/dirlist", apiDkDirList)

	// 快捷桌面（飞牛桌面图标）
	h("/api/docker/desktop", apiQdDesk)
	h("/api/docker/desktop/toggle", apiQdToggle)
	h("/api/docker/desktop/place", apiQdPlace)
	h("/api/docker/desktop/ports", apiQdPorts)
	h("/api/docker/desktop/icon", apiQdIcon)
	h("/api/docker/desktop/icon/auto", apiQdIconAuto)
	h("/api/docker/desktop/icon/path", apiQdIconPath)
	h("/api/docker/desktop/icon/data", apiQdIconData)
	h("/api/docker/desktop/dirlist", apiQdDirList)
	h("/api/docker/icon", apiQdCtrIcon)
	h("/api/docker/desktop/view", apiQdView)
	h("/api/services", apiServices)
	h("/api/services/act", apiSvcAct)
	h("/api/network", apiNetwork)
	h("/api/net/conns", apiNetConns)
	h("/api/net/hist", apiNetHist)
	h("/api/net/threats", apiNetThreats)
	h("/api/net/bans", apiNetBans)
	h("/api/net/dispose", apiNetDispose)
	h("/api/net/threats/clear", apiNetThreatClear)
	h("/api/netdiag", apiNetdiag)
	h("/api/nd/reach", apiNDReach)
	h("/api/nd/reach/fix", apiNDReachFix)
	h("/api/nd/speed", apiNDSpeed)
	h("/api/nd/speed/start", apiNDSpeedStart)
	h("/api/nd/speed/stop", apiNDSpeedStop)
	h("/api/nd/speed/set", apiNDSpeedSet)
	h("/api/nd/traffic", apiNDTraffic)
	h("/api/nd/traffic/ctl", apiNDTrafficCtl)
	h("/api/nd/trace", apiNDTrace)
	h("/api/nd/lan", apiNDLan)
	h("/api/nd/tool", apiNDTool)
	h("/api/nd/capture", apiNDCapture)
	h("/api/nd/capture/start", apiNDCaptureStart)
	h("/api/nd/capture/stop", apiNDCaptureStop)
	h("/api/nd/capture/del", apiNDCaptureDel)
	h("/api/nd/capture/dl", apiNDCaptureDownload)
	h("/api/security", apiSecurity)
	h("/api/sec/overview", apiSecOverview)
	h("/api/sec/ignore", apiSecIgnore)
	h("/api/sec/scan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			apiSecScanRun(w, r)
			return
		}
		apiSecScanGet(w, r)
	})
	h("/api/sec/quarantine", apiSecQuarantine)
	h("/api/sec/realtime", apiSecRealtime)
	h("/api/sec/timeline", apiSecTimeline)
	h("/api/cleanup/scan", apiCleanScan)
	h("/api/cleanup/run", apiCleanRun)
	h("/api/cleanup/scope", apiCleanScope)
	h("/api/cleanup/history", apiCleanHistory)
	h("/api/space/overview", apiSpOverview)
	h("/api/space/summary", apiSpSummary)
	h("/api/space/scan", apiSpScan)
	h("/api/space/trash", apiSpTrash)
	h("/api/space/trash/restore", apiSpTrashRestore)
	h("/api/space/trash/purge", apiSpTrashPurge)
	h("/api/space/maint", apiSpMaint)
	h("/api/apps", apiApps)
	h("/api/appicon", apiAppIcon)

	// 应用商店（多软件源：默认 fnOS Apps，可增删改）
	h("/api/appstore/list", apiStList)
	h("/api/update/check", apiUpdateCheck)
	h("/api/appstore/installed", apiStInstalled)
	h("/api/appstore/config", apiStConfig)
	h("/api/appstore/install", apiStInstall)
	h("/api/appstore/upgrade", apiStUpgrade)
	h("/api/appstore/uninstall", apiStUninstall)
	h("/api/appstore/task", apiStTask)
	h("/api/appstore/icon", apiStIcon)
	h("/api/notify", apiNotify)
	h("/api/notify/read", apiNotifyRead)
	h("/api/notify/process", apiNotifyProcess)
	h("/api/notify/clear", apiNotifyClear)
	h("/api/settings", apiSettings)
	h("/api/settings/save", apiSettingsSave)
	// 软件设置（照牛管家四页签：通用 / 通知 / AI 助手 / 网络）
	h("/api/settings2", apiSettings2)
	h("/api/notify/channels", apiChList)
	h("/api/notify/channels/save", apiChSave)
	h("/api/notify/channels/delete", apiChDelete)
	h("/api/notify/channels/toggle", apiChToggle)
	h("/api/notify/channels/test", apiChTest)
	h("/api/notify/brief", apiNotifyBrief)
	h("/api/ai", apiAiGet)
	h("/api/ai/save", apiAiSave)
	h("/api/ai/test", apiAiTest)
	h("/api/ai/models", apiAiModels)
	h("/api/ai/ask", apiAiAsk)
	h("/api/proxy/test", apiProxyTest)
	h("/api/screen/state", apiScreenState)
	h("/api/screen/auth", apiScreenAuth)
	h("/api/diag/export", apiDiagExport)
	h("/api/migrate/export", apiMigrateExport)
	h("/api/migrate/import", apiMigrateImport)
	h("/api/remote", apiRemote)
	h("/api/remote/overview", apiRemoteOverview)
	h("/api/remote/tunnels", apiRemoteTunnels)
	h("/api/remote/cert/export", apiRemoteCertExport)
	h("/api/remote/ip/refresh", apiRemoteIPRefresh)
	h("/api/ssh/hosts", apiSshHosts)
	h("/api/ssh/host/save", apiSshHostSave)
	h("/api/ssh/host/delete", apiSshHostDelete)
	h("/api/ssh/test", apiSshTest)
	h("/api/ssh/ticket", apiSshTicket)
	h("/api/about", apiAbout)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
}

func ok(w http.ResponseWriter, v any) {
	writeJSON(w, 200, map[string]any{"ok": true, "data": v})
}

func dataPath(name string) string { return filepath.Join(dataDir, name) }

// startupCheckup 启动后先跑一次体检，首页健康度不是空的；之后每 30 分钟刷新
func startupCheckup() {
	go func() {
		time.Sleep(2 * time.Second)
		for {
			res := checkupResult()
			checkMu.Lock()
			lastCheck = &res
			checkMu.Unlock()
			persistCheck(&res)
			time.Sleep(30 * time.Minute)
		}
	}()
}
