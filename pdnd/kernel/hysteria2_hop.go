package kernel

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxNativeHopPorts = 64
	hopPacketChanCap  = 2048
	maxHopRoutes      = 8192
)

var hopBufferPool = sync.Pool{
	New: func() any {
		b := make([]byte, 65535)
		return &b
	},
}

// parseHysteria2HopPorts 从 hop_ports 字符串解析出待监听的端口切片（已排除主端口并去重）。
// 支持单个端口、逗号分隔及短横线区间（如 "20000-20010,20020"）。
func parseHysteria2HopPorts(raw string, mainPort int) ([]int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	seen := make(map[int]bool)
	var ports []int

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if startStr, endStr, found := strings.Cut(part, "-"); found {
			start, err1 := strconv.Atoi(strings.TrimSpace(startStr))
			end, err2 := strconv.Atoi(strings.TrimSpace(endStr))
			if err1 != nil || err2 != nil || start < 1 || start > 65535 || end < 1 || end > 65535 || start > end {
				return nil, errors.New("invalid port range in hop_ports")
			}
			if end-start > 50000 {
				return nil, errors.New("hop_ports range too large")
			}
			for p := start; p <= end; p++ {
				if p != mainPort && !seen[p] {
					seen[p] = true
					ports = append(ports, p)
					if len(ports) > maxNativeHopPorts {
						return nil, errors.New("hop_ports exceeds maximum of 64 ports")
					}
				}
			}
		} else {
			p, err := strconv.Atoi(part)
			if err != nil || p < 1 || p > 65535 {
				return nil, errors.New("invalid port in hop_ports")
			}
			if p != mainPort && !seen[p] {
				seen[p] = true
				ports = append(ports, p)
				if len(ports) > maxNativeHopPorts {
					return nil, errors.New("hop_ports exceeds maximum of 64 ports")
				}
			}
		}
	}
	return ports, nil
}

type hopPacket struct {
	payload []byte
	addr    net.Addr
	conn    net.PacketConn
}

// hysteria2HopPacketConn 聚合主 socket 与多个跳跃端口的 socket，为 QUIC 提供统一的多端口服务。
type hysteria2HopPacketConn struct {
	mainConn   net.PacketConn
	extraConns []net.PacketConn
	readCh     chan hopPacket
	done       chan struct{}
	closeOnce  sync.Once

	deadlineMu      sync.Mutex
	readDeadline    time.Time
	deadlineChanged chan struct{}

	mu     sync.RWMutex
	routes map[string]net.PacketConn
}

func newHysteria2HopPacketConn(mainConn net.PacketConn, extraConns []net.PacketConn) *hysteria2HopPacketConn {
	c := &hysteria2HopPacketConn{
		mainConn:        mainConn,
		extraConns:      extraConns,
		readCh:          make(chan hopPacket, hopPacketChanCap),
		done:            make(chan struct{}),
		deadlineChanged: make(chan struct{}),
		routes:          make(map[string]net.PacketConn),
	}
	all := append([]net.PacketConn{mainConn}, extraConns...)
	for _, pc := range all {
		go c.readLoop(pc)
	}
	return c
}

func (c *hysteria2HopPacketConn) readLoop(pc net.PacketConn) {
	bufPtr := hopBufferPool.Get().(*[]byte)
	defer hopBufferPool.Put(bufPtr)
	buf := *bufPtr

	for {
		n, addr, err := pc.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			select {
			case <-c.done:
				return
			default:
				time.Sleep(10 * time.Millisecond)
				continue
			}
		}
		data := make([]byte, n)
		copy(data, buf[:n])
		select {
		case c.readCh <- hopPacket{payload: data, addr: addr, conn: pc}:
		case <-c.done:
			return
		}
	}
}

func (c *hysteria2HopPacketConn) ReadFrom(p []byte) (n int, addr net.Addr, err error) {
	for {
		c.deadlineMu.Lock()
		deadline, changed := c.readDeadline, c.deadlineChanged
		c.deadlineMu.Unlock()
		var timeout <-chan time.Time
		var timer *time.Timer
		if !deadline.IsZero() {
			if !time.Now().Before(deadline) {
				return 0, nil, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(time.Until(deadline))
			timeout = timer.C
		}
		select {
		case pkt, ok := <-c.readCh:
			if timer != nil {
				timer.Stop()
			}
			if !ok {
				return 0, nil, net.ErrClosed
			}
			n = copy(p, pkt.payload)
			addr = pkt.addr

			c.mu.Lock()
			// 记录此客户端发包进入的本地连接，供回包时对应原端口；到达上限时淘汰一半条目，避免新连接无法记录
			if len(c.routes) >= maxHopRoutes {
				dropCount := maxHopRoutes / 2
				for k := range c.routes {
					delete(c.routes, k)
					dropCount--
					if dropCount <= 0 {
						break
					}
				}
			}
			c.routes[addr.String()] = pkt.conn
			c.mu.Unlock()
			return n, addr, nil
		case <-c.done:
			if timer != nil {
				timer.Stop()
			}
			return 0, nil, net.ErrClosed
		case <-changed:
			if timer != nil {
				timer.Stop()
			}
		case <-timeout:
			// 截止可能刚被延后或清除，重新读取后再判定。
		}
	}
}

func (c *hysteria2HopPacketConn) WriteTo(p []byte, addr net.Addr) (n int, err error) {
	c.mu.RLock()
	targetConn, found := c.routes[addr.String()]
	c.mu.RUnlock()

	if found && targetConn != nil {
		return targetConn.WriteTo(p, addr)
	}
	return c.mainConn.WriteTo(p, addr)
}

func (c *hysteria2HopPacketConn) Close() error {
	var firstErr error
	c.closeOnce.Do(func() {
		close(c.done)
		if err := c.mainConn.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		for _, pc := range c.extraConns {
			if err := pc.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	})
	return firstErr
}

func (c *hysteria2HopPacketConn) LocalAddr() net.Addr {
	return c.mainConn.LocalAddr()
}

func (c *hysteria2HopPacketConn) SetDeadline(t time.Time) error {
	_ = c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}

func (c *hysteria2HopPacketConn) SetReadDeadline(t time.Time) error {
	// 期限属于聚合读取者；底层读循环持续收包，避免过期后空转。
	c.deadlineMu.Lock()
	c.readDeadline = t
	close(c.deadlineChanged)
	c.deadlineChanged = make(chan struct{})
	c.deadlineMu.Unlock()
	return nil
}

func (c *hysteria2HopPacketConn) SetWriteDeadline(t time.Time) error {
	_ = c.mainConn.SetWriteDeadline(t)
	for _, pc := range c.extraConns {
		_ = pc.SetWriteDeadline(t)
	}
	return nil
}
