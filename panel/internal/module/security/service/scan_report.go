package service

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"

	plog "github.com/aegispanel/aegis/internal/pkg/log"
	"go.uber.org/zap"
)

// 订阅扫描预警（2026-11-26，用户「国内平台订阅泄露预警，之前订阅网关都有」，逐条发、像旧网关）：
// 带有效令牌的订阅拉取，UA 是聊天 / 社交软件的链接预览（有人把订阅链接贴进了聊天），
// 或是脚本、命令行工具、爬虫这类非常规客户端时，给告警中心与管理员群组发一条预警：
// 分类、平台、账号（邮箱打码、用户 id）、来源 IP 与归属、处置、令牌指纹、UA、北京时间。
// 2026-11-29 用户定「拒绝 + 预警」：链接预览在 Check 里以 link_preview 直接拒收（伪装 404，不返回订阅内容），预警照发；
// 脚本类仍只报告、不拦（UA 可伪造，常规客户端也可能被误认）。预警开关沿用拦截报告的 guard_settings.block_report（同一个「订阅防御报告」）。
// 同一令牌 + 同一类别 + 同一平台 scanReportDedup 内只报一次（旧网关是每次都发，这里加短窗口防刷屏）。
// 热路径只做 UA 匹配与非阻塞入队，与拦截报告共用一条队列与后台循环；令牌无效的（扫描器随机令牌）查不到订阅就丢，不占去重键。

const scanReportDedup = time.Hour

const (
	scanReasonPreview = "scan_preview"
	scanReasonScript  = "scan_script"
)

// noteScanHit 在 Check 出结果时调（订阅范围、带令牌、开关打开、UA 属于预览或脚本才入队）。
// 已经由名单类原因拦下的由拦截报告负责，这里不重复报。
func (s *Service) noteScanHit(snap *snapshot, scope, decision, reason, ip, ua, hash string) {
	if !snap.blockReport || scope != ScopeSubscription || hash == "" {
		return
	}
	if decision == DecisionBlock && blockReportReasons[reason] {
		return
	}
	kind, channel := classifyScanUA(ua)
	if kind == uaOther {
		return
	}
	rs := scanReasonPreview
	if kind == uaScript {
		rs = scanReasonScript
	}
	if len(ua) > maxUALen {
		ua = ua[:maxUALen]
	}
	select {
	case s.blockHits <- blockHit{hash: hash, ip: ip, ua: ua, reason: rs, at: s.clock(), decision: decision, channel: channel}:
	default:
	}
}

// reportScan 查命中背后的订阅，能用就去重后发预警。
func (s *Service) reportScan(ctx context.Context, h blockHit) error {
	key := "guard:srep:" + h.hash[:16] + ":" + h.reason + ":" + h.channel
	if s.redis != nil {
		if n, err := s.redis.Exists(ctx, key).Result(); err != nil || n > 0 {
			return err
		}
	}
	sub, ok, err := s.blockedSubs.BlockedTokenOwner(ctx, h.hash)
	if err != nil || !ok {
		return err
	}
	if s.redis != nil {
		first, err := s.redis.SetNX(ctx, key, 1, scanReportDedup).Result()
		if err != nil || !first {
			return err
		}
	}
	in := scanReportInput{hit: h, userID: sub.UserID}
	if s.dir != nil {
		if m, err := s.dir.Emails(ctx, []uuid.UUID{sub.UserID}); err == nil {
			in.email = m[sub.UserID]
		}
	}
	if addr, err := netip.ParseAddr(h.ip); err == nil {
		addr = addr.Unmap()
		if s.class != nil {
			in.netText = sourceText(s.class.ClassifySource(ctx, addr), "")
		}
		if s.geo != nil {
			in.geo = s.geo.Lookup(addr).Display
		}
	}
	if _, err := s.alerter.NotifyAdminsDefense(ctx, scanReportAlert(in)); err != nil {
		plog.From(ctx).Warn("订阅扫描预警发送失败", zap.String("reason", h.reason), zap.Error(err))
		return err
	}
	return nil
}

type scanReportInput struct {
	hit     blockHit
	userID  uuid.UUID
	email   string
	geo     string
	netText string
}

// scanReportAlert 把事实写成一条告警（纯函数）。字段口径同旧订阅网关：分类、渠道、邮箱、IP、判定原因、处置、令牌指纹、UA、用户 id、时间。
func scanReportAlert(in scanReportInput) Alert {
	preview := in.hit.reason == scanReasonPreview
	category, title, why := "订阅扫描", "订阅扫描：非常规客户端拉取订阅", "检测到有人用脚本 / 非常规客户端拉取订阅"
	advice := "确认是不是用户本人在排查或自己写的脚本；订阅被转卖或批量抓取的话，给用户换链接。"
	if preview {
		category = "链接预览"
		title = "订阅扫描：" + in.hit.channel + "抓取了订阅链接"
		why = in.hit.channel + " 链接预览抓取了订阅链接（有人把链接发进了聊天）"
		advice = "用户把订阅链接贴进了聊天软件，预览抓取已被拒收、没拿到订阅内容，但链接已经外传；提醒用户别转发订阅，必要时给用户换链接。"
	}
	status := "已放行，订阅内容已返回"
	if in.hit.decision == DecisionBlock {
		status = "已拒绝，没有返回订阅内容"
	}
	where := strings.TrimSpace(strings.Join(nonEmpty(in.geo, in.netText), " · "))
	var b strings.Builder
	fmt.Fprintf(&b, "分类：%s。渠道：%s。判定原因：%s。状态：%s。", category, orDash(in.hit.channel), why, status)
	fmt.Fprintf(&b, "账号 %s（用户 %s）。来源 %s", maskEmail(in.email), in.userID, in.hit.ip)
	if where != "" {
		b.WriteString("（" + where + "）")
	}
	fmt.Fprintf(&b, "。令牌指纹 %s。客户端 %s。时间 %s。", in.hit.hash[:12], orDash(clipUA(in.hit.ua)),
		in.hit.at.In(beijing).Format("2006-01-02 15:04:05"))
	return Alert{
		Key:      "guard-ua:" + in.hit.hash[:16] + ":" + in.hit.reason + ":" + in.hit.channel + ":" + in.hit.at.In(beijing).Format("20060102T15"),
		Title:    title,
		Server:   category,
		Detail:   b.String(),
		Advice:   advice,
		Severity: AlertWarn,
		Trace:    "account=" + in.userID.String(),
	}
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
