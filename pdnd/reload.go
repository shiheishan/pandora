//go:build linux

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/aegispanel/nodeagent/core"
	"github.com/aegispanel/nodeagent/internal/handoff"
	"github.com/aegispanel/nodeagent/kernel"
	"github.com/aegispanel/nodeagent/node"
	"github.com/aegispanel/nodeagent/upgrade"
	"golang.org/x/sys/unix"
)

const reloadPath = upgrade.DefaultStateParent + "/reload.sock"
const inheritKey = "PANDORA_LISTENERS"

// 交接各层的期限，怎么套见 main.go 的 handoverWithin。
const (
	handoverControlTimeout = 30 * time.Second
	reloadWait             = 40 * time.Second
)

// handoverErrorPath 记热交接为什么没成；升级助手 reload 失败时读进回报的详情（upgrade.FileHandoverError）。
const handoverErrorPath = upgrade.DefaultStateDir + "/" + upgrade.FileHandoverError

var errRetired = errors.New("已交接")

func requestReload() error {
	c, err := net.DialTimeout("unix", reloadPath, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.SetDeadline(time.Now().Add(reloadWait)); err != nil {
		return err
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err
	}
	if line != "ok\n" {
		return errors.New(line)
	}
	return nil
}

func waitReload(ctx context.Context, env upgradeEnv, log *slog.Logger) net.Conn {
	if env.exe == upgrade.DefaultBinPath {
		if err := upgrade.PrepareLegacyNotify(); err != nil {
			log.Warn("旧单元无法启用热升级", "err", err)
		}
	}
	if env.exe != upgrade.DefaultBinPath || os.Getenv("NOTIFY_SOCKET") == "" {
		<-ctx.Done()
		return nil
	}
	l, release, err := claimReload(reloadPath)
	if err != nil {
		log.Error("热升级入口不可用", "err", err)
		<-ctx.Done()
		return nil
	}
	defer release()
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	c, err := l.Accept()
	if err != nil {
		<-ctx.Done()
		return nil
	}
	return c
}

// 热升级入口同一时刻只归一个进程：开着入口的进程一直持有 sock 旁边 .lock 文件的 flock，进程一死内核就放掉，
// 不会留下过期的锁。12-20 生产上有第二个节点进程起来，删掉主进程的 reload.sock 换成自己的，它被杀后
// 主进程的入口文件没了，那台机器再也收不了热升级。

// lockReload 拿入口的锁。占着时返回 unix.EWOULDBLOCK。
// 锁文件只由 sock 所在目录的属主建，0600：属主（标准安装是 pandora）和 root 都打得开，只读打开就能 flock；
// 别的本机用户打不开，占不住这把锁（占住了主进程会起不来）。不是属主的进程（root 手工起的那个）不建它：
// 它照自己的 umask 建出来的文件属主可能读不了，主进程从此拿不到锁。
func lockReload(sock string, create bool) (*os.File, error) {
	flag := os.O_RDONLY | unix.O_NOFOLLOW
	var dir unix.Stat_t
	if create && unix.Stat(filepath.Dir(sock), &dir) == nil && int(dir.Uid) == os.Geteuid() {
		flag |= os.O_CREATE
	}
	f, err := os.OpenFile(sock+".lock", flag, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// reloadClaimed：sock 这个入口现在有没有进程占着。探的时候自己会拿到锁一瞬间，claimReload 为此多试几次。
func reloadClaimed(sock string) bool {
	f, err := lockReload(sock, false)
	if err != nil {
		return errors.Is(err, unix.EWOULDBLOCK)
	}
	f.Close()
	return false
}

// claimReload 在 sock 上开热升级入口；release 关掉它（交接出去或退出时），文件留着。入口有别的进程占着时
// 返回错误、不动它的文件。锁拿不到（自己不是目录属主又还没有锁文件、锁文件权限被改坏）时照旧开入口并记一条：
// 没有锁只是少一层保护，没有入口就收不了升级。
func claimReload(sock string) (*net.UnixListener, func(), error) {
	var lock *os.File
	for try := 0; ; try++ {
		f, err := lockReload(sock, true)
		if err == nil {
			lock = f
			break
		}
		if !errors.Is(err, unix.EWOULDBLOCK) {
			slog.Warn("热升级入口的锁拿不到，入口照开，但挡不住第二个节点进程", "err", err)
			break
		}
		if try == 4 {
			return nil, nil, errors.New("另一个 pandora-native 进程占着 " + sock)
		}
		time.Sleep(20 * time.Millisecond)
	}
	unlock := func() {
		if lock != nil {
			lock.Close()
		}
	}
	_ = os.Remove(sock)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		unlock()
		return nil, nil, err
	}
	l.SetUnlinkOnClose(false)
	return l, func() { l.Close(); unlock() }, nil
}

// recordHandoverFailure 记下交接为什么没成，写不了不影响交接本身。新进程知道卡在哪一步，覆盖着写；
// 旧进程只在没人写过时补上自己看到的原因（新进程先写好再退出，旧进程随后才读到控制通道断开，
// 先后反过来时新进程覆盖掉）。助手 reload 之前删掉旧的，所以这里不必清。
func recordHandoverFailure(err error, child bool) {
	flag := os.O_WRONLY | os.O_CREATE | unix.O_NOFOLLOW
	if child {
		flag |= os.O_TRUNC
	} else {
		flag |= os.O_EXCL
	}
	f, ferr := os.OpenFile(handoverErrorPath, flag, 0o600)
	if ferr != nil {
		return
	}
	defer f.Close()
	msg := err.Error()
	if len(msg) > upgrade.MaxHandoverErrorBytes {
		msg = strings.ToValidUTF8(msg[:upgrade.MaxHandoverErrorBytes], "")
	}
	_, _ = f.WriteString(msg)
}

// 交接前只交换快照摘要。旧进程收到新进程已连上面板的确认，才停止接客。
type channel struct {
	net.Conn
	detach func()
	in     *json.Decoder
	out    *json.Encoder
}

func control(f *os.File) (*channel, error) {
	defer f.Close()
	c, err := net.FileConn(f)
	if err != nil {
		return nil, err
	}
	if err := c.SetDeadline(time.Now().Add(handoverControlTimeout)); err != nil {
		c.Close()
		return nil, err
	}
	return &channel{Conn: c, in: json.NewDecoder(c), out: json.NewEncoder(c)}, nil
}
func (c *channel) expect(want string) error {
	var got string
	if err := c.in.Decode(&got); err != nil {
		return err
	}
	if got != want {
		return errors.New("交接状态或配置名单不匹配")
	}
	return nil
}
func fingerprint(ts []*tenant) (string, error) {
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, t := range ts {
		cfg, users := t.srv.Applied()
		ids := t.srv.HandoffUsers()
		slices.Sort(ids)
		d, s := t.srv.HandoffLimits("")
		for _, v := range []any{t.identity.ServerID(), cfg, users, ids, d, s} {
			if err := enc.Encode(v); err != nil {
				return "", err
			}
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func inheritListeners() (*channel, error) {
	manifest, ok := os.LookupEnv(inheritKey)
	if !ok {
		return nil, nil
	}
	os.Unsetenv(inheritKey)
	if err := handoff.Import(manifest); err != nil {
		return nil, err
	}
	return control(os.NewFile(3, "parent"))
}
func (c *channel) ready(ts []*tenant, k *kernel.NativeCore) error {
	fd, err := strconv.Atoi(os.Getenv("PANDORA_QUOTA_FD"))
	if err != nil || fd < 4 {
		return errors.New("缺少连接名额表")
	}
	os.Unsetenv("PANDORA_QUOTA_FD")
	f := os.NewFile(uintptr(fd), "quota")
	defer f.Close()
	devices := os.NewFile(uintptr(fd+1), "devices")
	defer devices.Close()
	c.detach, err = mapQuotas(k, ts, f, devices, false)
	if err != nil {
		return err
	}
	if err := handoff.Ready(); err != nil {
		return err
	}
	sum, err := fingerprint(ts)
	if err != nil {
		return err
	}
	if err := c.out.Encode(sum); err != nil {
		return err
	}
	return c.expect("connect")
}

// 只在持久报告目录交接流量。控制通道断开时，新代仍能按原报告 ID 补报。
func persistTraffic(ts []*tenant, traffic map[string][]core.UserTraffic) {
	for _, t := range ts {
		rows := traffic
		if t.view != nil {
			rows = t.view.Filter(traffic)
		}
		for {
			err := node.PersistDrain(t.drainDir(), rows)
			if err == nil {
				break
			}
			t.log.Error("尾流量未落盘，保留原批次重试", "err", err)
			time.Sleep(time.Second)
		}
	}
}

type drainFrame struct {
	Online map[string]map[int64][]string
	Done   bool
	// 老版本只有 Done，不能据此认定旧代正常退出。
	Outcome string `json:",omitempty"`
}
type change struct {
	Tag    string
	Remove []string
	Stop   bool
}

func (c *channel) activate(ctx context.Context, k *kernel.NativeCore) error {
	if err := c.out.Encode("welcome"); err != nil {
		return err
	}
	if err := c.expect("commit"); err != nil {
		return err
	}
	if err := handoff.Activate(); err != nil {
		return err
	}
	if err := c.out.Encode("active"); err != nil {
		return err
	}
	if err := c.expect("promoted"); err != nil {
		return err
	}
	if err := c.SetDeadline(time.Time{}); err != nil {
		return err
	}
	k.AttachDrain(func(tag string, ids []string, stop bool) {
		if err := c.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
			slog.Warn("旧代变更通道异常", "reason", "deadline")
			c.Close()
			return
		}
		if err := c.out.Encode(change{tag, ids, stop}); err != nil {
			slog.Warn("旧代变更通道异常", "reason", "write")
			c.Close()
		}
	})
	go c.watchOld(ctx, k)
	return nil
}

// watchOld 在新一代里跟着上一代排空：并入它报来的在线设备，等它报排空结果。排空满 drainLimits.hard
// 还没等到，就关掉控制通道：上一代（包括没有这段逻辑的旧版）读到通道断开，照停机流程收尾退出。
func (c *channel) watchOld(ctx context.Context, k *kernel.NativeCore) {
	defer c.Close()
	defer k.AttachDrain(nil)
	defer c.detach()
	var capped atomic.Bool
	hard := time.AfterFunc(drainLimits.hard, func() {
		capped.Store(true)
		slog.Warn("上一代排空超过上限，断开控制通道让它收尾退出", "limit", drainLimits.hard)
		c.Close()
	})
	defer hard.Stop()
	for ctx.Err() == nil {
		var frame drainFrame
		if err := c.in.Decode(&frame); err != nil {
			if !capped.Load() {
				slog.Warn("旧代排空结果缺失", "reason", "read")
			}
			return
		}
		k.SetDrainOnline(frame.Online)
		if frame.Done {
			switch frame.Outcome {
			case "drained":
				slog.Info("旧代排空验收通过")
			case "":
				slog.Info("旧版未提供排空结果")
			default:
				slog.Warn("旧代排空验收异常", "reason", frame.Outcome)
			}
			return
		}
	}
}

// tightenRelayIdle 在上一代排空满 drainLimits.idleAfter 时调用一次：这个进程只剩等连接断完这一件事，
// 把转发的空闲回收收紧到 drainLimits.idle。已经在转发的连接在各自下一次计时到点时按新值判
// （最晚再过原来的空闲时间）；配置里关掉空闲回收（0）的进程，已有连接没有计时，只对新开的流生效。
func tightenRelayIdle() {
	idle, halfClose := core.RelayTimeouts()
	if idle != 0 && idle <= drainLimits.idle {
		return
	}
	core.SetRelayTimeouts(drainLimits.idle, halfClose)
	slog.Info("上一代排空超过时限，收紧空闲回收", "排空已过", drainLimits.idleAfter, "空闲回收", drainLimits.idle, "原值", idle)
}
func replaceProcess(ctx context.Context, ts []*tenant, k *kernel.NativeCore, disconnect func(), request net.Conn) error {
	if k.Draining() {
		return errors.New("上一代仍有连接")
	}
	if !ts[0].spec.Primary {
		return errors.New("主面板身份不可用")
	}
	for _, t := range ts {
		if err := t.srv.PrepareHandoff(); err != nil {
			return fmt.Errorf("面板 %s: %w", t.spec.Name, err)
		}
	}
	tr, err := handoff.Export()
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			tr.Abort()
		}
	}()
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	child := os.NewFile(uintptr(pair[1]), "child")
	defer child.Close()
	c, err := control(os.NewFile(uintptr(pair[0]), "parent"))
	if err != nil {
		return err
	}
	defer c.Close()
	cmd := exec.Command(upgrade.DefaultBinPath, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), inheritKey+"="+tr.Manifest)
	cmd.ExtraFiles = append([]*os.File{child}, tr.Files...)
	fd, err := unix.MemfdCreate("pdnd-quota", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "quota")
	defer f.Close()
	devFD, err := unix.MemfdCreate("pdnd-devices", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return err
	}
	devices := os.NewFile(uintptr(devFD), "devices")
	defer devices.Close()
	detach, err := mapQuotas(k, ts, f, devices, true)
	if err != nil {
		return err
	}
	defer detach()
	cmd.Env = append(cmd.Env, fmt.Sprintf("PANDORA_QUOTA_FD=%d", 3+len(cmd.ExtraFiles)))
	cmd.ExtraFiles = append(cmd.ExtraFiles, f, devices)
	if err := cmd.Start(); err != nil {
		return err
	}
	child.Close()
	defer func() {
		if !committed {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	sum, err := fingerprint(ts)
	if err != nil {
		return err
	}
	if err := c.expect(sum); err != nil {
		return err
	}
	disconnect()
	if err := c.out.Encode("connect"); err != nil {
		return err
	}
	if err := c.expect("welcome"); err != nil {
		return err
	}
	notify, err := net.Dial("unixgram", os.Getenv("NOTIFY_SOCKET"))
	if err != nil {
		return err
	}
	defer notify.Close()
	if err := c.out.Encode("commit"); err != nil {
		return err
	}
	if err := c.expect("active"); err != nil {
		return err
	}
	if err := tr.Commit(func() error {
		_, err := fmt.Fprintf(notify, "MAINPID=%d\n", cmd.Process.Pid)
		return err
	}); err != nil {
		return err
	}
	committed = true
	start := time.Now()
	reason := c.drainOld(ctx, ts, k, request)
	traffic, left, closeErr := k.CloseWithDrainCount()
	persistTraffic(ts, traffic)
	finishErr := tr.Finish()
	outcome := reason
	if reason == "idle" {
		switch {
		case closeErr != nil || finishErr != nil:
			outcome = "close_failed"
		case left > 0:
			outcome = "forced"
		default:
			outcome = "drained"
		}
		if !c.sendDrain(drainFrame{Done: true, Outcome: outcome}) {
			slog.Warn("旧代排空结果发送失败")
		}
	}
	level := slog.LevelWarn
	if outcome == "drained" {
		level = slog.LevelInfo
	}
	slog.Log(ctx, level, "旧代交接结束", "reason", reason, "outcome", outcome, "remaining", left,
		"close_failed", closeErr != nil, "finish_failed", finishErr != nil, "elapsed", time.Since(start))
	return errRetired
}

func (c *channel) sendDrain(frame drainFrame) bool {
	return c.SetWriteDeadline(time.Now().Add(5*time.Second)) == nil && c.out.Encode(frame) == nil
}

func (c *channel) drainOld(ctx context.Context, ts []*tenant, k *kernel.NativeCore, request net.Conn) string {
	if err := c.out.Encode("promoted"); err != nil {
		fmt.Fprintln(request, err)
		request.Close()
		return "promotion_write"
	}
	_ = c.SetDeadline(time.Time{})
	fmt.Fprintln(request, "ok")
	request.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			var op change
			if err := c.in.Decode(&op); err != nil {
				return
			}
			if op.Stop {
				_ = k.DelInbound(op.Tag)
			} else {
				_ = k.DelUsers(op.Tag, op.Remove)
			}
		}
	}()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	idle := 0
	tighten := time.Now().Add(drainLimits.idleAfter)
	// 关掉的外层会话按分钟汇总进日志，退出时再记一次总数。
	var closed, reported int
	nextReport := time.Now().Add(time.Minute)
	defer func() {
		if closed > 0 {
			slog.Info("上一代排空期间关掉的空闲外层会话", "条数", closed)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return "cancelled"
		case <-done:
			return "control_read"
		case now := <-ticker.C:
			if !tighten.IsZero() && !now.Before(tighten) {
				tighten = time.Time{}
				tightenRelayIdle()
			}
			// 客户端复用的外层会话空下来就关掉，让它重连到新一代（kernel 的 outer_idle.go）。
			closed += k.CloseIdleOuter(drainLimits.outerIdle)
			if !now.Before(nextReport) {
				nextReport = now.Add(time.Minute)
				if closed > reported {
					slog.Info("上一代关掉空闲的外层会话", "最近一分钟", closed-reported, "累计", closed)
					reported = closed
				}
			}
			if k.UpgradeBusy() {
				idle = 0
			} else {
				idle++
			}
			if idle >= 4 {
				return "idle"
			}
			traffic, online := k.DrainSnapshot()
			persistTraffic(ts, traffic)
			if !c.sendDrain(drainFrame{Online: online}) {
				return "snapshot_write"
			}
		}
	}
}
