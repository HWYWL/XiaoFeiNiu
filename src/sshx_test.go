package main

import (
	"crypto/ed25519"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// 应用商店审核要求：不能「记住宿主机终端密码」。
// 这些断言把「磁盘上永远不出现密码/口令」钉死，防止以后谁又把字段加回 SshHost。
func TestSshHostNeverPersistsSecrets(t *testing.T) {
	oldDir := dataDir
	dir := t.TempDir()
	dataDir = dir
	t.Cleanup(func() { dataDir = oldDir })

	// 即便请求体里硬塞了 password / passphrase，解码进 SshHost 也应被忽略
	raw := `{"name":"a","host":"10.0.0.9","port":22,"user":"root","auth":"password","password":"P@ssw0rd!","passphrase":"pp"}`
	var in SshHost
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	h, err := sshHostUpsert(in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "ssh_hosts.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"P@ssw0rd!", `"password":`, `"passphrase":`, "pp"} {
		if strings.Contains(string(b), bad) {
			t.Fatalf("ssh_hosts.json 不应出现 %q：%s", bad, b)
		}
	}
	if h.view().Auth != "password" {
		t.Fatalf("配置字段仍应正常保存：%+v", h.view())
	}
	// 前端列表形状也不该带凭据字段
	vb, _ := json.Marshal(h.view())
	for _, bad := range []string{`"password":`, `"passphrase":`, "has_secret"} {
		if strings.Contains(string(vb), bad) {
			t.Fatalf("列表响应不应出现 %q：%s", bad, vb)
		}
	}
}

// 旧版本文件里保存过明文密码/口令：启动加载时应抹掉并写回
func TestSshHostLoadScrubsLegacySecrets(t *testing.T) {
	oldDir := dataDir
	dir := t.TempDir()
	dataDir = dir
	t.Cleanup(func() { dataDir = oldDir })

	legacy := `[{"id":"abc123","name":"老主机","host":"10.0.0.8","port":22,"user":"root","auth":"password","password":"old-secret","passphrase":"old-pass"},
	{"id":"local","name":"本机","host":"127.0.0.1","port":22,"user":"root","auth":"local","kind":"local"}]`
	p := filepath.Join(dir, "ssh_hosts.json")
	if err := os.WriteFile(p, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	loadSshHosts()

	list := sshHostList()
	if len(list) != 1 || list[0].ID != "abc123" {
		t.Fatalf("应只保留普通主机：%+v", list)
	}
	b, _ := os.ReadFile(p)
	if strings.Contains(string(b), "old-secret") || strings.Contains(string(b), "old-pass") {
		t.Fatalf("旧密码/口令应已从磁盘抹掉：%s", b)
	}
	if strings.Contains(string(b), `"local"`) {
		t.Fatalf("已移除的本地主机不应再写回：%s", b)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("文件权限应为 0600，实际 %v", st.Mode().Perm())
	}
}

func TestSshAuthNeedsFreshCredentials(t *testing.T) {
	oldDir := dataDir
	dir := t.TempDir()
	dataDir = dir
	t.Cleanup(func() { dataDir = oldDir })

	h := SshHost{Host: "10.0.0.7", Port: 22, User: "root", Auth: "password"}
	if _, err := sshAuth(h, sshCred{}); err != errNeedPassword {
		t.Fatalf("没输密码应提示当场输入，实际 %v", err)
	}
	if _, err := sshAuth(h, sshCred{Password: "x"}); err != nil {
		t.Fatalf("临时密码应可直接用于认证：%v", err)
	}

	// 生成一把带口令的 ed25519 私钥
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	blk, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte("pp123"))
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "id_test")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(blk), 0o600); err != nil {
		t.Fatal(err)
	}
	kh := SshHost{Host: "10.0.0.7", Port: 22, User: "root", Auth: "key", KeyPath: keyPath}
	if _, err := sshAuth(kh, sshCred{}); err != errNeedPassphrase {
		t.Fatalf("加密私钥没给口令应提示 errNeedPassphrase，实际 %v", err)
	}
	if _, err := sshAuth(kh, sshCred{Passphrase: "pp123"}); err != nil {
		t.Fatalf("临时口令应能解开私钥：%v", err)
	}
}

// 一次性票据：取一次就作废，且绑定主机
func TestSshTicketSingleUse(t *testing.T) {
	tk := sshTicketIssue("host-a", sshCred{Password: "pw"})
	if tk == "" {
		t.Fatal("应能签发票据")
	}
	got, ok := sshTicketTake(tk)
	if !ok || got.hostID != "host-a" || got.cred.Password != "pw" {
		t.Fatalf("首次取票应成功：%+v %v", got, ok)
	}
	if _, ok := sshTicketTake(tk); ok {
		t.Fatal("同一张票不能取第二次")
	}
	if _, ok := sshTicketTake("not-a-ticket"); ok {
		t.Fatal("伪造的票不应通过")
	}
}
