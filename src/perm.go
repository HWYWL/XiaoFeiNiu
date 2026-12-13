package main

/* 运行权限与能力降级
 *
 * 背景：飞牛应用商店要求第三方应用以包用户（run-as: package）运行，不能用 root。
 * 面板里有一批操作本质上是系统级的（SMART、服务启停、防火墙、抓包、磁盘测速、
 * 清理系统目录、应用中心写操作…），以应用用户跑必然失败。这里把这些能力集中
 * 声明、集中拦截，前端按 /api/perm 渲染「为什么不可用 + 去哪儿做」，而不是让
 * 用户点了按钮收到一句 permission denied。
 *
 * 判定只做一次（进程启动时），运行中不会变：
 *   root    进程是不是 root（自己起二进制 / XPanel 的 systemd 安装都是 root）
 *   docker  能不能连上 docker.sock（飞牛上靠 join-groups: docker）
 *   journal 有没有 journalctl 且能读内核日志（飞牛上靠 join-groups: adm）
 *   fnos    是不是飞牛环境（/usr/trim 存在）
 */

import (
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type permSet struct {
	Root    bool   `json:"root"`
	Docker  bool   `json:"docker"`
	Journal bool   `json:"journal"`
	FnOS    bool   `json:"fnos"`
	Data    bool   `json:"data"` // 能不能读存储卷：飞牛要在「应用设置 → 授权目录」里给
	UID     int    `json:"uid"`
	User    string `json:"user"`
}

var perm permSet

// 飞牛应用中心给应用的环境里没有 PATH（实测），少了它 docker / journalctl / smartctl
// 全都会 LookPath 失败，面板会误判成"系统里没装"。这里兜一层，别依赖启动脚本。
func ensurePATH() {
	p := os.Getenv("PATH")
	for _, dir := range []string{"/usr/local/sbin", "/usr/local/bin", "/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
		if !strings.Contains(":"+p+":", ":"+dir+":") {
			p = dir + ":" + p
		}
	}
	_ = os.Setenv("PATH", strings.Trim(p, ":"))
}

func permInit() {
	ensurePATH()
	perm.Root = os.Geteuid() == 0
	perm.UID = os.Geteuid()
	perm.User = os.Getenv("TRIM_USERNAME")
	if perm.User == "" {
		if u := os.Getenv("USER"); u != "" {
			perm.User = u
		} else {
			perm.User = "uid-" + strconv.Itoa(perm.UID)
		}
	}
	perm.Docker = probeDocker()
	perm.Journal = probeJournal()
	perm.FnOS = isFnOS()
	perm.Data = probeData()
}

// 存储卷能不能读：root 下一定能；包用户要看飞牛有没有在「应用设置 → 授权目录」里
// 给出路径（授权后 TRIM_DATA_ACCESSIBLE_PATHS 非空，并且 ACL 生效）。
func probeData() bool {
	if perm.Root {
		return true
	}
	if strings.TrimSpace(os.Getenv("TRIM_DATA_ACCESSIBLE_PATHS")) != "" {
		return true
	}
	if f, err := os.Open("/vol1"); err == nil {
		f.Close()
		return true
	}
	return false
}

// docker.sock 只要连得上就算有权限；连不上多半是没进 docker 组
func probeDocker() bool {
	for _, p := range []string{"/var/run/docker.sock", "/run/docker.sock"} {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		c, err := net.DialTimeout("unix", p, 800*time.Millisecond)
		if err == nil {
			c.Close()
			return true
		}
	}
	return false
}

// 内核日志：非 root 时 dmesg 会被拒，得靠 journalctl（需要 adm / systemd-journal 组）
func probeJournal() bool {
	if _, err := exec.LookPath("journalctl"); err != nil {
		return false
	}
	ctx, cancel := contextWithTimeout(3 * time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "journalctl", "-k", "-n", "1", "--no-pager", "-o", "cat").CombinedOutput()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) != "" || strings.Contains(string(out), "-- No entries --")
}

func isFnOS() bool {
	_, err := os.Stat("/usr/trim/etc")
	return err == nil
}

func apiPerm(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{
		"root":    perm.Root,
		"docker":  perm.Docker,
		"journal": perm.Journal,
		"fnos":    perm.FnOS,
		"data":    perm.Data,
		"uid":     perm.UID,
		"user":    perm.User,
		"note":    permNote(),
	})
}

// 给前端的统一说明，前端不再各写一句
func permNote() string {
	if perm.Root {
		return ""
	}
	return "面板以应用用户 " + perm.User + " 运行（应用商店不允许用 root），系统级操作需要到飞牛系统里完成。"
}

// 需要系统权限才能做的事：写系统状态、读裸设备、改内核/网络配置
// 只列真正会失败的那些，读接口（总览、磁盘容量、服务列表、连接列表、日志…）
// 在应用用户下本来就能跑，不要拦。
//
// 判定标准（2026-12-13 复核，逐条看过实现或真机实测）：
//
//	· 要写 /etc、/var、systemd、应用中心 rpcbroker，或杀别人的进程 → 拦；
//	· 要 SOCK_RAW / 抓包 / SMART 命令 / btrfs scrub → 拦；
//	· 只是读写自己的 JSON、走普通 TCP、ReadAt 块设备（disk 组）→ 不拦。
//
// 曾经误拦、已放回的：带宽测速（http.Client）、路由追跑（traceroute 实测可跑）、
// 流量统计开关（只改内存）、磁盘测速（只 ReadAt，disk 组可读）、回收站移入/恢复/清空
// （写数据卷，靠「授权目录」而不是 root）、清空威胁记录、忽略规则（都是自己的 JSON）。
var rootRoutes = map[string]string{
	"/api/services/act":             "启停系统服务",
	"/api/net/dispose":              "处理异常连接",
	"/api/cleanup/run":              "清理系统目录",
	"/api/nd/reach/fix":             "修复网络配置",
	"/api/nd/capture/start":         "抓包",
	"/api/nd/capture/stop":          "抓包",
	"/api/nd/capture/del":           "抓包",
	"/api/nd/tool":                  "网络工具（ping / traceroute）",
	"/api/st/smart":                 "读取 SMART",
	"/api/st/scrub":                 "RAID 校验",
	"/api/st/selftest":              "硬盘自检",
	"/api/st/snap/delete":           "删除快照",
	"/api/appstore/install":         "安装应用",
	"/api/appstore/upgrade":         "升级应用",
	"/api/appstore/uninstall":       "卸载应用",
	"/api/appstore/config":          "修改应用配置",
	"/api/appstore/task":            "应用中心任务",
	"/api/docker/desktop":           "写飞牛桌面图标",
	"/api/docker/desktop/toggle":    "写飞牛桌面图标",
	"/api/docker/desktop/place":     "写飞牛桌面图标",
	"/api/docker/desktop/ports":     "写飞牛桌面图标",
	"/api/docker/desktop/icon":      "写飞牛桌面图标",
	"/api/docker/desktop/icon/auto": "写飞牛桌面图标",
	"/api/docker/desktop/icon/path": "写飞牛桌面图标",
	"/api/docker/desktop/icon/data": "写飞牛桌面图标",
	"/api/docker/desktop/dirlist":   "写飞牛桌面图标",
	"/api/docker/desktop/view":      "写飞牛桌面图标",
	"/api/docker/icon":              "写飞牛桌面图标",
}

// 需要 docker 权限的操作（飞牛上用 join-groups: docker 授权）
var dockerRoutes = map[string]string{
	"/api/docker/action":           "Docker 操作",
	"/api/docker/container/action": "Docker 容器操作",
	"/api/docker/container/create": "创建容器",
	"/api/docker/container/auto":   "容器自动化",
	"/api/docker/images/action":    "镜像操作",
	"/api/docker/images/pull":      "拉取镜像",
	"/api/docker/project/action":   "Compose 项目操作",
	"/api/docker/project/create":   "创建 Compose 项目",
	"/api/docker/project/file":     "编辑 Compose 文件",
	"/api/docker/ops/clear":        "清理 Docker 数据",
	"/api/docker/settings/save":    "修改 Docker 设置",
	"/api/docker/mirrors/save":     "修改镜像加速",
	"/api/docker/mirrors/sync":     "同步镜像加速",
	"/api/docker/updates/check":    "检查镜像更新",
	"/api/docker/container/logs":   "读取容器日志",
	"/api/docker/ops":              "Docker 运维",
	"/api/docker/settings":         "Docker 设置",
}

// 需要读数据卷的操作：不是 root 的事，是「应用设置 → 授权目录」的事。
// 扫描、隔离、回收站都是普通文件读写（os.Rename / WalkDir），只要有授权就能跑；
// 没授权时不要报「需要系统权限」，那句话会把人指去错误的页面。
var dataRoutes = map[string]string{
	"/api/sec/scan":            "扫描共享目录",
	"/api/sec/quarantine":      "隔离 / 恢复文件",
	"/api/sec/realtime":        "实时防护",
	"/api/space/trash":         "把文件移入回收站",
	"/api/space/trash/restore": "从回收站恢复",
	"/api/space/trash/purge":   "清空回收站",
	// USB 校验是在挂载点里写临时文件再读回来，靠授权目录，不是 root
	"/api/hardware/usb/verify":      "校验 USB 设备",
	"/api/hardware/usb/verify/stop": "校验 USB 设备",
}

// 返回 (是否拒绝, 能力 key, 中文说明)
func permCheck(path string) (bool, string, string) {
	if what, hit := rootRoutes[path]; hit && !perm.Root {
		return true, "root", "「" + what + "」需要系统权限。面板以应用用户 " + perm.User + " 运行，请到飞牛系统的对应页面操作。"
	}
	if what, hit := dataRoutes[path]; hit && !perm.Data {
		return true, "data", "「" + what + "」要读写数据卷，当前应用还没有被授权访问共享目录。请到飞牛「应用设置 → 授权目录」里给本应用加上要处理的目录（只读即可），再回来重试。"
	}
	if what, hit := dockerRoutes[path]; hit {
		if !perm.Docker {
			return true, "docker", "「" + what + "」需要 Docker 权限。当前进程连不上 docker.sock，通常是因为没有加入 docker 用户组。"
		}
	}
	return false, "", ""
}
