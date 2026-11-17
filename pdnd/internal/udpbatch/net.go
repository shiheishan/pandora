package udpbatch

import (
	"net"

	"github.com/pion/transport/v5"
)

// Net 把 pion 的网络抽象包一层：ListenPacket 建出的 UDP socket 换成批量收发版本，其余方法原样。
func Net(inner transport.Net) transport.Net { return batchNet{Net: inner} }

type batchNet struct{ transport.Net }

// socketBuffer 是 ICE 的 UDP socket 收发缓冲：高延迟链路上 SCTP 一次会在途上百 KB 到 1 MiB，
// 系统默认的 200 KB 级缓冲被突发塞满就丢包，丢包让 SCTP 拥塞窗口反复塌陷（225 ms RTT 实测单流只有 10–20 Mbps）。
const socketBuffer = 4 << 20

// EnlargeBuffers 尽力放大缓冲；系统上限更小或不允许就保持原样，不当错误。
// ICE 的 socket 与节点出站的 UDP 中继 socket 都用它：中继 socket 默认约 200 KB，读协程被调度延迟几十毫秒就溢出丢包。
func EnlargeBuffers(c any) {
	if b, ok := c.(interface{ SetReadBuffer(int) error }); ok {
		_ = b.SetReadBuffer(socketBuffer)
	}
	if b, ok := c.(interface{ SetWriteBuffer(int) error }); ok {
		_ = b.SetWriteBuffer(socketBuffer)
	}
}

func (n batchNet) ListenPacket(network, address string) (net.PacketConn, error) {
	pc, err := n.Net.ListenPacket(network, address)
	if err != nil {
		return nil, err
	}
	EnlargeBuffers(pc)
	return Wrap(network, pc), nil
}

func (n batchNet) ListenUDP(network string, laddr *net.UDPAddr) (transport.UDPConn, error) {
	conn, err := n.Net.ListenUDP(network, laddr)
	if err != nil {
		return nil, err
	}
	EnlargeBuffers(conn)
	if udp, ok := conn.(*net.UDPConn); ok {
		if b, ok := Wrap(network, udp).(transport.UDPConn); ok {
			return b, nil
		}
	}
	return conn, nil
}
