package main

// SSH 主机簿与连接层。
//
// 只用 x/crypto/ssh（纯 Go，CGO 关闭也能交叉编译），不引入外部封装：
// 拨号、认证、PTY 全在这里，终端会话在 term.go。
//
// 凭据存放：data/ssh_hosts.json，权限 0600。面板本身以 root 运行，文件只有 root 可读；
// 密码目前是明文保存（和 settings.json 里的代理/AI 密钥同一级别），界面上要告知用户。

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

type SshHost struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	Auth       string `json:"auth"` // password | key
	Password   string `json:"password,omitempty"`
	KeyPath    string `json:"key_path,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
	Group      string `json:"group,omitempty"`
	HostKeyFP  string `json:"host_key_fp,omitempty"` // 首次连接记下的指纹
	LastUsed   int64  `json:"last_used,omitempty"`
	CreatedAt  int64  `json:"created_at,omitempty"`
}

// 列表回给前端的形状：不带任何凭据，只说明「有没有」
type SshHostView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	Auth      string `json:"auth"`
	KeyPath   string `json:"key_path,omitempty"`
	Group     string `json:"group,omitempty"`
	HasSecret bool   `json:"has_secret"`
	HostKeyFP string `json:"host_key_fp,omitempty"`
	LastUsed  int64  `json:"last_used,omitempty"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

func (h SshHost) view() SshHostView {
	has := false
	if h.Auth == "key" {
		has = h.KeyPath != ""
	} else {
		has = h.Password != ""
	}
	return SshHostView{
		ID: h.ID, Name: h.Name, Host: h.Host, Port: h.Port, User: h.User,
		Auth: h.Auth, KeyPath: h.KeyPath, Group: h.Group, HasSecret: has,
		HostKeyFP: h.HostKeyFP, LastUsed: h.LastUsed, CreatedAt: h.CreatedAt,
	}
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
	if err == nil {
		_ = json.Unmarshal(b, &sshHosts)
	}
}

func saveSshHostsLocked() error {
	b, _ := json.MarshalIndent(sshHosts, "", "  ")
	return os.WriteFile(dataPath("ssh_hosts.json"), b, 0o600)
}

func sshHostList() []SshHost {
	sshMu.RLock()
	defer sshMu.RUnlock()
	out := make([]SshHost, len(sshHosts))
	copy(out, sshHosts)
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

// 主机簿读写：密码留空表示「沿用原值」，前端编辑时不回传明文，避免密码在浏览器里兜一圈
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
			// 密码/口令为空 = 不修改
			if in.Auth == "password" && in.Password == "" {
				in.Password = old.Password
			}
			if in.Auth == "key" && in.Passphrase == "" {
				in.Passphrase = old.Passphrase
			}
			if in.Auth != old.Auth && in.Password == "" && in.Passphrase == "" {
				in.Password, in.Passphrase = old.Password, old.Passphrase
			}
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

func sshHostTouched(id string, fp string) {
	sshMu.Lock()
	defer sshMu.Unlock()
	for i := range sshHosts {
		if sshHosts[i].ID == id {
			sshHosts[i].LastUsed = time.Now().Unix()
			if fp != "" {
				sshHosts[i].HostKeyFP = fp
			}
			_ = saveSshHostsLocked()
			return
		}
	}
}

// sshAuth 把主机配置换成认证方法
func sshAuth(h SshHost) ([]ssh.AuthMethod, error) {
	if h.Auth == "key" {
		p := expandHome(h.KeyPath)
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("读私钥失败：%v", err)
		}
		var signer ssh.Signer
		if h.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(b, []byte(h.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(b)
		}
		if err != nil {
			if strings.Contains(err.Error(), "encrypted") {
				return nil, errors.New("私钥有口令，请填写口令")
			}
			return nil, fmt.Errorf("解析私钥失败：%v", err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	}
	if h.Password == "" {
		return nil, errors.New("没有可用的密码")
	}
	return []ssh.AuthMethod{ssh.Password(h.Password), ssh.KeyboardInteractive(
		func(name, instruction string, questions []string, echos []bool) ([]string, error) {
			ans := make([]string, len(questions))
			for i := range ans {
				ans[i] = h.Password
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

// sshDial 建立连接，超时 10 秒（握手 + 认证）
func sshDial(h SshHost) (*ssh.Client, error) {
	auths, err := sshAuth(h)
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
			sshHostTouched(h.ID, fp)
			return nil
		},
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.Dial("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("连不上 %s：%v", addr, err)
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("SSH 握手失败：%v", err)
	}
	return ssh.NewClient(c, chans, reqs), nil
}

/* ---------------- HTTP ---------------- */

func apiSshHosts(w http.ResponseWriter, r *http.Request) {
	list := sshHostList()
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].LastUsed != list[j].LastUsed {
			return list[i].LastUsed > list[j].LastUsed
		}
		return list[i].Name < list[j].Name
	})
	views := make([]SshHostView, 0, len(list))
	for _, h := range list {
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

// 试连：不建 PTY，只跑一条 uname 把系统信息带回来，用户能确认账号密码对不对
func apiSshTest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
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
	cli, err := sshDial(h)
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
