package service

import (
	"context"
	"strings"
	"unicode/utf8"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/pkg/crypto"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/google/uuid"
)

// PurgeInfo 是「彻底删除」前给后台看的预览：账号现状、各类数据会清掉或保留多少、挡着的原因。
type PurgeInfo struct {
	Email    string
	Status   string
	Counts   map[string]int64
	Blockers []string
}

// PurgeResult 是彻底删除的结果：清掉的各类条数。
type PurgeResult struct {
	ShortID string
	Counts  map[string]int64
}

// PurgedBefore 是再次注册的账号上标出的一条「该邮箱曾被彻底删除」。
type PurgedBefore struct {
	PurgedUserID uuid.UUID
	PurgedAt     string
	Reason       string
}

// purgedEmailHMAC 是邮箱的不可逆指纹（规整后的 HMAC）：彻底删除时记下，同邮箱再注册时对照。
// 前缀与 targetHash、auditEmailHMAC 都不同，三者互相不能碰撞出同一个值。
func (s *Service) purgedEmailHMAC(email string) []byte {
	return s.keys.HMAC(crypto.InfoHMACIdentity, []byte("purged-email:"+normalizeEmail(email)))
}

// PurgePreview 彻底删除前的预览，不改任何数据。
func (s *Service) PurgePreview(ctx context.Context, userID uuid.UUID) (PurgeInfo, error) {
	p, err := principal(ctx)
	if err != nil {
		return PurgeInfo{}, err
	}
	u, ok, err := s.repo.UserByID(ctx, userID)
	if err != nil {
		return PurgeInfo{}, err
	}
	if !ok {
		return PurgeInfo{}, errs.New(errs.NotFound)
	}
	counts, err := s.repo.PurgeCounts(ctx, userID)
	if err != nil {
		return PurgeInfo{}, err
	}
	info := PurgeInfo{Email: u.Email, Status: u.Status, Counts: counts, Blockers: []string{}}
	if userID == p.UserID {
		info.Blockers = append(info.Blockers, "不能删除自己的账号")
	}
	staff, err := s.isStaff(ctx, userID)
	if err != nil {
		return PurgeInfo{}, err
	}
	if staff {
		info.Blockers = append(info.Blockers, "管理员账号不能删除，先在命令行取消管理员")
	}
	return info, nil
}

// PurgeUser 彻底删除用户：先按「注销」处理（取消待付单、停订阅、作废佣金、吊销会话、匿名化），
// 再物理清掉他名下的非账务数据（工单、流量、日志、凭据、通知、防御记录等），订单、账本、佣金、提现、礼品卡兑换、推荐关系、审计保留（去标识）。
// 记一条不可逆的邮箱指纹（同邮箱日后再注册时标出来）。不可撤销，整笔一个事务；要输入用户邮箱确认。
// 已经注销的账号也能再来一遍清除（那时邮箱已是占位值，不记指纹）。
func (s *Service) PurgeUser(ctx context.Context, userID uuid.UUID, reason, confirmEmail string) (PurgeResult, error) {
	p, err := principal(ctx)
	if err != nil {
		return PurgeResult{}, err
	}
	r, ok := cleanText(reason)
	if !ok || utf8.RuneCountInString(r) < 5 || utf8.RuneCountInString(r) > 500 {
		return PurgeResult{}, errs.Invalid(map[string]string{"reason": "请写清原因，5 到 500 个字"})
	}
	if userID == p.UserID {
		return PurgeResult{}, errs.Newf(errs.Conflict, "不能删除自己的账号")
	}

	var result PurgeResult
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		u, ok, err := s.repo.LockUser(ctx, userID)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		if !strings.EqualFold(strings.TrimSpace(confirmEmail), u.Email) {
			return errs.Invalid(map[string]string{"confirm_email": "输入的邮箱与这个账号不一致"})
		}
		wasDeleted := u.Status == StatusDeleted
		origEmail := u.Email

		if !wasDeleted {
			// 注销（同一个事务里加入）：管理员、已批准未打款的提现等拒绝都在这里报
			if _, err := s.DeleteUser(ctx, userID, "彻底删除："+r); err != nil {
				return err
			}
		}

		counts, err := s.repo.PurgeUserData(ctx, userID)
		if err != nil {
			return err
		}
		if !wasDeleted {
			if err := s.repo.InsertPurgedIdentity(ctx, s.purgedEmailHMAC(origEmail), userID, r); err != nil {
				return err
			}
		}

		data := map[string]any{"reason": r, "short_id": DeletedShortID(userID), "fingerprint_recorded": !wasDeleted}
		for k, v := range counts {
			data["purged_"+k] = v
		}
		if err := s.writeAudit(ctx, auditsvc.Event{
			Action:       ActionPurged,
			ResourceType: ResourceUser,
			ResourceID:   &userID,
			Data:         data,
		}); err != nil {
			return err
		}
		result = PurgeResult{ShortID: DeletedShortID(userID), Counts: counts}
		return nil
	})
	if err != nil {
		return PurgeResult{}, err
	}
	return result, nil
}

// markReregistered 新账号建好后调用（同一事务）：邮箱指纹与某条彻底删除记录对得上，就标成「再次注册」并写一条审计。
func (s *Service) markReregistered(ctx context.Context, userID uuid.UUID, email string) error {
	n, err := s.repo.MarkReregistered(ctx, s.purgedEmailHMAC(email), userID, s.now())
	if err != nil || n == 0 {
		return err
	}
	return s.writeAudit(ctx, auditsvc.Event{
		Action:       ActionReregistered,
		ResourceType: ResourceUser,
		ResourceID:   &userID,
		Data:         map[string]any{"matched_purges": n},
	})
}

// PurgedHistory 列出这个账号标出的「该邮箱曾被彻底删除」记录（后台用户详情显示）。
func (s *Service) PurgedHistory(ctx context.Context, userID uuid.UUID) ([]PurgedBefore, error) {
	rows, err := s.repo.PurgedBefore(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]PurgedBefore, 0, len(rows))
	for _, r := range rows {
		out = append(out, PurgedBefore{PurgedUserID: r.PurgedUserID, PurgedAt: r.PurgedAt.UTC().Format("2006-01-02T15:04:05Z"), Reason: r.Reason})
	}
	return out, nil
}
