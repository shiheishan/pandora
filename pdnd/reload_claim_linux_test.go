//go:build linux

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// 12-20 生产：有人在节点机上跑 `pandora-native version`，起了第二个完整的节点进程，它删掉主进程的
// reload.sock 换成自己的，被杀后那台机器再也收不了热升级（助手报「主进程没有 reload.sock」）。
func TestClaimReloadKeepsLiveEntry(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "reload.sock")
	first, releaseFirst, err := claimReload(sock)
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(releaseFirst)
	defer release()

	if l, releaseSecond, err := claimReload(sock); err == nil {
		l.Close()
		releaseSecond()
		t.Fatal("入口有进程占着时，第二个进程不该拿到它")
	}
	// 第一个的入口原样还在：文件没被删，连上去的是第一个监听
	accepted := make(chan error, 1)
	go func() {
		c, err := first.Accept()
		if err == nil {
			c.Close()
		}
		accepted <- err
	}()
	c, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		t.Fatalf("第一个进程的入口应当还连得上：%v", err)
	}
	c.Close()
	if err := <-accepted; err != nil {
		t.Fatalf("连上的不是第一个监听：%v", err)
	}

	// 交接出去或退出后放手，下一个进程（新一代）拿得到；留下的旧文件不挡
	release()
	if _, err := os.Lstat(sock); err != nil {
		t.Fatalf("放手不删文件（助手靠它判断主进程能不能交接）：%v", err)
	}
	next, releaseNext, err := claimReload(sock)
	if err != nil {
		t.Fatalf("上一个放手后应当拿得到：%v", err)
	}
	defer releaseNext()
	next.Close()
}

// 锁文件只由入口所在目录的属主建。12-20 审查：root 在 umask 077 下先建出 0600 root 属主的锁文件，
// 之后 pandora 的主进程打不开它，只能不带锁开入口，这层保护在那台机器上就静默没了。
// 这里反过来测同一条规则：/tmp 归 root，测试用户不是属主，不该在里面建锁文件。
func TestClaimReloadLockOnlyByDirOwner(t *testing.T) {
	dir := os.TempDir()
	var st unix.Stat_t
	if err := unix.Stat(dir, &st); err != nil {
		t.Fatal(err)
	}
	if int(st.Uid) == os.Geteuid() {
		t.Skip("临时目录归当前用户，测不到「不是属主」")
	}
	sock := filepath.Join(dir, fmt.Sprintf("pdnd-claim-%d.sock", os.Getpid()))
	t.Cleanup(func() {
		os.Remove(sock)
		os.Remove(sock + ".lock")
	})
	l, release, err := claimReload(sock)
	if err != nil {
		t.Fatalf("不是属主也照旧开入口：%v", err)
	}
	defer release()
	l.Close()
	if _, err := os.Lstat(sock + ".lock"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("不是目录属主的进程不该建锁文件：%v", err)
	}
}

// 锁文件别的本机用户打不开：谁能打开谁就能占住这把锁，让主进程起不来。
func TestClaimReloadLockIsPrivate(t *testing.T) {
	old := unix.Umask(0o022) // 手工起、容器里起时不是服务单元的 077
	defer unix.Umask(old)
	sock := filepath.Join(t.TempDir(), "reload.sock")
	_, release, err := claimReload(sock)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	fi, err := os.Lstat(sock + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Fatalf("锁文件权限 %v，属主以外不该有任何权限", fi.Mode().Perm())
	}
}

// 锁文件打不开（权限被人改坏）不能让主进程从此没有热升级入口。
func TestClaimReloadWithoutUsableLock(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root 不受文件权限限制")
	}
	sock := filepath.Join(t.TempDir(), "reload.sock")
	if err := os.WriteFile(sock+".lock", nil, 0); err != nil {
		t.Fatal(err)
	}
	l, release, err := claimReload(sock)
	if err != nil {
		t.Fatalf("锁文件打不开时照旧开入口：%v", err)
	}
	defer release()
	l.Close()
}

func TestReloadClaimed(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "reload.sock")
	if reloadClaimed(sock) {
		t.Fatal("还没有进程开过入口")
	}
	_, release, err := claimReload(sock)
	if err != nil {
		t.Fatal(err)
	}
	if !reloadClaimed(sock) {
		t.Fatal("入口有进程占着")
	}
	// 探一下不能把占着的人挤掉，也不能自己占上
	if !reloadClaimed(sock) {
		t.Fatal("探过一次之后入口仍然有进程占着")
	}
	release()
	if reloadClaimed(sock) {
		t.Fatal("放手之后入口没有进程占着")
	}
}
