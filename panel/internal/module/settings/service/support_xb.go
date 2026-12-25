package service

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/aegispanel/aegis/internal/pkg/errs"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
	"go.uber.org/zap"
)

const (
	keySupportWaitForReply   = "support.wait_for_reply"   // bool，缺省 false：用户须等客服回复后才能再发
	keySupportMaxOpenTickets = "support.max_open_tickets" // int，缺省 5，1–50：每人同时打开（未解决）的工单上限
	keySupportFormNotice     = "support.form_notice"      // string，缺省空：用户端新建工单表单顶部的自查提示，空则不显示
	keySupportAutoReply      = "support.auto_reply"       // string，缺省空：新工单提交后自动回一条的文字，空则不回

	// 自动关闭固定 3 天没有新消息（support service 的 AutoCloseAfter，用户 2026-11-20 定），不再有开关与时长；
	// 库里残留的 support.auto_close_enabled / support.auto_close_hours 不再读写。

	auditSupportChanged = "settings.support_updated"
	// DefaultSupportMaxOpenTickets 是每人同时打开的工单上限缺省值。
	DefaultSupportMaxOpenTickets = 5
	// SupportMaxOpenTicketsLimit 是同时打开工单上限的可选范围上界。
	SupportMaxOpenTicketsLimit = 50
	// SupportFormNoticeMax 是新建工单页提示的字符数上限。
	SupportFormNoticeMax = 1000
	// SupportAutoReplyMax 是新工单自动回复的字符数上限。
	SupportAutoReplyMax = 1000
)

var supportKeys = []string{keySupportWaitForReply, keySupportMaxOpenTickets, keySupportFormNotice, keySupportAutoReply}

// SupportRules 是工单规则（Xboard 补齐），缺省都关。
type SupportRules struct {
	WaitForReply   bool
	MaxOpenTickets int // 每人同时打开的工单上限（1–50，缺省 5）
	// FormNotice 是用户端新建工单表单顶部的提示（纯文本，可多行；首行作标题）。空串不显示。
	// 用来在用户提交前提醒常见自查项（如网络环境、客户端版本、更新订阅），减少能自己解决的工单。
	FormNotice string
	// AutoReply 是每张新工单提交后系统自动回的一条（纯文本，可多行）。空串不回。
	AutoReply string
}

// SupportRulesUpdate 是一次保存的输入：开关与上限整份写；FormNotice、AutoReply 为 nil 表示保留库里的原值
// （旧版后台页面不认识这两个字段，保存时不能把它们清掉），传空串表示不显示、不回。
type SupportRulesUpdate struct {
	WaitForReply   bool
	MaxOpenTickets int
	FormNotice     *string
	AutoReply      *string
}

// SupportRules 读取工单规则。
func (s *Service) SupportRules(ctx context.Context) (SupportRules, error) {
	vals, err := s.store.Values(ctx, supportKeys)
	if err != nil {
		return SupportRules{}, err
	}
	return decodeSupportRules(ctx, vals), nil
}

// ValidateSupportRules 校验：同时打开的工单上限在 1–SupportMaxOpenTicketsLimit。
func ValidateSupportRules(v SupportRules) error {
	fields := map[string]string{}
	if v.MaxOpenTickets < 1 || v.MaxOpenTickets > SupportMaxOpenTicketsLimit {
		fields["max_open_tickets"] = "同时打开的工单上限要在 1 到 50 之间"
	}
	if utf8.RuneCountInString(v.FormNotice) > SupportFormNoticeMax {
		fields["form_notice"] = fmt.Sprintf("工单页提示最多 %d 个字", SupportFormNoticeMax)
	} else if hasControlExceptNewline(v.FormNotice) {
		// 存在 jsonb 里，PG 不收 NUL：在这里拦成 422，别等写库变 500
		fields["form_notice"] = "工单页提示不能包含控制字符"
	}
	if utf8.RuneCountInString(v.AutoReply) > SupportAutoReplyMax {
		fields["auto_reply"] = fmt.Sprintf("自动回复最多 %d 个字", SupportAutoReplyMax)
	} else if hasControlExceptNewline(v.AutoReply) {
		fields["auto_reply"] = "自动回复不能包含控制字符"
	}
	if len(fields) > 0 {
		return errs.Invalid(fields)
	}
	return nil
}

// SetSupportRules 在锁住本组各行的事务里写入工单规则；FormNotice、AutoReply 不传时在同一事务里沿用原值，
// 两个管理员同时保存也不会用旧值盖掉刚改的文字。有改动才写 settings.support_updated 审计。
func (s *Service) SetSupportRules(ctx context.Context, u SupportRulesUpdate) error {
	v := SupportRules{WaitForReply: u.WaitForReply, MaxOpenTickets: u.MaxOpenTickets}
	if u.FormNotice != nil {
		v.FormNotice = normalizeMultiline(*u.FormNotice)
	}
	if u.AutoReply != nil {
		v.AutoReply = normalizeMultiline(*u.AutoReply)
	}
	if err := ValidateSupportRules(v); err != nil {
		return err
	}

	return s.tx.Do(ctx, func(ctx context.Context) error {
		vals, err := s.store.LockValues(ctx, supportKeys)
		if err != nil {
			return err
		}
		old := decodeSupportRules(ctx, vals)
		if u.FormNotice == nil {
			v.FormNotice = old.FormNotice
		}
		if u.AutoReply == nil {
			v.AutoReply = old.AutoReply
		}
		changes, b, a := diff(supportMap(old), supportMap(v))
		if len(changes) == 0 {
			return nil
		}
		if err := s.writeChanges(ctx, changes); err != nil {
			return err
		}
		return s.writeAudit(ctx, auditSupportChanged, auditResourceSettings, map[string]any{
			"group":  "support",
			"before": b,
			"after":  a,
		})
	})
}

func decodeSupportRules(ctx context.Context, vals map[string]json.RawMessage) SupportRules {
	wait := decodeSupportItem(ctx, vals, keySupportWaitForReply, false, func(b bool) bool { return true })
	maxOpen := decodeSupportItem(ctx, vals, keySupportMaxOpenTickets, DefaultSupportMaxOpenTickets, func(n int) bool {
		return n >= 1 && n <= SupportMaxOpenTicketsLimit
	})
	notice := decodeSupportItem(ctx, vals, keySupportFormNotice, "", func(s string) bool {
		return utf8.RuneCountInString(s) <= SupportFormNoticeMax
	})
	autoReply := decodeSupportItem(ctx, vals, keySupportAutoReply, "", func(s string) bool {
		return utf8.RuneCountInString(s) <= SupportAutoReplyMax
	})
	return SupportRules{WaitForReply: wait, MaxOpenTickets: maxOpen, FormNotice: notice, AutoReply: autoReply}
}

func decodeSupportItem[T any](ctx context.Context, vals map[string]json.RawMessage, key string, def T, ok func(T) bool) T {
	raw, exists := vals[key]
	if !exists || len(raw) == 0 {
		return def
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		plog.From(ctx).Warn("工单规则设置的值非法，按缺省值", zap.String("key", key))
		return def
	}
	if !ok(v) {
		plog.From(ctx).Warn("工单规则设置的值非法，按缺省值", zap.String("key", key))
		return def
	}
	return v
}

func supportMap(v SupportRules) map[string]any {
	return map[string]any{
		keySupportWaitForReply:   v.WaitForReply,
		keySupportMaxOpenTickets: v.MaxOpenTickets,
		keySupportFormNotice:     v.FormNotice,
		keySupportAutoReply:      v.AutoReply,
	}
}
