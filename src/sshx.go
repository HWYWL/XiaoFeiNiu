package main

// SSH 主机簿与连接层。
//
// 只用 x/crypto/ssh（纯 Go，CGO 关闭也能交叉编译），不引入外部封装：
// 拨号、认证、PTY 全在这里，终端会话在 term.go。
//
// 主机簿只存地址、端口、用户名、认证方式与私钥路径：data/ssh_hosts.json（0600）。
// 密码与私钥口令不保存（应用商店审核要求移除「记住密码」）——每次连接时由前端现输，
// 经一次性 ticket 交给后端，只在这一次连接里存活，不写盘、不写日志。
// 旧版本文件里如果还留着 password / passphrase，loadSshHosts 读的时候会抹掉并写回。

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// sshCred 只在一次连接（或一次试连）里用，不进 SshHost，所以永远不会被序列化落盘。
type sshCred struct {
	Password   string
	Passphrase string
}

var (
	errNeedPassword   = errors.New("这台主机用密码认证：面板不保存密码，请在连接时输入")
	errNeedPassphrase = errors.New("私钥有口令，请填写口令")
)

type SshHost struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	Auth      string `json:"auth"`           // password | key
	Kind      string `json:"kind,omitempty"` // 仅用于读旧文件时识别并清理已移除的本地主机
	KeyPath   string `json:"key_path,omitempty"`
	Group     string `json:"group,omitempty"`
	HostKeyFP string `json:"host_key_fp,omitempty"` // 首次连接记下的指纹
	LastUsed  int64  `json:"last_used,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

// 列表回给前端的形状：纯配置，没有任何凭据字段
type SshHostView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	Auth      string `json:"auth"`
	Kind      string `json:"kind,omitempty"`
	KeyPath   string `json:"key_path,omitempty"`
	Group     string `json:"group,omitempty"`
	HostKeyFP string `json:"host_key_fp,omitempty"`
	LastUsed  int64  `json:"last_used,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

func (h SshHost) view() SshHostView {
	return SshHostView{
		ID: h.ID, Name: h.Name, Host: h.Host, Port: h.Port, User: h.User,
		Auth: h.Auth, Kind: h.Kind, KeyPath: h.KeyPath, Group: h.Group,
		HostKeyFP: h.HostKeyFP, LastUsed: h.LastUsed, CreatedAt: h.CreatedAt,
	}
}

// 旧格式：曾把明文密码与私钥口令存在 ssh_hosts.json 里（1.12.14 及更早）
type sshHostLegacy struct {
	SshHost
	Password   string `json:"password,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

var (
	sshMu    sync.RWMutex
	sshHosts []SshHost
)

func loadSshHosts() {
	b, err := os.ReadFile(dataPath("ssh_hosts.json"))
	sshMu.Lock()
	defer sshMu.Unlock()
	sshHosts = nil
	dirty := false
	if err == nil {
		var legacy []sshHostLegacy
		if json.Unmarshal(b, &legacy) == nil {
			for _, lh := range legacy {
				// 1.12.1 及更早版本内置过一台「本机」主机，已移除
				if lh.Kind == "local" || lh.ID == "local" {
					dirty = true
					continue
				}
				// 1.12.15 起不再保存密码/口令：旧文件里还带着就抹掉并写回，
				// 不让明文继续躺在磁盘上
				if lh.Password != "" || lh.Passphrase != "" {
					dirty = true
				}
				sshHosts = append(sshHosts, lh.SshHost)
			}
		}
	}
	if dirty {
		_ = saveSshHostsLocked()
	}
}

func saveSshHostsLocked() error {
	b, _ := json.MarshalIndent(sshHosts, "", "  ")
	return os.WriteFile(dataPath("ssh_hosts.json"), b, 0o600)
}

func sshHostList() []SshHost {
	sshMu.RLock()
	defer sshMu.RUnlock()
	out := make([]SshHost, 0, len(sshHosts))
	out = append(out, sshHosts...)
	return out
}

func sshHostByID(id string) (SshHost, bool) {
	sshMu.RLock()
	defer sshMu.RUnlock()
	for _, h := range sshHosts {
		if h.ID == id {
			return h, true
		}
	}
	return SshHost{}, false
}

func sshNewID(h SshHost) string {
	sum := sha1.Sum([]byte(h.User + "@" + h.Host + ":" + strconv.Itoa(h.Port) + ":" + strconv.FormatInt(time.Now().UnixNano(), 10)))
	return hex.EncodeToString(sum[:6])
}

// 主机簿读写：只落地址/账号/认证方式/私钥路径，密码与口令不接收也不保存
func sshHostUpsert(in SshHost) (SshHost, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Host = strings.TrimSpace(in.Host)
	in.User = strings.TrimSpace(in.User)
	in.KeyPath = strings.TrimSpace(in.KeyPath)
	in.Group = strings.TrimSpace(in.Group)
	if in.Host == "" {
		return in, errors.New("主机地址不能为空")
	}
	if in.User == "" {
		return in, errors.New("用户名不能为空")
	}
	if in.Port == 0 {
		in.Port = 22
	}
	if in.Port < 1 || in.Port > 65535 {
		return in, errors.New("端口应在 1-65535 之间")
	}
	if in.Auth != "key" {
		in.Auth = "password"
	}
	if in.Auth == "key" && in.KeyPath == "" {
		return in, errors.New("选了密钥认证就要填私钥路径")
	}
	if in.Name == "" {
		in.Name = in.User + "@" + in.Host
	}

	sshMu.Lock()
	defer sshMu.Unlock()
	if in.ID == "" {
		in.ID = sshNewID(in)
		in.CreatedAt = time.Now().Unix()
		sshHosts = append(sshHosts, in)
	} else {
		found := false
		for i := range sshHosts {
			if sshHosts[i].ID != in.ID {
				continue
			}
			found = true
			old := sshHosts[i]
			in.CreatedAt = old.CreatedAt
			in.HostKeyFP = old.HostKeyFP
			sshHosts[i] = in
			break
		}
		if !found {
			return in, errors.New("主机不存在")
		}
	}
	if err := saveSshHostsLocked(); err != nil {
		return in, err
	}
	return in, nil
}

func sshHostDelete(id string) error {
	sshMu.Lock()
	defer sshMu.Unlock()
	for i := range sshHosts {
		if sshHosts[i].ID == id {
			sshHosts = append(sshHosts[:i], sshHosts[i+1:]...)
			return saveSshHostsLocked()
		}
	}
	return errors.New("主机不存在")
}

// 握手阶段只记主机指纹，不记「用过」——认证失败时不该把卡片刷成「刚刚」
func sshHostRememberFP(id string, fp string) {
	if fp == "" {
		return
	}
	sshMu.Lock()
	defer sshMu.Unlock()
	for i := range sshHosts {
		if sshHosts[i].ID == id {
			if sshHosts[i].HostKeyFP != fp {
				sshHosts[i].HostKeyFP = fp
				_ = saveSshHostsLocked()
			}
			return
		}
	}
}

// 连上之后才更新时间戳
func sshHostMarkUsed(id string) {
	sshMu.Lock()
	defer sshMu.Unlock()
	for i := range sshHosts {
		if sshHosts[i].ID == id {
			sshHosts[i].LastUsed = time.Now().Unix()
			_ = saveSshHostsLocked()
			return
		}
	}
}

// sshAuth 把主机配置 + 本次输入的凭据换成认证方法
func sshAuth(h SshHost, cred sshCred) ([]ssh.AuthMethod, error) {
	if h.Auth == "key" {
		p := expandHome(h.KeyPath)
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("读私钥失败：%v", err)
		}
		var signer ssh.Signer
		if cred.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(b, []byte(cred.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(b)
		}
		if err != nil {
			// 不同版本 x/crypto 的措辞不一样：旧的是 "encrypted"，新的是 "passphrase protected"
			low := strings.ToLower(err.Error())
			if strings.Contains(low, "encrypted") || strings.Contains(low, "passphrase") {
				return nil, errNeedPassphrase
			}
			return nil, fmt.Errorf("解析私钥失败：%v", err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	}
	if cred.Password == "" {
		return nil, errNeedPassword
	}
	return []ssh.AuthMethod{ssh.Password(cred.Password), ssh.KeyboardInteractive(
		func(name, instruction string, questions []string, echos []bool) ([]string, error) {
			ans := make([]string, len(questions))
			for i := range ans {
				ans[i] = cred.Password
			}
			return ans, nil
		})}, nil
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// sshDial 建立连接，超时 10 秒（握手 + 认证）。cred 只活在这通连接里。
func sshDial(h SshHost, cred sshCred) (*ssh.Client, error) {
	auths, err := sshAuth(h, cred)
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(h.Host, strconv.Itoa(h.Port))
	cfg := &ssh.ClientConfig{
		User:    h.User,
		Auth:    auths,
		Timeout: 10 * time.Second,
		// 主机指纹首次接受、之后比对：换过机器或中间人会被发现。
		// 终端是给「自己的机器」用的，不搞 known_hosts 文件那一套复杂流程。
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fp := ssh.FingerprintSHA256(key)
			if h.HostKeyFP != "" && h.HostKeyFP != fp {
				return fmt.Errorf("主机指纹变了（原来 %s，现在是 %s），可能换了机器或有中间人；确认无误后删除该主机重新添加", h.HostKeyFP, fp)
			}
			sshHostRememberFP(h.ID, fp)
			return nil
		},
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.Dial("tcp", addr)
	if err != nil {
		return nil, friendSSHError(h, err)
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		return nil, friendSSHError(h, err)
	}
	sshHostMarkUsed(h.ID)
	return ssh.NewClient(c, chans, reqs), nil
}

// friendSSHError 把 x/crypto 的英文报错换成用户能照着做的说法。
// 认证失败是最常见的：服务端允许密码、但账号或密码不对，原文只有
// "ssh: unable to authenticate, attempted methods [none password]"，看不出来该改什么。
func friendSSHError(h SshHost, err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	addr := net.JoinHostPort(h.Host, strconv.Itoa(h.Port))
	switch {
	case strings.Contains(msg, "unable to authenticate"),
		strings.Contains(msg, "no supported methods remain"),
		strings.Contains(msg, "permission denied"):
		method := "密码"
		if h.Auth == "key" {
			method = "私钥"
		}
		return fmt.Errorf("认证被 %s 拒绝了：用户「%s」的%s不对，或者这台机器不允许该用户用%s登录。"+
			"先确认端口没填错（现在是 %d），再重新连接把%s填对",
			addr, h.User, method, method, h.Port, method)
	case strings.Contains(msg, "handshake failed") && strings.Contains(msg, "no common algorithm"):
		return fmt.Errorf("%s 的 SSH 版本太老（或太新），和当前客户端没有共同算法；升级对端的 OpenSSH 再试", addr)
	case errors.Is(err, io.EOF):
		return fmt.Errorf("%s 的 22 端口能通但握手被直接断开，通常是 SSH 服务没开或端口被别的服务占用", addr)
	case strings.Contains(msg, "no route to host"):
		return fmt.Errorf("到 %s 没有路由：检查地址、子网，以及面板所在设备能否访问这个网段", addr)
	case strings.Contains(msg, "connection refused"):
		return fmt.Errorf("%s 拒绝连接：SSH 服务没启动，或者端口填错了（现在是 %d）", addr, h.Port)
	case strings.Contains(msg, "i/o timeout"), strings.Contains(msg, "timeout"):
		return fmt.Errorf("连 %s 超时（10 秒没响应）：地址不通或被防火墙拦了", addr)
	case strings.Contains(msg, "no such host"):
		return fmt.Errorf("解析不了主机名「%s」：换成 IP，或者检查面板所在设备的 DNS", h.Host)
	}
	return err
}

/* ---------------- HTTP ---------------- */

func apiSshHosts(w http.ResponseWriter, r *http.Request) {
	list := sshHostList()
	rest := list
	sort.SliceStable(rest, func(i, j int) bool {
		if rest[i].LastUsed != rest[j].LastUsed {
			return rest[i].LastUsed > rest[j].LastUsed
		}
		return rest[i].Name < rest[j].Name
	})
	views := make([]SshHostView, 0, len(list))
	for _, h := range rest {
		views = append(views, h.view())
	}
	ok(w, map[string]any{"hosts": views, "max_sessions": termMaxSessions})
}

func apiSshHostSave(w http.ResponseWriter, r *http.Request) {
	var in SshHost
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, err)
		return
	}
	h, err := sshHostUpsert(in)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, h.view())
}

/* ---------------- 一次性连接票据 ----------------
   密码不落盘，也不能放进 WebSocket 的 URL（会进访问日志/浏览器历史）。
   前端先 POST /api/ssh/ticket 把密码换来一张 60 秒、只能用一次的随机票，
   再带着票去开 /api/term/ws；票在内存里，用完即删，取票时顺手清过期的。 */

const sshTicketTTL = 60 * time.Second

type sshTicket struct {
	hostID string
	cred   sshCred
	exp    time.Time
}

var (
	sshTicketMu sync.Mutex
	sshTickets  = map[string]sshTicket{}
)

func sshTicketIssue(hostID string, cred sshCred) string {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return ""
	}
	tk := base64.RawURLEncoding.EncodeToString(raw[:])
	now := time.Now()
	sshTicketMu.Lock()
	defer sshTicketMu.Unlock()
	for k, v := range sshTickets {
		if now.After(v.exp) {
			delete(sshTickets, k)
		}
	}
	sshTickets[tk] = sshTicket{hostID: hostID, cred: cred, exp: now.Add(sshTicketTTL)}
	return tk
}

func sshTicketTake(tk string) (sshTicket, bool) {
	if tk == "" {
		return sshTicket{}, false
	}
	sshTicketMu.Lock()
	defer sshTicketMu.Unlock()
	t, found := sshTickets[tk]
	if !found {
		return sshTicket{}, false
	}
	delete(sshTickets, tk) // 一次性：取过就作废，失败重试要重新换票
	if time.Now().After(t.exp) {
		return sshTicket{}, false
	}
	return t, true
}

func apiSshTicket(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID         string `json:"id"`
		Password   string `json:"password"`
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, err)
		return
	}
	h, found := sshHostByID(in.ID)
	if !found {
		fail(w, errors.New("主机不存在"))
		return
	}
	if h.Auth == "key" {
		if h.KeyPath == "" {
			fail(w, errors.New("这台主机没有填私钥路径，先点编辑补上"))
			return
		}
	} else if in.Password == "" {
		fail(w, errors.New("请输入密码（面板不保存密码）"))
		return
	}
	tk := sshTicketIssue(h.ID, sshCred{Password: in.Password, Passphrase: in.Passphrase})
	if tk == "" {
		fail(w, errors.New("生成连接票据失败"))
		return
	}
	ok(w, map[string]any{"ticket": tk, "ttl": int(sshTicketTTL.Seconds())})
}

func apiSshHostDelete(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, err)
		return
	}
	if err := sshHostDelete(in.ID); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"deleted": in.ID})
}

// 试连：不建 PTY，只跑一条 uname 把系统信息带回来，用户能确认账号密码对不对。
// 密码/口令同样只在这次请求里用，不保存。
func apiSshTest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID         string `json:"id"`
		Password   string `json:"password"`
		Passphrase string `json:"passphrase"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, err)
		return
	}
	h, found := sshHostByID(in.ID)
	if !found {
		fail(w, errors.New("主机不存在"))
		return
	}
	t0 := time.Now()
	cli, err := sshDial(h, sshCred{Password: in.Password, Passphrase: in.Passphrase})
	if err != nil {
		fail(w, err)
		return
	}
	defer cli.Close()
	sess, err := cli.NewSession()
	if err != nil {
		fail(w, fmt.Errorf("开会话失败：%v", err))
		return
	}
	defer sess.Close()
	out, _ := sess.Output("uname -srm 2>/dev/null || echo unknown")
	ms := time.Since(t0).Milliseconds()
	fp := h.HostKeyFP
	if now, ok := sshHostByID(h.ID); ok {
		fp = now.HostKeyFP
	}
	ok(w, map[string]any{
		"ms":     ms,
		"banner": strings.TrimSpace(string(out)),
		"fp":     fp,
	})
}
