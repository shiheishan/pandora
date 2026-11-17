//go:build linux

package udpbatch

import (
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
)

// captureNet 记下底层真实 UDP socket，供测试读它的缓冲大小。
type captureNet struct {
	transport.Net
	conn *net.UDPConn
}

func (n *captureNet) ListenUDP(network string, laddr *net.UDPAddr) (transport.UDPConn, error) {
	c, err := n.Net.ListenUDP(network, laddr)
	if udp, ok := c.(*net.UDPConn); ok {
		n.conn = udp
	}
	return c, err
}

// ICE 的 UDP socket 必须放大收发缓冲：高延迟下 SCTP 在途数据会冲满系统默认缓冲，丢包让吞吐塌陷。
func TestNetEnlargesSocketBuffers(t *testing.T) {
	raw, err := os.ReadFile("/proc/sys/net/core/rmem_max")
	if err != nil {
		t.Skip("读不到 rmem_max")
	}
	if max, _ := strconv.Atoi(strings.TrimSpace(string(raw))); max < socketBuffer {
		t.Skipf("系统 rmem_max=%d 小于目标缓冲，放不大", max)
	}
	inner, err := stdnet.NewNet()
	if err != nil {
		t.Fatal(err)
	}
	capture := &captureNet{Net: inner}
	conn, err := Net(capture).ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sc, err := capture.conn.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var got int
	if err := sc.Control(func(fd uintptr) {
		got, _ = syscall.GetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF)
	}); err != nil {
		t.Fatal(err)
	}
	if got < socketBuffer {
		t.Fatalf("SO_RCVBUF = %d，期望至少 %d", got, socketBuffer)
	}
}
