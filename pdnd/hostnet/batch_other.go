//go:build !linux

package hostnet

import "net"

// wrapBatch 在非 Linux 平台原样返回：没有 sendmmsg/recvmmsg。
func wrapBatch(_ string, pc net.PacketConn) net.PacketConn { return pc }
