package kernel

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/aegispanel/nodeapi/defrules"

	"github.com/aegispanel/nodeagent/fwhelper"
)

// 真内核端到端（DEF-503）：节点桥接合成规则文件 → 真助手应用到真 nft 表 → 真 TCP 连接按预期被放行或丢弃。
// 在新的网络命名空间里跑，不碰宿主防火墙；需要 Linux root 与 nft，否则跳过（所以变异检查与 CI 要在 root 下跑）。

func inNetnsFW(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		t.Skip("需要 Linux root")
	}
	if fwhelper.FindNft() == "" {
		t.Skip("没有 nft")
	}
	done := make(chan struct{})
	skip := ""
	go func() {
		defer close(done)
		runtime.LockOSThread() // 故意不 Unlock：线程随 goroutine 丢弃，命名空间不会泄漏
		if err := syscall.Unshare(syscall.CLONE_NEWNET); err != nil {
			skip = "不能 unshare 网络命名空间：" + err.Error()
			return
		}
		if out, err := exec.Command("ip", "link", "set", "lo", "up").CombinedOutput(); err != nil {
			skip = "拉不起 lo：" + string(out)
			return
		}
		fn(t)
	}()
	<-done
	if skip != "" {
		t.Skip(skip)
	}
}

func fwIPAdd(t *testing.T, ips ...string) {
	t.Helper()
	for _, ip := range ips {
		if out, err := exec.Command("ip", "addr", "add", ip+"/32", "dev", "lo").CombinedOutput(); err != nil {
			t.Fatalf("加地址 %s：%v\n%s", ip, err, out)
		}
	}
}

func fwListen(t *testing.T, port int) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "0.0.0.0:"+strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return ln
}

// fwDial 从指定的源地址连目的地址的端口；连得上返回 nil。
func fwDial(src, dst string, port int) error {
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(src)}, Timeout: 300 * time.Millisecond}
	c, err := d.Dial("tcp", net.JoinHostPort(dst, strconv.Itoa(port)))
	if err == nil {
		c.Close()
	}
	return err
}

func TestKernelFirewallEndToEnd(t *testing.T) {
	inNetnsFW(t, func(t *testing.T) {
		const (
			server  = "198.51.100.1"
			scanner = "198.51.100.10"
			legit   = "198.51.100.20" // 认证成功过的用户
			other   = "198.51.100.30" // 普通的新用户，没认证过
			denied  = "198.51.100.40" // 面板下发了 L4 规则
		)
		fwIPAdd(t, server, scanner, legit, other, denied)
		fwListen(t, 443)  // 节点的入站
		fwListen(t, 2222) // 宿主上别的服务（比如 ssh）：节点不知道，只有助手从 /proc 看得到
		fwListen(t, 8080)

		cfgDir := t.TempDir()
		now := time.Now()
		var entries []defrules.Entry
		var good []netip.Addr
		var flaggedEmitted []netip.Addr
		b := &fwBridge{
			rulesFile:    filepath.Join(cfgDir, "rules.json"),
			statusFile:   filepath.Join(cfgDir, "status.json"),
			scannersFile: filepath.Join(cfgDir, "scanners.json"),
			now:          func() time.Time { return now },
			served:       func() []int { return []int{443} },
			good:         func() []netip.Addr { return good },
			entries:      func(time.Time) []defrules.Entry { return entries },
			emit:         func(a netip.Addr) { flaggedEmitted = append(flaggedEmitted, a) },
			log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		}
		b.init()
		helper := &fwhelper.Helper{
			RulesFile: b.rulesFile, StatusFile: b.statusFile, ScannersFile: b.scannersFile, StateDir: cfgDir,
			Runner:    fwhelper.ExecRunner{Bin: fwhelper.FindNft()},
			Now:       func() time.Time { return now },
			Listening: func() ([]uint16, error) { return fwhelper.ListeningTCPPorts("/proc") },
		}
		apply := func() {
			t.Helper()
			b.tick()
			if err := helper.Run(context.Background()); err != nil {
				t.Fatalf("助手运行：%v", err)
			}
		}
		withDefense(t, nil, func(c *DefenseConfig) {
			c.KernelFW = true
			c.Levels[LevelL4], c.Levels[LevelL5] = DefenseEnforce, DefenseEnforce
		})
		hammer := func(src string) {
			for p := 10000; p < 10060; p++ {
				_ = fwDial(src, server, p)
			}
		}
		mustConnect := func(src string, ports ...int) {
			t.Helper()
			for _, p := range ports {
				if err := fwDial(src, server, p); err != nil {
					t.Errorf("%s → %d 应该能连上：%v", src, p, err)
				}
			}
		}
		mustDrop := func(src string, ports ...int) {
			t.Helper()
			for _, p := range ports {
				if err := fwDial(src, server, p); err == nil {
					t.Errorf("%s → %d 应该被丢弃", src, p)
				}
			}
		}

		good = []netip.Addr{netip.MustParseAddr(legit)}
		apply()
		st := readStatusFile(t, b.statusFile)
		if !st.OK || !st.Applied {
			t.Fatalf("首次应用失败：%+v", st)
		}
		mustConnect(other, 443, 2222, 8080)

		// 1. 来自第二台机器的扫描：打一批没监听的端口，被内核标记；之后它连什么都被丢（服务端口、宿主上的 ssh 都一样）
		hammer(scanner)
		now = now.Add(time.Minute)
		apply()
		apply() // 第二次：快照已写出，桥接读到并发信号
		if len(flaggedEmitted) != 1 || flaggedEmitted[0] != netip.MustParseAddr(scanner) {
			t.Fatalf("应只为扫描者发一条 syn_scan：%v", flaggedEmitted)
		}
		mustDrop(scanner, 443, 2222, 8080)

		// 2. 同一台机器上别的用户不受影响：新用户、宿主别的服务；连服务端口再多次也不会被当成扫描
		mustConnect(other, 443, 2222, 8080)
		for i := 0; i < 120; i++ {
			if err := fwDial(other, server, 443); err != nil {
				t.Fatalf("普通用户反复连服务端口不该被标记：第 %d 次：%v", i, err)
			}
		}
		now = now.Add(time.Minute)
		apply()
		apply()
		if len(flaggedEmitted) != 1 {
			t.Fatalf("普通用户不该被标记：%v", flaggedEmitted)
		}

		// 3. 认证成功过的用户：即使对着没监听的端口乱撞（比如端口被占用重试）也不会被标记、不会被丢
		hammer(legit)
		now = now.Add(time.Minute)
		apply()
		apply()
		mustConnect(legit, 443, 2222, 8080)
		if len(flaggedEmitted) != 1 {
			t.Fatalf("认证过的用户不该被标记：%v", flaggedEmitted)
		}

		// 3b. 本机回环永远放行：对着没监听的端口乱撞也不会被标记，连服务端口照常通
		for p := 10000; p < 10060; p++ {
			_ = fwDial("127.0.0.1", "127.0.0.1", p)
		}
		now = now.Add(time.Minute)
		apply()
		apply()
		if len(flaggedEmitted) != 1 {
			t.Fatalf("本机回环不该被标记：%v", flaggedEmitted)
		}
		if err := fwDial("127.0.0.1", "127.0.0.1", 443); err != nil {
			t.Fatalf("本机回环应通：%v", err)
		}

		// 4. 面板下发的 L4 规则：新连接被丢；撤掉后恢复
		entries = []defrules.Entry{{ID: 1, Level: 4, Prefix: netip.MustParsePrefix(denied + "/32"), Deadline: now.Add(time.Hour)}}
		now = now.Add(fwMinWrite)
		apply()
		mustDrop(denied, 443, 2222)
		mustConnect(other, 443)
		entries = nil
		now = now.Add(fwMinWrite)
		apply()
		mustConnect(denied, 443, 2222)

		// 5. 规则网段把认证过的用户也包进去：认证过的仍然放行（never-block 在 deny 前面），同网段其他人被丢
		// 同一份规则里还有 127.0.0.0/8（面板规则的前缀下限允许这么宽）：本机回环仍然放行
		entries = []defrules.Entry{
			{ID: 2, Level: 4, Prefix: netip.MustParsePrefix("198.51.100.0/24"), Deadline: now.Add(time.Hour)},
			{ID: 6, Level: 4, Prefix: netip.MustParsePrefix("127.0.0.0/8"), Deadline: now.Add(time.Hour)},
		}
		now = now.Add(fwMinWrite)
		apply()
		mustConnect(legit, 443, 2222)
		mustDrop(other, 443)
		mustDrop(denied, 443)
		if err := fwDial("127.0.0.1", "127.0.0.1", 443); err != nil {
			t.Fatalf("deny 覆盖 127.0.0.0/8 时本机回环仍应通：%v", err)
		}

		// 6. 只观察的规则与 monitor 级别不进内核
		entries = []defrules.Entry{{ID: 3, Level: 4, Prefix: netip.MustParsePrefix("198.51.100.0/24"), Reason: defrules.ReasonObserve, Deadline: now.Add(time.Hour)}}
		now = now.Add(fwMinWrite)
		apply()
		mustConnect(other, 443)
		mustConnect(denied, 443)

		// 7. 总开关降到 monitor：内核里的扫描标记不再丢包（已标记的来源也放行），规则也不丢
		SetDefenseConfig(func() DefenseConfig {
			c := *CurrentDefenseConfig()
			c.Master = DefenseMonitor
			return c
		}())
		entries = []defrules.Entry{{ID: 4, Level: 4, Prefix: netip.MustParsePrefix("198.51.100.0/24"), Deadline: now.Add(time.Hour)}}
		now = now.Add(fwMinWrite)
		apply()
		mustConnect(scanner, 443, 2222)
		mustConnect(other, 443)

		// 8. 关闭内核层：表被拆掉
		c := *CurrentDefenseConfig()
		c.KernelFW = false
		SetDefenseConfig(c)
		now = now.Add(fwMinWrite)
		apply()
		if exists, _ := (fwhelper.ExecRunner{Bin: fwhelper.FindNft()}).TableExists(context.Background()); exists {
			t.Fatal("关闭内核层后表应被删除")
		}
		mustConnect(scanner, 443, 2222)
	})
}

func readStatusFile(t *testing.T, path string) fwhelper.Status {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读状态文件：%v", err)
	}
	var st fwhelper.Status
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("解析状态文件：%v\n%s", err, data)
	}
	return st
}
