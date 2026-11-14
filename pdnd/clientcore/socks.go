package clientcore

import (
	"bufio"
	"crypto/subtle"
	"io"
	"net"
	"time"

	"github.com/aegispanel/nodeagent/core"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks/socks5"
)

func (r *Runtime) handle(n *nodeRuntime, c net.Conn) {
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReader(c)
	req, err := socks5.ReadAuthRequest(reader)
	if err != nil {
		return
	}
	accepted := false
	for _, m := range req.Methods {
		accepted = accepted || m == socks5.AuthTypeUsernamePassword
	}
	if !accepted {
		r.report(n, "local_auth_failed")
		_ = socks5.WriteAuthResponse(c, socks5.AuthResponse{Method: socks5.AuthTypeNoAcceptedMethods})
		return
	}
	if err := socks5.WriteAuthResponse(c, socks5.AuthResponse{Method: socks5.AuthTypeUsernamePassword}); err != nil {
		return
	}
	auth, err := socks5.ReadUsernamePasswordAuthRequest(reader)
	if err != nil {
		return
	}
	ok := subtle.ConstantTimeCompare([]byte(auth.Username), []byte(n.config.Username)) & subtle.ConstantTimeCompare([]byte(auth.Password), []byte(n.config.Password))
	status := socks5.UsernamePasswordStatusFailure
	if ok == 1 {
		status = socks5.UsernamePasswordStatusSuccess
	} else {
		r.report(n, "local_auth_failed")
	}
	if err := socks5.WriteUsernamePasswordAuthResponse(c, socks5.UsernamePasswordAuthResponse{Status: status}); err != nil || ok != 1 {
		return
	}
	// 使用现成地址编码器；协议头的 RSV 必须为 0。
	var head [3]byte
	if _, err := io.ReadFull(reader, head[:]); err != nil || head[0] != 5 || head[2] != 0 {
		return
	}
	dest, err := M.SocksaddrSerializer.ReadAddrPort(reader)
	if err != nil {
		_ = reply(c, socks5.ReplyCodeAddressTypeUnsupported, M.Socksaddr{})
		return
	}
	_ = c.SetDeadline(time.Time{})
	switch head[1] {
	case socks5.CommandConnect:
		if !dest.IsValid() || dest.Port == 0 {
			_ = reply(c, socks5.ReplyCodeFailure, M.Socksaddr{})
			return
		}
		remote, err := n.out.DialTCP(r.ctx, dest)
		if err != nil {
			r.reportUpstream(n, err)
			_ = reply(c, socks5.ReplyCodeFailure, M.Socksaddr{})
			return
		}
		defer remote.Close()
		// HY3 出站已确认服务端目标连接结果，才报告 SOCKS5 成功。
		if err := reply(c, 0, M.SocksaddrFromNet(c.LocalAddr())); err != nil {
			return
		}
		relay(c, reader, remote)
	case socks5.CommandUDPAssociate:
		r.udp(n, c, reader, dest)
	default:
		_ = reply(c, socks5.ReplyCodeUnsupported, M.Socksaddr{})
	}
}

func reply(c net.Conn, code byte, bind M.Socksaddr) error {
	if !bind.IsValid() {
		bind = M.ParseSocksaddr("0.0.0.0:0")
	}
	return socks5.WriteResponse(c, socks5.Response{ReplyCode: code, Bind: bind})
}

// 带缓冲读端仍交出 CloseWrite，复用已有半关闭/空闲回收，不再造转发循环。
type bufferedLocal struct {
	net.Conn
	reader io.Reader
}

func (c *bufferedLocal) Read(b []byte) (int, error) { return c.reader.Read(b) }
func (c *bufferedLocal) CloseWrite() error {
	if half, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return c.Close()
}
func relay(local net.Conn, reader io.Reader, remote net.Conn) {
	core.Relay(&bufferedLocal{Conn: local, reader: reader}, remote, core.RelayOptions{})
}
