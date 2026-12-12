package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/user"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// socket 访问控制：权限层面（0660 + ACL 只放网关 www-data）与连接层面（SO_PEERCRED 校验对端 uid）。
// 设计前提：任何一步收紧失败都退回 0666 只告警，绝不能让网关连不上应用——UI 打不开比越权更糟。

const sockACLUser = "www-data"

// hardenSockPerm 把 app.sock 收紧到 0660，并把网关用户（www-data）单独加进 ACL。
// 只有确认 ACL 真生效才保留 0660，否则回退 0666。
func hardenSockPerm(path string) {
	defer func() {
		if rec := recover(); rec != nil {
			logSock("WARN 收紧 %s 权限时异常: %v；回退 0666 保证网关可连", path, rec)
			_ = os.Chmod(path, 0o666)
		}
	}()

	// 没有 setfacl/getfacl 就别冒险收 0660：网关会直接连不上
	if !hasCmd("setfacl") || !hasCmd("getfacl") {
		logSock("WARN 系统缺少 setfacl/getfacl，无法只放行 %s；保持 0666（权限未收紧）", sockACLUser)
		_ = os.Chmod(path, 0o666)
		return
	}

	if err := os.Chmod(path, 0o660); err != nil {
		logSock("WARN chmod 0660 %s 失败: %v；回退 0666（socket 仍对所有本机账号可读写）", path, err)
		_ = os.Chmod(path, 0o666)
		return
	}

	out, err := runCmd("setfacl", "-m", "u:"+sockACLUser+":rw", path)
	if err != nil {
		logSock("WARN setfacl u:%s:rw %s 失败: %v %s；回退 0666（网关不受影响，但权限未收紧）",
			sockACLUser, path, err, strings.TrimSpace(out))
		_ = os.Chmod(path, 0o666)
		return
	}

	// setfacl 退出码 0 不代表文件系统真的落了 ACL（无 acl 支持时会静默或部分生效），
	// 必须回读确认，否则 0660 会把网关挡在门外。
	if err := verifySockACL(path); err != nil {
		logSock("WARN setfacl 已执行但 ACL 校验失败(%v)；回退 0666 保证网关可连", err)
		_ = os.Chmod(path, 0o666)
		return
	}

	logSock("socket 0660 + ACL %s：%s", sockACLUser, path)
}

// verifySockACL 用 getfacl 回读，确认存在 www-data 的 rw 条目且 mask 不退化成只读。
func verifySockACL(path string) error {
	out, err := runCmd("getfacl", "-cp", path)
	if err != nil {
		return fmt.Errorf("getfacl: %w %s", err, strings.TrimSpace(out))
	}
	hasUser, hasMaskRW := false, false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "user:"+sockACLUser+":") && strings.Contains(line, "rw") {
			hasUser = true
		}
		if strings.HasPrefix(line, "mask::") && strings.Contains(line, "rw") {
			hasMaskRW = true
		}
	}
	if !hasUser {
		return fmt.Errorf("getfacl 输出里没有 user:%s:rw 条目", sockACLUser)
	}
	if !hasMaskRW {
		return errors.New("getfacl 的 mask 没有 rw，网关会被挡")
	}
	return nil
}

// sockGuardListener 在 Accept 之后按 SO_PEERCRED 校验对端 uid。
// 非允许的 uid 直接 Close（不回任何响应，避免给探测者反馈）。
type sockGuardListener struct {
	net.Listener
	enforce bool
	allowed map[uint32]bool

	mu   sync.Mutex
	seen map[uint32]bool // 每个来源 uid 只记一条日志
}

// newSockGuard 包装 unix listener；身份解析失败或 APP_SOCK_PEER_ENFORCE=0 时只告警不拦截。
func newSockGuard(ln net.Listener) net.Listener {
	enforce := !isOffEnv("APP_SOCK_PEER_ENFORCE")
	allowed, err := sockAllowedUIDs()
	if err != nil {
		logSock("WARN 无法解析 %s 的 uid(%v)；对端校验降级为仅告警", sockACLUser, err)
		enforce = false
	}
	if enforce {
		ids := make([]string, 0, len(allowed))
		for uid := range allowed {
			ids = append(ids, strconv.Itoa(int(uid)))
		}
		sort.Strings(ids)
		logSock("对端校验已启用，放行 uid: %s（0=root，%s=网关）", strings.Join(ids, ","), sockACLUser)
	} else {
		logSock("对端校验未启用（APP_SOCK_PEER_ENFORCE=0 或 uid 解析失败），仅记录")
	}
	return &sockGuardListener{Listener: ln, enforce: enforce, allowed: allowed, seen: map[uint32]bool{}}
}

func (l *sockGuardListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		uc, ok := c.(*net.UnixConn)
		if !ok {
			return c, nil // 理论上不会发生；不认识的类型保持原样
		}
		uid, err := sockPeerUID(uc)
		if err != nil {
			l.noteOnce(0xffffffff, "WARN 读不到对端 uid(%v)；本次放行（无法判定来源）", err)
			return c, nil
		}
		if l.allowed[uid] {
			return c, nil
		}
		if !l.enforce {
			l.noteOnce(uid, "WARN socket 直连来源 uid=%d(%s) 不在允许列表，但校验未启用，本次放行", uid, uidName(uid))
			return c, nil
		}
		l.noteOnce(uid, "拒绝 socket 直连：对端 uid=%d(%s) 不在允许列表（已断开，无响应）", uid, uidName(uid))
		_ = c.Close() // 不发响应，直接断开
	}
}

func (l *sockGuardListener) noteOnce(key uint32, format string, args ...any) {
	l.mu.Lock()
	dup := l.seen[key]
	if !dup && len(l.seen) < 512 {
		l.seen[key] = true
	}
	l.mu.Unlock()
	if dup {
		return
	}
	logSock(format, args...)
}

// sockAllowedUIDs 放行 root 与网关用户 www-data；APP_SOCK_PEER_ALLOW_UID 可额外加 uid（逗号分隔），
// 用于平台以后换代理用户时不至于把 UI 锁死。
func sockAllowedUIDs() (map[uint32]bool, error) {
	allowed := map[uint32]bool{0: true}
	for _, f := range strings.Split(os.Getenv("APP_SOCK_PEER_ALLOW_UID"), ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		n, err := strconv.ParseUint(f, 10, 32)
		if err != nil {
			logSock("WARN APP_SOCK_PEER_ALLOW_UID 里的 %q 不是数字，已忽略", f)
			continue
		}
		allowed[uint32(n)] = true
	}
	u, err := user.Lookup(sockACLUser)
	if err != nil {
		return allowed, fmt.Errorf("user.Lookup(%s): %w", sockACLUser, err)
	}
	n, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return allowed, fmt.Errorf("%s uid %q: %w", sockACLUser, u.Uid, err)
	}
	allowed[uint32(n)] = true
	return allowed, nil
}

func uidName(uid uint32) string {
	if u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10)); err == nil && u.Username != "" {
		return u.Username
	}
	return "未知用户"
}

// sockPeerUID 用 SO_PEERCRED 取对端 uid（linux，amd64/arm64 均可用）。
func sockPeerUID(c *net.UnixConn) (uint32, error) {
	rc, err := c.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *syscall.Ucred
	var sockErr error
	if err := rc.Control(func(fd uintptr) {
		cred, sockErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if sockErr != nil {
		return 0, sockErr
	}
	if cred == nil {
		return 0, errors.New("SO_PEERCRED 未返回凭据")
	}
	return cred.Uid, nil
}

func isOffEnv(k string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(k))) {
	case "0", "false", "no", "off":
		return true
	}
	return false
}

func logSock(format string, args ...any) {
	log.Printf("[sock] "+format, args...)
}
