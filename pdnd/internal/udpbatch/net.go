package udpbatch

import (
	"net"

	"github.com/pion/transport/v5"
)

// Net 把 pion 的网络抽象包一层：ListenPacket 建出的 UDP socket 换成批量收发版本，其余方法原样。
func Net(inner transport.Net) transport.Net { return batchNet{Net: inner} }

type batchNet struct{ transport.Net }

func (n batchNet) ListenPacket(network, address string) (net.PacketConn, error) {
	pc, err := n.Net.ListenPacket(network, address)
	if err != nil {
		return nil, err
	}
	return Wrap(network, pc), nil
}
