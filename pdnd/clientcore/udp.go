package clientcore

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"sync"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

func (r *Runtime) udp(n *nodeRuntime, ctrl net.Conn, reader *bufio.Reader, requested M.Socksaddr) {
	peer := M.SocksaddrFromNet(ctrl.RemoteAddr())
	// 地址必须为本 TCP 对端或未指定；端口 0 时首次合法报文固定来源。
	if requested.Fqdn != "" || (requested.Addr.IsValid() && !requested.Addr.IsUnspecified() && requested.Addr.Unmap() != peer.Addr.Unmap()) {
		_ = reply(ctrl, 1, M.Socksaddr{})
		return
	}
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()
	remote, err := n.out.ListenUDP(ctx, M.Socksaddr{})
	if err != nil {
		r.reportUpstream(n, err)
		_ = reply(ctrl, 1, M.Socksaddr{})
		return
	}
	defer remote.Close()
	bind := M.SocksaddrFromNet(ctrl.LocalAddr())
	bind.Port = 0
	socket, err := net.ListenUDP("udp", bind.UDPAddr())
	if err != nil {
		_ = reply(ctrl, 1, M.Socksaddr{})
		return
	}
	defer socket.Close()
	if err := reply(ctrl, 0, M.SocksaddrFromNet(socket.LocalAddr())); err != nil {
		return
	}
	stop := sync.OnceFunc(func() { cancel(); _ = ctrl.Close(); _ = socket.Close(); _ = remote.Close() })
	defer stop()
	var mu sync.Mutex
	var source *net.UDPAddr
	done := make(chan struct{}, 3)
	go func() { defer func() { stop(); done <- struct{}{} }(); _, _ = io.Copy(io.Discard, reader) }()
	go func() {
		defer func() { stop(); done <- struct{}{} }()
		buf := make([]byte, 65535)
		for {
			_ = socket.SetReadDeadline(time.Now().Add(5 * time.Minute))
			size, addr, err := socket.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if addr.AddrPort().Addr().Unmap() != peer.Addr.Unmap() || len(buf[:size]) < 4 {
				continue
			}
			packet := buf[:size]
			if packet[0] != 0 || packet[1] != 0 || packet[2] != 0 {
				continue
			}
			rd := bytes.NewReader(packet[3:])
			dest, err := M.SocksaddrSerializer.ReadAddrPort(rd)
			if err != nil || !dest.IsValid() || dest.Port == 0 || rd.Len() > 4096 {
				continue
			}
			mu.Lock()
			if source == nil && (requested.Port == 0 || requested.Port == uint16(addr.Port)) {
				copyAddr := *addr
				source = &copyAddr
			}
			allowed := source != nil && source.String() == addr.String()
			mu.Unlock()
			if !allowed {
				continue
			}
			payload := packet[len(packet)-rd.Len():]
			if _, err := remote.WriteTo(payload, dest); err != nil {
				return
			}
		}
	}()
	go func() {
		defer func() { stop(); done <- struct{}{} }()
		buf := make([]byte, 4096)
		for {
			size, addr, err := remote.ReadFrom(buf)
			if err != nil {
				return
			}
			mu.Lock()
			target := source
			mu.Unlock()
			if target == nil {
				continue
			}
			var packet bytes.Buffer
			packet.Write([]byte{0, 0, 0})
			if err := M.SocksaddrSerializer.WriteAddrPort(&packet, M.SocksaddrFromNet(addr)); err != nil {
				continue
			}
			packet.Write(buf[:size])
			if _, err := socket.WriteToUDP(packet.Bytes(), target); err != nil {
				return
			}
		}
	}()
	for i := 0; i < 3; i++ {
		<-done
	}
}
