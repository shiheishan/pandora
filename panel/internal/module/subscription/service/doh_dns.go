package service

// 私有 DoH 的 DNS 报文处理：只回 A 记录，其余按「没有这条数据」答；纯函数，不碰库与网络。

import (
	"errors"
	"net/netip"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

// dohTTL 是 A 记录的缓存秒数：客户端按它复用解析结果，也决定改入口 IP 后多久生效。
// 取 600 秒：大于内置模板自动选择的测速间隔（300 秒），测速时解析结果总是热的，延迟数字里不带 DoH 往返。
const dohTTL = 600

// ErrBadDNS 是 DoH 收到的 DNS 报文不合法（handler 回 400）。
var ErrBadDNS = errors.New("subscription: DNS 报文不合法")

// answerCover 用 byName（小写域名、不带结尾点 → 入口 IPv4）回答一条 DNS 查询。
// 名字不在表里回 NXDOMAIN；在表里但类型不是 A（AAAA 等）回空答案 NOERROR；报文不合法返回错误。
func answerCover(msg []byte, byName map[string]netip.Addr) ([]byte, error) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil || h.Response || h.OpCode != 0 {
		return nil, ErrBadDNS
	}
	q, err := p.Question()
	if err != nil {
		return nil, ErrBadDNS
	}
	// 只收一个问题：多问题的报文在公共解析器里不常见，当脏数据拒绝
	if _, err := p.Question(); !errors.Is(err, dnsmessage.ErrSectionDone) {
		return nil, ErrBadDNS
	}
	name := strings.ToLower(strings.TrimSuffix(q.Name.String(), "."))
	addr, known := byName[name]

	hdr := dnsmessage.Header{ID: h.ID, Response: true, RecursionDesired: h.RecursionDesired, RecursionAvailable: true}
	if !known {
		hdr.RCode = dnsmessage.RCodeNameError
	}
	b := dnsmessage.NewBuilder(make([]byte, 0, 96), hdr)
	b.EnableCompression()
	if err := b.StartQuestions(); err != nil {
		return nil, err
	}
	if err := b.Question(q); err != nil {
		return nil, err
	}
	if known && q.Type == dnsmessage.TypeA && q.Class == dnsmessage.ClassINET {
		if err := b.StartAnswers(); err != nil {
			return nil, err
		}
		err := b.AResource(
			dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: dohTTL},
			dnsmessage.AResource{A: addr.As4()},
		)
		if err != nil {
			return nil, err
		}
	}
	return b.Finish()
}
