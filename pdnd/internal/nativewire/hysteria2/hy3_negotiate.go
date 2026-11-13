package hysteria2

import (
	"net/http"
	"strings"

	"github.com/aegispanel/nodeagent/hy3wire"
)

// negotiateHY3 在认证成功、写响应头之前按生效能力位（客户端 ∩ 服务端）装好这条
// 连接的 fec / mp / portpool，并把各自的参数写进响应头（Pandora 改动，上游没有）。
// 只在认证 goroutine 里调一次，之后 loopMessages 才起，字段不用加锁。
func (s *serverSession[U]) negotiateHY3(resp, req http.Header, effective hy3wire.Capability) error {
	if effective.Has(hy3wire.CapFEC) {
		// 组大小由客户端要（它知道自己这边丢不丢包）；两个方向用同一个 k。
		k := hy3wire.ParseFECParam(req.Get(hy3wire.HeaderFEC))
		conn := s.quicConn
		s.link.fec = hy3wire.NewFECEncoder(k, conn.SendDatagram)
		s.fecDec = &hy3wire.FECDecoder{}
		resp.Set(hy3wire.HeaderFEC, hy3wire.FormatFECParam(k))
	}
	if effective.Has(hy3wire.CapPortPool) && len(s.portPool) > 0 {
		// 同一用户（口令）在同一节点进程里每次拿到同一组端口。
		key := req.Get("Hysteria-Auth")
		ports := hy3wire.PickPorts(s.portPoolSecret, key, s.portPool, hy3wire.PortPoolSize)
		resp.Set(hy3wire.HeaderPortPool, hy3wire.FormatPortPool(ports, s.portPoolInterval))
	}
	if effective.Has(hy3wire.CapMultipath) {
		redundant := strings.EqualFold(strings.TrimSpace(req.Get(hy3wire.HeaderMP)), hy3wire.MPRedundant)
		group, err := s.mpGroups.join(s, strings.TrimSpace(req.Get(hy3wire.HeaderJoin)), redundant)
		if err != nil {
			return err
		}
		s.mp = group
		s.udp = group.udp
		resp.Set(hy3wire.HeaderSession, group.token)
		if group.redundant {
			resp.Set(hy3wire.HeaderMP, hy3wire.MPRedundant)
		}
	}
	return nil
}
