package service

import (
	"context"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// renewURLMax 是续费链接的长度上限（与 00255 的 CHECK 一致）。
const renewURLMax = 500

// normalizeRenewURL 校验并规整分销商的续费链接：空串 = 不显示「去续费」。
// 它是导入页上唯一能指到任意网站的分销商链接，所以只收 http(s)、有域名（不收 localhost 与 IP 这类）、不带账号口令的完整网址；
// http 是 xiaobai 12-25 放开的（有的店铺没有 https），导入页在客户打开店铺前提醒没有加密；
// 发卡站常用查询串或锚点指到商品，这两样照收。返回的 problem 非空是不合格的原因。
func normalizeRenewURL(raw string) (link, problem string) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", ""
	}
	const bad = "要填 https:// 或 http:// 开头的完整网址"
	if strings.ContainsAny(v, "\"'<>\\`") || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", bad
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Opaque != "" || u.User != nil || !domainHost(u.Hostname()) {
		return "", bad
	}
	u.Host = strings.ToLower(u.Host)
	// 规整后再量：中文路径会转成百分号编码、变长，超了库里的 CHECK 会报 500
	if link = u.String(); utf8.RuneCountInString(link) > renewURLMax {
		return "", "网址太长，最多 500 个字符"
	}
	return link, ""
}

// domainHost 判断主机名是不是域名：至少两段、每段非空，最后一段不是纯数字（挡住 IPv4）；IPv6 没有点，也过不了。
func domainHost(host string) bool {
	parts := strings.Split(host, ".")
	if len(parts) < 2 || strings.Contains(host, ":") {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
	}
	return strings.Trim(parts[len(parts)-1], "0123456789") != ""
}

// SetRenewURL 是分销商改自己的续费链接（他卖出的订阅的导入页上「去续费」打开的店铺页；空串 = 不显示）。
// 暂停中不能改（403），理由同 SetTelegram：后台可能刚清掉一条不合适的。
func (s *Service) SetRenewURL(ctx context.Context, raw string) error {
	p, err := principal(ctx)
	if err != nil {
		return err
	}
	link, problem := normalizeRenewURL(raw)
	if problem != "" {
		return errs.Invalid(map[string]string{"renew_url": problem})
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		m, ok, err := s.repo.Reseller(ctx, p.UserID, true)
		if err != nil {
			return err
		}
		if !ok {
			return errNotReseller
		}
		if m.Status != StatusActive {
			return errSuspended
		}
		if m.RenewURL == link {
			return nil
		}
		if err := s.repo.UpdateReseller(ctx, p.UserID, map[string]any{"renew_url": link}, s.clock()); err != nil {
			return err
		}
		return s.writeAudit(ctx, ActionRenewURLChanged, resourceUser, p.UserID, map[string]any{"before": m.RenewURL, "after": link})
	})
}
