package main

import (
	"testing"
	"time"
)

// 非 root 时「官方商店」来源判定根本读不到（su postgres 要密码），
// 必须短路并把自己标成「未判定」；否则前端会拿「不是官方」这个假结论
// 把官方应用排进「可一键更新」，点了必然被权限拦下。
func TestStOfficialNonRoot(t *testing.T) {
	oldRoot, oldData, oldKnown, oldAt := perm.Root, stOffData, stOffKnown, stOffAt
	t.Cleanup(func() {
		perm.Root, stOffData, stOffKnown, stOffAt = oldRoot, oldData, oldKnown, oldAt
	})

	perm.Root = false
	stOffData = nil
	stOffKnown = true
	stOffAt = time.Time{}

	if got := stOfficialApps(); len(got) != 0 {
		t.Fatalf("非 root 下不该返回任何官方来源：%v", got)
	}
	if stOfficialKnown() {
		t.Fatal("非 root 下不该声称来源已判定")
	}
	if stIsOfficial("1panel") {
		t.Fatal("来源未判定时不能把应用说成官方商店装（反之亦然）")
	}
	if stOffData == nil {
		t.Fatal("短路后也要留下空缓存，避免每次调用重复 fork su")
	}
}

// 缓存窗口内不重复查库：第二次调用必须沿用同一份结果（非 root 下就是空表）。
func TestStOfficialCache(t *testing.T) {
	oldRoot, oldData, oldKnown, oldAt := perm.Root, stOffData, stOffKnown, stOffAt
	t.Cleanup(func() {
		perm.Root, stOffData, stOffKnown, stOffAt = oldRoot, oldData, oldKnown, oldAt
	})

	perm.Root = false
	stOffData = map[string]bool{"keep": true}
	stOffKnown = false
	stOffAt = time.Now()

	got := stOfficialApps()
	if !got["keep"] {
		t.Fatalf("缓存窗口内应直接返回缓存内容：%v", got)
	}
	if stOfficialKnown() {
		t.Fatal("known 标记要跟着缓存一起返回")
	}
}
