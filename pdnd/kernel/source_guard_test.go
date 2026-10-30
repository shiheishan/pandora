package kernel

import (
	"crypto/rand"
	M "github.com/sagernet/sing/common/metadata"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/core"
)

type guardClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *guardClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *guardClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newTestGuard() (*sourceGuard, *guardClock) {
	c := &guardClock{t: time.Unix(1_800_000_000, 0)}
	return newSourceGuard(c.now), c
}

func tcpAddr(ip string) net.Addr {
	return &net.TCPAddr{IP: net.ParseIP(ip), Port: 40000}
}

func failN(g *sourceGuard, ip string, n int) {
	for i := 0; i < n; i++ {
		g.noteFail(tcpAddr(ip))
	}
}

// 正常来源：几十条并发握手都放行，超过上限才拒；释放后名额回来。
func TestSourceGuardHandshakeCapForUnknownSource(t *testing.T) {
	g, _ := newTestGuard()
	var rels []func()
	for i := 0; i < sourceHandshakeMax; i++ {
		rel, ok := g.beginHandshake(tcpAddr("198.51.100.7"))
		if !ok {
			t.Fatalf("第 %d 条握手被拒，上限是 %d", i, sourceHandshakeMax)
		}
		rels = append(rels, rel)
	}
	if _, ok := g.beginHandshake(tcpAddr("198.51.100.7")); ok {
		t.Fatal("超过握手并发上限仍被放行")
	}
	if _, ok := g.beginHandshake(tcpAddr("198.51.100.8")); !ok {
		t.Fatal("另一个来源被连累")
	}
	rels[0]()
	rels[0]() // 重复释放不能多还
	if _, ok := g.beginHandshake(tcpAddr("198.51.100.7")); !ok {
		t.Fatal("释放后名额没回来")
	}
	if _, ok := g.beginHandshake(tcpAddr("198.51.100.7")); ok {
		t.Fatal("重复释放多还了名额")
	}
}

// 失败累计到降级线后握手并发压到 4；停手后随半衰期恢复。
func TestSourceGuardDegradeAndRecover(t *testing.T) {
	g, clk := newTestGuard()
	ip := "203.0.113.9"
	failN(g, ip, int(sourceDegradeFails)-1)
	for i := 0; i < 10; i++ {
		rel, ok := g.beginHandshake(tcpAddr(ip))
		if !ok {
			t.Fatalf("未到降级线就被限制（第 %d 条）", i)
		}
		defer rel()
	}
	failN(g, ip, 2)
	// 已有 10 条在途，降级后上限 4：新的被拒。
	if _, ok := g.beginHandshake(tcpAddr(ip)); ok {
		t.Fatal("降级后握手并发仍然放行")
	}
	// 三个半衰期后失败计数衰减到约 4，恢复正常上限。
	clk.advance(3 * sourceFailHalfLife)
	if _, ok := g.beginHandshake(tcpAddr(ip)); !ok {
		t.Fatal("停手三个半衰期后仍被降级")
	}
}

// 认证成功过的来源免限：哪怕同一来源上同时有大量失败。
func TestSourceGuardGoodSourceExempt(t *testing.T) {
	g, clk := newTestGuard()
	ip := "192.0.2.50"
	g.markGood(ip)
	failN(g, ip, 500)
	for i := 0; i < sourceHandshakeMax+50; i++ {
		rel, ok := g.beginHandshake(tcpAddr(ip))
		if !ok {
			t.Fatalf("认证成功过的来源在第 %d 条被限", i)
		}
		defer rel()
	}
	for i := 0; i < 100; i++ {
		rel, ok := g.beginFallback(tcpAddr(ip))
		if !ok {
			t.Fatalf("认证成功过的来源回落在第 %d 条被拒", i)
		}
		defer rel()
	}
	// 记录七天后过期，之后按普通来源处理（失败计数早已衰减）。
	clk.advance(sourceGoodTTL + time.Hour)
	if g.shard(core.DeviceKey(ip)).entries[core.DeviceKey(ip)].good(g.now()) {
		t.Fatal("认证成功记录没有过期")
	}
}

// 降级来源的回落：并发 2、令牌桶 1/s 桶深 4；正常来源并发 32。
func TestSourceGuardFallbackLimits(t *testing.T) {
	g, clk := newTestGuard()
	ip := "203.0.113.20"
	for i := 0; i < sourceFallbackMax; i++ {
		rel, ok := g.beginFallback(tcpAddr(ip))
		if !ok {
			t.Fatalf("正常来源第 %d 条回落被拒", i)
		}
		defer rel()
	}
	if _, ok := g.beginFallback(tcpAddr(ip)); ok {
		t.Fatal("正常来源超过并发上限仍放行")
	}

	bad := "203.0.113.21"
	failN(g, bad, 40)
	r1, ok1 := g.beginFallback(tcpAddr(bad))
	r2, ok2 := g.beginFallback(tcpAddr(bad))
	if !ok1 || !ok2 {
		t.Fatal("降级来源的前两条回落应放行")
	}
	if _, ok := g.beginFallback(tcpAddr(bad)); ok {
		t.Fatal("降级来源超过并发 2 仍放行")
	}
	r1()
	r2()
	// 桶深 4：已用 2 个令牌，再来 2 个后耗尽，必须等补充。
	got := 0
	for i := 0; i < 6; i++ {
		if r, ok := g.beginFallback(tcpAddr(bad)); ok {
			got++
			r()
		} else {
			break
		}
	}
	if got != 2 {
		t.Fatalf("令牌耗尽前应再放行 2 条，实际 %d", got)
	}
	if _, ok := g.beginFallback(tcpAddr(bad)); ok {
		t.Fatal("令牌耗尽后仍放行")
	}
	clk.advance(2 * time.Second)
	if r, ok := g.beginFallback(tcpAddr(bad)); !ok {
		t.Fatal("补充令牌后应放行")
	} else {
		r()
	}
}

// IPv6 按 /64 归并：同一 /64 里轮换地址算一个来源；不同 /64 互不影响。
func TestSourceGuardIPv6Grouping(t *testing.T) {
	g, _ := newTestGuard()
	failN(g, "2001:db8:1:2::1", 20)
	failN(g, "2001:db8:1:2:aaaa::9", 20)
	if _, ok := g.beginHandshake(tcpAddr("2001:db8:1:2::77")); !ok {
		t.Fatal("未满上限不应被拒")
	}
	var rels []func()
	for i := 0; i < sourceHandshakeMaxDegraded-1; i++ {
		r, ok := g.beginHandshake(tcpAddr("2001:db8:1:2::77"))
		if !ok {
			t.Fatalf("降级上限内第 %d 条被拒", i)
		}
		rels = append(rels, r)
	}
	if _, ok := g.beginHandshake(tcpAddr("2001:db8:1:2::78")); ok {
		t.Fatal("同一 /64 的失败应合并计数，降级后并发应为 4")
	}
	if _, ok := g.beginHandshake(tcpAddr("2001:db8:1:3::1")); !ok {
		t.Fatal("不同 /64 被连累")
	}
}

// 非 IP 地址（管道、unix 套接字）不参与限制。
func TestSourceGuardIgnoresNonIP(t *testing.T) {
	g, _ := newTestGuard()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	for i := 0; i < sourceHandshakeMax*3; i++ {
		if _, ok := g.beginHandshake(a.RemoteAddr()); !ok {
			t.Fatal("非 IP 地址被限制")
		}
	}
	g.noteFail(a.RemoteAddr())
	for _, sh := range g.shards {
		if len(sh.entries) != 0 {
			t.Fatal("非 IP 地址不该留下条目")
		}
	}
}

// 正常流量不在表里留任何东西；扫描器造出的条目有总量上限。
func TestSourceGuardMemoryBounded(t *testing.T) {
	g, clk := newTestGuard()
	for i := 0; i < 5000; i++ {
		rel, _ := g.beginHandshake(tcpAddr(net.IPv4(10, byte(i>>8), byte(i), 1).String()))
		rel()
	}
	total := 0
	for i := range g.shards {
		total += len(g.shards[i].entries)
	}
	if total != 0 {
		t.Fatalf("握手全部成功释放后表里还有 %d 条", total)
	}
	// 大量不同来源各失败一次：条目只增到上限附近，不无限长。
	for i := 0; i < sourceGuardMaxEntries*2; i++ {
		g.noteFail(tcpAddr(net.IPv4(byte(11+i>>24), byte(i>>16), byte(i>>8), byte(i)).String()))
		if i%4096 == 0 {
			clk.advance(time.Second)
		}
	}
	total = 0
	for i := range g.shards {
		total += len(g.shards[i].entries)
	}
	if total > sourceGuardMaxEntries {
		t.Fatalf("条目数 %d 超过上限 %d", total, sourceGuardMaxEntries)
	}
}

// onlineDevices.enter 就是认证成功信号：登记后，该来源的探测降级对它免限。
func TestOnlineDevicesEnterMarksSourceGood(t *testing.T) {
	g, _ := newTestGuard()
	prev := defaultSourceGuard
	defaultSourceGuard = g
	t.Cleanup(func() { defaultSourceGuard = prev })

	ip := "198.51.100.77"
	failN(g, ip, 100)
	if _, ok := g.beginFallback(tcpAddr(ip)); !ok {
		t.Fatal("第一条回落应放行")
	}
	var d onlineDevices
	d.enter(core.User{ID: 1, DeviceLimit: 1}, ip)
	for i := 0; i < 20; i++ {
		rel, ok := g.beginFallback(tcpAddr(ip))
		if !ok {
			t.Fatalf("认证成功之后回落第 %d 条仍被限", i)
		}
		defer rel()
	}
}

type addrConn struct {
	net.Conn
	addr net.Addr
}

func (c addrConn) RemoteAddr() net.Addr { return c.addr }

// 握手入口：降级来源超过并发上限返回 errSourceThrottled；握手失败计入失败；成功不计。
func TestWithHandshakeDeadlineUsesSourceGuard(t *testing.T) {
	g, _ := newTestGuard()
	prev := defaultSourceGuard
	defaultSourceGuard = g
	t.Cleanup(func() { defaultSourceGuard = prev })

	ip := "203.0.113.99"
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	conn := addrConn{Conn: a, addr: tcpAddr(ip)}

	if err := withHandshakeDeadline(conn, time.Second, func() error { return nil }); err != nil {
		t.Fatalf("成功的握手返回 %v", err)
	}
	key := core.DeviceKey(ip)
	if e := g.shard(key).entries[key]; e != nil {
		t.Fatalf("成功的握手不该留下条目: %+v", e)
	}
	for i := 0; i < int(sourceDegradeFails); i++ {
		_ = withHandshakeDeadline(conn, time.Second, func() error { return net.ErrClosed })
	}
	// 占满降级来源的 4 个并发名额，第 5 个被拒。
	hold := make(chan struct{})
	var wg sync.WaitGroup
	started := make(chan struct{}, sourceHandshakeMaxDegraded)
	for i := 0; i < sourceHandshakeMaxDegraded; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = withHandshakeDeadline(conn, time.Minute, func() error {
				started <- struct{}{}
				<-hold
				return nil
			})
		}()
	}
	for i := 0; i < sourceHandshakeMaxDegraded; i++ {
		<-started
	}
	if err := withHandshakeDeadline(conn, time.Second, func() error { return nil }); err != errSourceThrottled {
		t.Fatalf("降级来源第 5 条握手应返回 errSourceThrottled，实际 %v", err)
	}
	close(hold)
	wg.Wait()
}

// 真 Trojan 入站：扫描器把来源刷到降级后，认证正确的真用户照常连通（降级不限已认证连接），
// 且一旦认证成功，同来源的探测又回到正常回落。
func TestSourceGuardTrojanScannerDoesNotBlockRealUser(t *testing.T) {
	prev := defaultSourceGuard
	defaultSourceGuard = newSourceGuard(time.Now)
	t.Cleanup(func() { defaultSourceGuard = prev })

	upstream, target := startProxyEcho(t)
	defer upstream.Close()
	plane := &vlessTestPlane{target: M.SocksaddrFromNet(target.(*net.TCPAddr)).Unwrap()}
	addr, _ := startProbeInbound(t, "trojan", nil, plane)

	// 扫描器：不带正确口令的 TLS 请求，刷过降级线。
	answered, refused := 0, 0
	for i := 0; i < int(sourceDegradeFails)+40; i++ {
		got := probeTLSGet(addr, "localhost", []string{"http/1.1"}, "/")
		if got.status == http.StatusNotFound {
			answered++
		} else {
			refused++
		}
	}
	if refused == 0 {
		t.Fatalf("扫描器刷了 %d 次仍全部得到回落应答，来源没有被降级", answered)
	}
	if answered < int(sourceDegradeFails)-5 {
		t.Fatalf("降级线之前探测应得到正常回落应答，只有 %d 次", answered)
	}

	// 真用户：同一来源、口令正确，必须连通并转发。
	conn, _, err := dialTrojanTLSClient(addr, "real", []string{"h2", "http/1.1"})
	if err != nil {
		t.Fatalf("降级来源上的真用户握手失败：%v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	header := []byte(trojanPasswordProof("probe-test-user") + "\r\n")
	header = append(header, 1, 1, 127, 0, 0, 1, 1, 187, '\r', '\n')
	payload := []byte("real-user-through-degraded-source")
	if _, err := conn.Write(append(header, payload...)); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != string(payload) {
		t.Fatalf("真用户 echo=%q err=%v", got, err)
	}

	// 认证成功之后该来源免限：探测重新得到正常回落应答。
	for i := 0; i < 5; i++ {
		if r := probeTLSGet(addr, "localhost", []string{"http/1.1"}, "/"); r.status != http.StatusNotFound {
			t.Fatalf("认证成功后探测第 %d 次没有得到回落应答：%s", i, r.summary())
		}
	}
}

// 逐个来的探测（每次都等上一次的会话结束）也要累计：条目在两次探测之间不能被当成空闲删掉。
func TestSourceGuardSequentialFailuresAccumulate(t *testing.T) {
	g, clk := newTestGuard()
	ip := "203.0.113.200"
	for i := 0; i < 20; i++ {
		g.noteFail(tcpAddr(ip))
		rel, ok := g.beginFallback(tcpAddr(ip))
		if !ok {
			t.Fatalf("降级线之前第 %d 次回落被拒", i)
		}
		rel() // 会话结束，条目没有在途连接
		clk.advance(100 * time.Millisecond)
	}
	for i := 0; i < 20; i++ { // 其余失败只记账，不再占回落（降级后令牌桶会限）
		g.noteFail(tcpAddr(ip))
		clk.advance(100 * time.Millisecond)
	}
	first, ok := g.beginHandshake(tcpAddr(ip))
	if !ok {
		t.Fatal("第一条握手应放行")
	}
	var rels []func()
	for i := 0; i < sourceHandshakeMaxDegraded; i++ {
		r, ok := g.beginHandshake(tcpAddr(ip))
		if !ok {
			break
		}
		rels = append(rels, r)
	}
	if len(rels) >= sourceHandshakeMaxDegraded {
		t.Fatalf("逐次失败 %d 次后应已降级，握手并发还放行了 %d 条", int(sourceDegradeFails), len(rels)+1)
	}
	first()
	for _, r := range rels {
		r()
	}
	// 停手八个半衰期后失败计数衰减到 0.5 以下，条目可以清掉，不留常驻状态。
	clk.advance(8 * sourceFailHalfLife)
	rel, _ := g.beginHandshake(tcpAddr(ip))
	rel()
	for i := range g.shards {
		if n := len(g.shards[i].entries); n != 0 && g.shards[i].entries[core.DeviceKey(ip)] != nil {
			t.Fatalf("停手后条目没有回收，分片 %d 还有 %d 条", i, n)
		}
	}
}

// REALITY 监听器：降级来源同时握手的连接数压到 4，第 5 条被直接关掉；
// 没降级的来源（这里换一个 /64 之外的地址不可行，用释放后的状态代替）释放名额后恢复。
func TestSourceGuardRealityHandshakeCap(t *testing.T) {
	prev := defaultSourceGuard
	defaultSourceGuard = newSourceGuard(time.Now)
	t.Cleanup(func() { defaultSourceGuard = prev })
	failN(defaultSourceGuard, "127.0.0.1", int(sourceDegradeFails)+10)

	dest := startProbeDest(t)
	priv := make([]byte, 32)
	if _, err := rand.Read(priv); err != nil {
		t.Fatal(err)
	}
	ln := startRealityProbeListener(t, dest, priv)

	var held []net.Conn
	for i := 0; i < sourceHandshakeMaxDegraded; i++ {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c) // 只建连不说话，占着握手名额
	}
	t.Cleanup(func() {
		for _, c := range held {
			_ = c.Close()
		}
	})
	// 等服务端把 4 条都登记为握手中。
	deadline := time.Now().Add(2 * time.Second)
	for {
		key := core.DeviceKey("127.0.0.1")
		s := defaultSourceGuard.shard(key)
		s.mu.Lock()
		n := 0
		if e := s.entries[key]; e != nil {
			n = e.hs
		}
		s.mu.Unlock()
		if n == sourceHandshakeMaxDegraded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("握手中的连接数 %d，期望 %d", n, sourceHandshakeMaxDegraded)
		}
		time.Sleep(10 * time.Millisecond)
	}

	extra, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	_ = extra.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := extra.Read(make([]byte, 1)); err == nil || isTimeoutErr(err) {
		t.Fatalf("第 5 条握手应被服务端直接关掉，实际 err=%v", err)
	}

	// 释放一个名额后，新连接不再被立刻关掉（会一直等握手数据到超时）。
	_ = held[0].Close()
	held = held[1:]
	time.Sleep(200 * time.Millisecond)
	again, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	_ = again.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if _, err := again.Read(make([]byte, 1)); !isTimeoutErr(err) {
		t.Fatalf("释放名额后新连接应能进入握手（读超时），实际 err=%v", err)
	}
}
