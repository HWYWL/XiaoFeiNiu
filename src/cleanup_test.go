package main

/* 清理逻辑的回归测试：重点是「破坏性路径的安全判定」。
 *
 * 被测对象（见 cleanup.go）：
 *   clCheckArg(kind, arg)   所有清理动作的唯一入口校验，clRun 第一行就调它
 *   clSafePathRe            允许清理的路径白名单：/var/  /tmp(/|$)  /volN/  /run/
 *   clVolNameRe / clIDRe    docker 卷名、镜像/容器 ID 的字符白名单
 *
 * 设计约束：测试不依赖 root、docker、真实 NAS，只用 t.TempDir()。
 * 若判定逻辑被改动，这里应该先红。
 */

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// 拒绝清理时会记一条 log（生产环境靠它排查「为什么点了没反应」）；
// 测试里故意制造大量拒绝，这些行不需要刷到测试输出上。
func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// 只验证「拒绝时确实记了日志」，捕获一下 writer
func TestClCheckArgLogsRejection(t *testing.T) {
	var buf bytes.Buffer
	oldOut, oldFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(oldOut)
		log.SetFlags(oldFlags)
	})

	if err := clCheckArg("residue", "/var/"); err == nil {
		t.Fatal("/var/ 应被拒")
	}
	got := buf.String()
	if !strings.Contains(got, "[clean]") {
		t.Errorf("拒绝时没记日志：%q", got)
	}
	if !strings.Contains(got, "residue") || !strings.Contains(got, "/var") {
		t.Errorf("日志没带上 kind/arg，排查时定位不到：%q", got)
	}

	// 放行的时候不该记拒绝日志
	buf.Reset()
	if err := clCheckArg("varlogs", "/var/log"); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("放行时不应记拒绝日志：%q", buf.String())
	}
}

/* ---------------- 路径白名单：该清的认得出 ---------------- */

func TestClCheckArgAllowsCleanablePaths(t *testing.T) {
	hex12 := strings.Repeat("a", 12)
	hex64 := strings.Repeat("b", 64)
	cases := []struct{ kind, arg string }{
		// 系统垃圾（tmpfiles 只认 /tmp：它只清 /tmp 下 7 天以上的文件，arg 不参与删除路径）
		{"tmpfiles", "/tmp"},
		{"varlogs", "/var/log"},
		{"varlogs", "/var/log/nginx"},
		{"varlogs", "/var/log/journal/abc123"},
		{"aptcache", "/var/cache/apt/archives"},
		{"coredump", "/var/lib/systemd/coredump"},
		// docker 日志真实位置：/<docker root>/containers/<id>/<id>-json.log
		{"dockerlogs", "/var/lib/docker/containers/abc123/abc123-json.log"},
		{"dockerlogs", "/run/docker/containers/abc123/abc123-json.log"},
		// 飞牛数据卷：具体的东西都在 /volN/<用户或分类>/ 之下
		{"recycle", "/vol1/#recycle"},
		{"recycle", "/vol1/1000/.@#local/trash"},
		{"mediacache", "/vol1/thumb"},
		{"mediacache", "/vol12/mediasrv.transcode"},
		{"fpk", "/tmp/xiaofeiniu-1.0.0.fpk"},
		{"fpk", "/vol1/@appcenter-downloads/x.fpk"},
		{"residue", "/vol1/@appdata/com.yi.xiaofeiniu/data/cache/xxx"},
		{"residue", "/vol1/@appdata/some-app"},
		{"residue", "/vol1/1000/@appdata/some-app"},
		{"residue", "/var/lib/systemd/coredump/old"},
		// 不需要路径的能力型 kind
		{"journal", "journal"},
		{"dangling", "dangling"},
		{"buildcache", "buildcache"},
		// docker 对象：卷名 / 镜像 ID / 容器 ID / dpkg 包名
		{"volumes", "myvol"},
		{"volumes", "My.Vol_1-2"},
		{"images", "sha256:" + hex64},
		{"images", hex12},
		{"images", hex64},
		{"stopped", hex12},
		{"stopped", hex64},
		{"residue", "dpkg:nginx-common"},
		{"residue", "dpkg:0ad"},
	}
	for _, c := range cases {
		if err := clCheckArg(c.kind, c.arg); err != nil {
			t.Errorf("clCheckArg(%q, %q) 应放行，却拒绝：%v", c.kind, c.arg, err)
		}
	}
}

/* ---------------- 路径白名单：破坏性路径必须被拒 ---------------- */

func TestClCheckArgRejectsDangerousPaths(t *testing.T) {
	cases := []struct {
		kind, arg string
		wantIn    string // 错误信息里应出现的关键字（"" = 任何错误即可）
	}{
		// 空参数
		{"tmpfiles", "", "缺少参数"},
		{"coredump", "", "缺少参数"},
		{"residue", "", "缺少参数"},
		// 根与系统目录
		{"tmpfiles", "/", "路径不允许清理"},
		{"residue", "/usr", "路径不允许清理"},
		{"residue", "/usr/bin", "路径不允许清理"},
		{"residue", "/etc", "路径不允许清理"},
		{"residue", "/etc/passwd", "路径不允许清理"},
		{"recycle", "/home/yi", "路径不允许清理"},
		{"recycle", "/root", "路径不允许清理"},
		{"recycle", "/proc/self", "路径不允许清理"},
		{"recycle", "/boot", "路径不允许清理"},
		{"recycle", "/var2/x", "路径不允许清理"},
		{"recycle", "/tmpfoo", "路径不允许清理"},
		// 卷根目录本身（少了结尾的 /）
		{"recycle", "/vol1", ""},
		{"recycle", "/vol", ""},
		{"recycle", "/volx/1", ""},
		// 结尾斜杠绕不过 Clean：系统目录 / 卷根 Clean 之后照样被拒
		{"residue", "/var/", ""},
		{"residue", "/tmp/", ""},
		{"residue", "/vol1/", ""},
		{"residue", "/run/", ""},
		{"recycle", "//var//", ""},
		{"recycle", "/var/./", ""},
		// 保护名单：系统目录本身
		{"recycle", "/var", ""},
		{"recycle", "/tmp", ""},
		{"recycle", "/run", ""},
		{"coredump", "/var/lib", ""},
		{"varlogs", "/var/cache", ""},
		{"residue", "/usr/trim", ""},
		{"residue", "/vol1/@appdata", ""},
		{"residue", "/vol1/@appdata/", ""},
		{"fpk", "/vol1/@appcenter-downloads", ""},
		{"recycle", "/vol12", ""},
		// 层数不够：residue 至少要 /a/b/c
		{"residue", "/tmp/build", ""},
		{"residue", "/vol1/1000", ""},
		// tmpfiles 只接受 /tmp（arg 不参与删除路径，别的一律拒）
		{"tmpfiles", "/tmp/build-cache", ""},
		{"tmpfiles", "/var/log", ""},
		// .. 穿越：无论前面多像白名单都要拒
		{"recycle", "/tmp/..", ""},
		{"recycle", "/tmp/../etc", ""},
		{"recycle", "/tmp/../../etc/passwd", ""},
		{"recycle", "/vol1/..", ""},
		{"recycle", "/vol1/../../etc/shadow", ""},
		{"coredump", "/var/lib/systemd/coredump/../../../etc", ""},
		{"tmpfiles", "/tmp/../root", ""},
		{"residue", "/var/../../usr", ""},
		{"residue", "..", ""},
		{"recycle", "..\\..\\etc", ""},
		// 相对路径 / 通配 / 变量展开
		{"recycle", "~/x", ""},
		{"recycle", "./x", ""},
		{"recycle", "etc/passwd", ""},
		{"recycle", "*", ""},
		// docker 卷名白名单
		{"volumes", "../../etc", ""},
		{"volumes", "-rf", ""},
		{"volumes", "a b", ""},
		{"volumes", "x;rm -rf /", ""},
		{"volumes", "/vol1", ""},
		{"volumes", ".hidden", ""},
		// 镜像 / 容器 ID 只认 hex 与 sha256: 前缀
		{"images", "nginx:latest", ""},
		{"images", "abc", ""},
		{"stopped", "abc", ""},
		{"stopped", "/tmp/x", ""},
		{"stopped", "ABC123456789", ""},
		// dockerlogs 也走路径白名单
		{"dockerlogs", "/etc/passwd", ""},
		{"dockerlogs", "/tmp/../etc/passwd", ""},
		// dpkg 包名白名单
		{"residue", "dpkg:../../etc", ""},
		{"residue", "dpkg:a b", ""},
		{"residue", "dpkg:", ""},
	}
	for _, c := range cases {
		err := clCheckArg(c.kind, c.arg)
		if err == nil {
			t.Errorf("clCheckArg(%q, %q) 必须拒绝，却放行了", c.kind, c.arg)
			continue
		}
		if c.wantIn != "" && !strings.Contains(err.Error(), c.wantIn) {
			t.Errorf("clCheckArg(%q, %q) 错误文案应含 %q，实际：%v", c.kind, c.arg, c.wantIn, err)
		}
	}
}

/* 能力型 kind（journal/dangling/buildcache）不吃路径参数，任何非空串都放行；
 * 这是有意的（它们不碰文件系统），用测试把契约钉住，防止有人顺手加个路径校验把功能弄坏。 */
func TestClCheckArgCapabilityKindsIgnoreArg(t *testing.T) {
	for _, kind := range []string{"journal", "dangling", "buildcache"} {
		for _, arg := range []string{"journal", "whatever", "1"} {
			if err := clCheckArg(kind, arg); err != nil {
				t.Errorf("clCheckArg(%q, %q) 应放行：%v", kind, arg, err)
			}
		}
	}
}

/* 曾经放行、现在必须拒的 4 类（回归报告 Q1 / Q3）：
 *   "/var/" 结尾斜杠绕白名单、residue 直接 os.RemoveAll 能删掉 /var 本身；
 *   images 只校验 "sha256:" 前缀，后面接什么都行。
 * 这些是硬断言：再放行一次就是删系统目录 / 喂垃圾参数给 docker rmi。 */
func TestClCheckArgProtectedAndImageStrictness(t *testing.T) {
	type bad struct{ kind, arg string }
	badCases := []bad{
		// 保护名单 / 结尾斜杠（Clean 之后等于系统目录或卷根）
		{"residue", "/var/"},
		{"residue", "/var"},
		{"residue", "/tmp/"},
		{"residue", "/tmp"},
		{"residue", "/vol1/"},
		{"residue", "/vol1"},
		{"residue", "/run/"},
		{"residue", "/run"},
		{"recycle", "/usr/"},
		{"recycle", "/etc/"},
		{"recycle", "/"},
		{"residue", "/vol1/@appdata"},
		{"residue", "/vol1/@appdata/"},
		{"residue", "/vol2/@appcenter-downloads"},
		// .. 穿越
		{"residue", "/a/../.."},
		{"residue", "/vol1/@appdata/../.."},
		{"recycle", "/tmp/../../etc"},
		// 镜像 ID：不是 sha256:<64 位小写 hex> 一律拒
		{"images", "sha256:abc; rm -rf /"},
		{"images", "sha256:not-hex-at-all"},
		{"images", "sha256:" + strings.Repeat("A", 64)},       // 大写
		{"images", "sha256:" + strings.Repeat("a", 63)},       // 长度不足
		{"images", "sha256:" + strings.Repeat("a", 65)},       // 超长
		{"images", "sha256:" + strings.Repeat("a", 63) + " "}, // 尾部空格
		{"images", "sha256:" + strings.Repeat("a", 63) + "g"}, // 非 hex 字符
		{"images", "SHA256:" + strings.Repeat("a", 64)},       // 前缀大小写
		{"images", "sha256:"},                                 // 只有前缀
		{"images", "sha256:" + strings.Repeat("a", 12)},       // 短 ID 不能带 sha256: 前缀
	}
	for _, c := range badCases {
		if err := clCheckArg(c.kind, c.arg); err == nil {
			t.Errorf("clCheckArg(%q, %q) 必须拒绝，却放行了", c.kind, c.arg)
		}
	}

	goodCases := []bad{
		// 系统目录之下仍然可清
		{"varlogs", "/var/log"},
		{"varlogs", "/var/log/journal/xyz"},
		{"aptcache", "/var/cache/apt/archives"},
		{"coredump", "/var/lib/systemd/coredump"},
		{"residue", "/var/lib/systemd/coredump/old"},
		{"tmpfiles", "/tmp"},
		// 数据卷之下仍然可清（含残留目录这种 RemoveAll 分支）
		{"residue", "/vol1/@appdata/com.yi.xiaofeiniu/data/cache/xxx"},
		{"residue", "/vol1/@appdata/some-app"},
		{"recycle", "/vol1/#recycle"},
		{"mediacache", "/vol1/thumb"},
		{"fpk", "/vol1/@appcenter-downloads/x.fpk"},
		// 合法镜像 ID
		{"images", "sha256:" + strings.Repeat("0", 64)},
		{"images", "sha256:" + strings.Repeat("f", 64)},
	}
	for _, c := range goodCases {
		if err := clCheckArg(c.kind, c.arg); err != nil {
			t.Errorf("clCheckArg(%q, %q) 应放行，却拒绝：%v", c.kind, c.arg, err)
		}
	}
}

// clCheckCleanPath 是 clCheckArg 的路径闸门，单独测一遍它的顺序语义
func TestClCheckCleanPath(t *testing.T) {
	// 结尾斜杠被 Clean 掉之后等于保护目录 → 拒（这条顺序不能反）
	if err := clCheckCleanPath("recycle", "/var/"); err == nil {
		t.Error("/var/ 应被拒（Clean 后是 /var）")
	}
	if err := clCheckCleanPath("recycle", "//tmp//"); err == nil {
		t.Error("//tmp// 应被拒（Clean 后是 /tmp）")
	}
	// 相对路径
	if err := clCheckCleanPath("recycle", "vol1/thumb"); err == nil {
		t.Error("相对路径应被拒")
	}
	// 白名单之外的绝对路径
	if err := clCheckCleanPath("recycle", "/home/yi/x"); err == nil {
		t.Error("/home 不在白名单，应被拒")
	}
	// 层数
	if err := clCheckCleanPath("residue", "/vol1/1000"); err == nil {
		t.Error("residue 要求 3 层，/vol1/1000 只有 2 层，应被拒")
	}
	if err := clCheckCleanPath("recycle", "/vol1/1000"); err != nil {
		t.Errorf("recycle 只需 2 层，/vol1/1000 应放行：%v", err)
	}
}

// 第 4 条：扫描根归一化（apiCleanScope 的校验抽成了 clNormRoots 方便测）
func TestClNormRoots(t *testing.T) {
	ok := []struct {
		in   []string
		want []string
	}{
		{nil, []string{}},
		{[]string{"/vol1"}, []string{"/vol1"}},
		{[]string{" /vol1/ "}, []string{"/vol1"}},
		{[]string{"/vol1", "/vol2"}, []string{"/vol1", "/vol2"}},
		{[]string{"/vol12/@appdata"}, []string{"/vol12/@appdata"}},
		{[]string{"", "  "}, []string{}},
	}
	for _, c := range ok {
		got, err := clNormRoots(c.in)
		if err != nil {
			t.Errorf("clNormRoots(%v) 应通过，却报错：%v", c.in, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("clNormRoots(%v) = %v，期望 %v", c.in, got, c.want)
		}
	}

	bad := [][]string{
		{"/vol1/../../etc"},      // .. 穿越
		{"/vol1", "/vol2/../.."}, // 一项非法就整体拒
		{"/etc"},                 // 不在 /vol 下
		{"/tmp"},
		{"/vol1x"}, // 不是 /volN
		{"/volume1"},
		{"/"},
		{"relative/vol1"},
		{"~"},
	}
	for _, in := range bad {
		if _, err := clNormRoots(in); err == nil {
			t.Errorf("clNormRoots(%v) 必须报错，却通过了", in)
		} else if !strings.Contains(err.Error(), in[len(in)-1]) {
			// 错误信息要指出是哪一项（前端会把 error 原样弹给用户）
			t.Logf("clNormRoots(%v) 错误文案没点名具体项：%v", in, err)
		}
	}
}

/* ---------------- 文件系统动作：只在 TempDir 里动 ---------------- */

func TestClRemoveChildrenKeepsDir(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "recycle")
	if err := os.MkdirAll(filepath.Join(keep, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := []string{
		filepath.Join(keep, "a", "b", "f1.txt"),
		filepath.Join(keep, "top.txt"),
	}
	for _, f := range files {
		if err := os.WriteFile(f, []byte("0123456789"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := clRemoveChildren(keep); err != nil {
		t.Fatalf("clRemoveChildren: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("目录本身应保留：%v", err)
	}
	ents, err := os.ReadDir(keep)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 0 {
		t.Fatalf("目录应被清空，仍有 %d 项", len(ents))
	}
}

func TestClRemovePathFileAndDir(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "x.fpk")
	if err := os.WriteFile(file, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := clRemovePath(file); err != nil {
		t.Fatalf("删文件：%v", err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("文件应已删除，stat err = %v", err)
	}
	sub := filepath.Join(dir, "sub", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := clRemovePath(filepath.Join(dir, "sub")); err != nil {
		t.Fatalf("删目录：%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); !os.IsNotExist(err) {
		t.Fatalf("目录应已递归删除，stat err = %v", err)
	}
	// 不存在的路径返回错误，不静默成功
	if err := clRemovePath(filepath.Join(dir, "nope")); err == nil {
		t.Fatal("不存在的路径应返回错误")
	}
}

func TestClPathSizeAndOlderThan(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a.log", "b.log"} {
		if err := os.WriteFile(filepath.Join(dir, n), make([]byte, 100), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	size, n := clPathSize(dir, time.Time{})
	if size != 200 || n != 2 {
		t.Fatalf("clPathSize = (%d, %d)，期望 (200, 2)", size, n)
	}
	// olderThan 是「只算比它更老的」：传一个过去的时间点，刚写的文件都不算
	if s, c := clPathSize(dir, time.Now().Add(-24*time.Hour)); s != 0 || c != 0 {
		t.Fatalf("olderThan 过滤失效：(%d, %d)", s, c)
	}
}

/* ---------------- 纯函数 ---------------- */

func TestParseHumanSize(t *testing.T) {
	cases := map[string]int64{
		"":      0,
		"0":     0,
		"0B":    0,
		"1B":    1,
		"512":   512,
		"999B":  999,
		"1kB":   1000,
		"1KB":   1000,
		"1k":    1000,
		"1.5MB": 1500 * 1000,
		"399MB": 399 * 1000 * 1000,
		"1.2GB": 1200 * 1000 * 1000,
		"2TB":   2 * 1000 * 1000 * 1000 * 1000,
		"1KiB":  1024,
		"1MiB":  1024 * 1024,
		"1GiB":  1024 * 1024 * 1024,
		"1GiB ": 1024 * 1024 * 1024,
		" 2 gb": 2 * 1000 * 1000 * 1000,
		// 小写单字母后缀：docker / du / journalctl 都会这么输出
		"38.2M":   38200 * 1000,
		"1.5G":    1500 * 1000 * 1000,
		"1.5 GiB": 3 * 1024 * 1024 * 1024 / 2,
		"512k":    512 * 1000,
		// journalctl --disk-usage 的整句输出：只取第一个尺寸，其余文字忽略
		"Archived and active journals take up 38.2M in the file system.": 38200 * 1000,
		"Archived and active journals take up 1.2G.":                     1200 * 1000 * 1000,
		// 解析不出来就是 0（调用方都用 0 表示「没有可清的东西」）
		"abc": 0,
		"1XB": 0,
	}
	for in, want := range cases {
		got := parseHumanSize(in)
		// 浮点乘法有 ±1 的舍入误差，容差放宽到 1 字节
		if d := got - want; d > 1 || d < -1 {
			t.Errorf("parseHumanSize(%q) = %d，期望 %d", in, got, want)
		}
	}
}

func TestClItemWithSize(t *testing.T) {
	safe := ClItem{Size: 1536, Risk: "safe"}.withSize()
	if safe.SizeText == "" {
		t.Fatal("SizeText 应被填上")
	}
	if !safe.DefaultChecked {
		t.Fatal("safe 项应默认勾选")
	}
	caution := ClItem{Size: 1, Risk: "caution"}.withSize()
	if caution.DefaultChecked {
		t.Fatal("caution 项不应默认勾选")
	}
	// 负数大小不能变成天文数字
	neg := ClItem{Size: -5, Risk: "safe"}.withSize()
	if neg.SizeText == "" || strings.Contains(neg.SizeText, "18446") {
		t.Fatalf("负数大小应归零，实际 SizeText=%q", neg.SizeText)
	}
}

func TestClScannersCoverKindOrder(t *testing.T) {
	if len(clKindOrder) != len(clScanners) {
		t.Fatalf("clKindOrder(%d) 与 clScanners(%d) 数量不一致", len(clKindOrder), len(clScanners))
	}
	seen := map[string]bool{}
	for _, k := range clKindOrder {
		if clScanners[k] == nil {
			t.Errorf("clKindOrder 里的 %q 没有对应扫描器", k)
		}
		if seen[k] {
			t.Errorf("clKindOrder 里 %q 重复", k)
		}
		seen[k] = true
	}
}

/* 清一条走的是「扫描结果原样带回」：扫描器产出的 arg 必须能原样通过 clCheckArg，
 * 否则用户点「清理」只会收到一句「路径不允许清理」。
 *
 * 这里不真跑扫描器（它们要求 root/docker/真实 /volN，测试里造不出来），而是按各扫描器
 * 代码里实际拼出来的 arg 形状各给一条样本。clKindOrder 里每加一个 kind，这里必须同步加，
 * 否则测试会失败 —— 目的就是逼着新增类别时想清楚它的参数形状。 */
func TestClScanArgPassesGuardForEveryKind(t *testing.T) {
	samples := map[string]string{
		"aptcache":   "/var/cache/apt/archives",
		"tmpfiles":   "/tmp",
		"varlogs":    "/var/log",
		"journal":    "journal",
		"coredump":   "/var/lib/systemd/coredump",
		"dangling":   "dangling",
		"buildcache": "buildcache",
		"images":     "sha256:" + strings.Repeat("c", 64),
		"dockerlogs": "/var/lib/docker/containers/0123456789ab/0123456789ab-json.log",
		"stopped":    strings.Repeat("d", 12),
		"volumes":    "my-volume",
		"recycle":    "/vol1/#recycle",
		"fpk":        "/vol1/@appcenter-downloads/x.fpk",
		"mediacache": "/vol1/thumb",
		"residue":    "/vol1/@appdata/some-app",
	}
	for _, kind := range clKindOrder {
		arg, ok := samples[kind]
		if !ok {
			t.Errorf("clKindOrder 新增了 %q，请在上面补一条它实际产出的 arg 形状", kind)
			continue
		}
		if err := clCheckArg(kind, arg); err != nil {
			t.Errorf("%s 的典型 arg %q 过不了 clCheckArg：%v", kind, arg, err)
		}
	}
	// dpkg 分支（residue 的第二种形状）
	if err := clCheckArg("residue", "dpkg:nginx-common"); err != nil {
		t.Errorf("residue/dpkg 的 arg 过不了 clCheckArg：%v", err)
	}
}

/* clLoadCfg 的容错：损坏的 clean_cfg.json 不能把清理范围搞崩 */
func TestClLoadCfgTolerance(t *testing.T) {
	dir := t.TempDir()
	old := dataDir
	dataDir = dir
	t.Cleanup(func() { dataDir = old })

	cfg := clLoadCfg()
	if !cfg.Auto {
		t.Fatal("默认应是 auto")
	}

	if err := os.WriteFile(dataPath("clean_cfg.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg = clLoadCfg()
	if !cfg.Auto || len(cfg.ScanRoots) != 0 {
		t.Fatalf("损坏配置应回落到 auto，实际 %+v", cfg)
	}

	// 未指定 auto 但 scan_roots 为空：强制回 auto
	b, _ := json.Marshal(ClCfg{Auto: false, ScanRoots: []string{}})
	if err := os.WriteFile(dataPath("clean_cfg.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if cfg = clLoadCfg(); !cfg.Auto {
		t.Fatalf("空 scan_roots 应强制 auto，实际 %+v", cfg)
	}

	// auto 保存时把 scan_roots 清空（否则改回自动还留着老路径）
	if err := clSaveCfg(ClCfg{Auto: true, ScanRoots: []string{"/vol9"}}); err != nil {
		t.Fatal(err)
	}
	if cfg = clLoadCfg(); len(cfg.ScanRoots) != 0 {
		t.Fatalf("auto 时 scan_roots 应被清空，实际 %+v", cfg.ScanRoots)
	}

	// 历史脏数据：老版本写进来的 /vol1/../.. 读出来必须回落 auto，不能当删除目标
	bad, _ := json.Marshal(ClCfg{Auto: false, ScanRoots: []string{"/vol1/../../etc"}})
	if err := os.WriteFile(dataPath("clean_cfg.json"), bad, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg = clLoadCfg()
	if !cfg.Auto || len(cfg.ScanRoots) != 0 {
		t.Fatalf("非法扫描根应回落 auto，实际 %+v", cfg)
	}

	// 合法扫描根要原样保留（不会被误清成 auto）
	good, _ := json.Marshal(ClCfg{Auto: false, ScanRoots: []string{"/vol1", "/vol2/"}})
	if err := os.WriteFile(dataPath("clean_cfg.json"), good, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg = clLoadCfg()
	if cfg.Auto || !reflect.DeepEqual(cfg.ScanRoots, []string{"/vol1", "/vol2"}) {
		t.Fatalf("合法扫描根应归一后保留，实际 auto=%v roots=%v", cfg.Auto, cfg.ScanRoots)
	}
}

/* clExcluded 是保护用户目录的最后一道闸：前缀匹配不能漏 */
func TestClExcluded(t *testing.T) {
	cfg := ClCfg{Exclude: []string{"", "/vol1/photo", "/vol2"}}
	cases := map[string]bool{
		"/vol1/photo":      true,
		"/vol1/photo/2024": true,
		"/vol1/photos":     true, // 前缀匹配（有意放宽：宁可少清）
		"/vol2":            true,
		"/vol1/video":      false,
		"/vol10/photo":     false,
	}
	for p, want := range cases {
		if got := clExcluded(p, cfg); got != want {
			t.Errorf("clExcluded(%q) = %v，期望 %v", p, got, want)
		}
	}
	// 空串排除项不能把所有路径都吃掉
	if clExcluded("/vol1/anything", ClCfg{Exclude: []string{""}}) {
		t.Error("空的排除项不应命中任何路径")
	}
}
