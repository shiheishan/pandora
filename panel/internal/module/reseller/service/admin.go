package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/reseller/model"
	"github.com/aegispanel/aegis/internal/module/reseller/repo"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 后台列表的分页上限。
const adminPageMax = 100

// ApplicationPage 是后台申请列表的一页。
type ApplicationPage struct {
	Items   []ApplicationView
	Total   int64
	Pending int64
}

// AdminApplications 列分销申请（新的在前），带申请人邮箱与待审总数。status 为空是全部。
func (s *Service) AdminApplications(ctx context.Context, status string, limit, offset int) (ApplicationPage, error) {
	if _, err := adminPrincipal(ctx); err != nil {
		return ApplicationPage{}, err
	}
	switch status {
	case "", AppPending, AppApproved, AppRejected:
	default:
		return ApplicationPage{}, errs.Invalid(map[string]string{"status": "状态只能是 pending、approved、rejected"})
	}
	rows, total, err := s.repo.Applications(ctx, repo.ApplicationFilter{Status: status, Limit: clampPage(limit), Offset: max(offset, 0)})
	if err != nil {
		return ApplicationPage{}, err
	}
	pending, err := s.repo.PendingApplications(ctx)
	if err != nil {
		return ApplicationPage{}, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, a := range rows {
		ids = append(ids, a.UserID)
	}
	emails, err := s.users.Emails(ctx, ids)
	if err != nil {
		return ApplicationPage{}, err
	}
	out := ApplicationPage{Items: make([]ApplicationView, 0, len(rows)), Total: total, Pending: pending}
	for _, a := range rows {
		v := toApplicationView(a)
		v.Email = emails[a.UserID]
		out.Items = append(out.Items, v)
	}
	return out, nil
}

// Approve 通过一条待审申请：申请改 approved，建（或恢复）分销商。
func (s *Service) Approve(ctx context.Context, id uuid.UUID) error {
	p, err := adminPrincipal(ctx)
	if err != nil {
		return err
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		a, err := s.lockPending(ctx, id)
		if err != nil {
			return err
		}
		if deleted, err := s.users.IsDeleted(ctx, a.UserID); err != nil {
			return err
		} else if deleted {
			return errs.Newf(errs.Conflict, "账号已注销")
		}
		now := s.clock()
		if ok, err := s.repo.ReviewApplication(ctx, a.ID, AppApproved, p.UserID, now, nil); err != nil {
			return err
		} else if !ok {
			return errNotPending
		}
		if err := s.repo.UpsertReseller(ctx, a.UserID, p.UserID, now); err != nil {
			return err
		}
		return s.writeAudit(ctx, ActionApproved, resourceApplication, a.ID, map[string]any{"user_id": a.UserID.String()})
	})
}

// Reject 驳回一条待审申请；原因选填（≤200 字），给申请人看。
func (s *Service) Reject(ctx context.Context, id uuid.UUID, reason string) error {
	p, err := adminPrincipal(ctx)
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > rejectMaxLen || hasControl(reason, '\n') {
		return errs.Invalid(map[string]string{"reason": "原因最多 200 个字"})
	}
	var reasonPtr *string
	if reason != "" {
		reasonPtr = &reason
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		a, err := s.lockPending(ctx, id)
		if err != nil {
			return err
		}
		if ok, err := s.repo.ReviewApplication(ctx, a.ID, AppRejected, p.UserID, s.clock(), reasonPtr); err != nil {
			return err
		} else if !ok {
			return errNotPending
		}
		return s.writeAudit(ctx, ActionRejected, resourceApplication, a.ID, map[string]any{"user_id": a.UserID.String(), "reason": reason})
	})
}

// lockPending 锁住一条申请，必须还是待审。
func (s *Service) lockPending(ctx context.Context, id uuid.UUID) (model.Application, error) {
	a, ok, err := s.repo.LockApplication(ctx, id)
	if err != nil {
		return model.Application{}, err
	}
	if !ok {
		return model.Application{}, errs.New(errs.NotFound)
	}
	if a.Status != AppPending {
		return model.Application{}, errNotPending
	}
	return a, nil
}

// ResellerView 是后台分销商列表的一行。
type ResellerView struct {
	UserID     uuid.UUID
	Email      string
	Status     string
	BrandName  string
	Note       string
	ApprovedAt time.Time
}

// ResellerPage 是后台分销商列表的一页。
type ResellerPage struct {
	Items []ResellerView
	Total int64
}

// AdminResellers 列分销商（新通过的在前），带邮箱。status 为空是全部。
func (s *Service) AdminResellers(ctx context.Context, status string, limit, offset int) (ResellerPage, error) {
	if _, err := adminPrincipal(ctx); err != nil {
		return ResellerPage{}, err
	}
	switch status {
	case "", StatusActive, StatusSuspended:
	default:
		return ResellerPage{}, errs.Invalid(map[string]string{"status": "状态只能是 active、suspended"})
	}
	rows, total, err := s.repo.Resellers(ctx, repo.ResellerFilter{Status: status, Limit: clampPage(limit), Offset: max(offset, 0)})
	if err != nil {
		return ResellerPage{}, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, m := range rows {
		ids = append(ids, m.UserID)
	}
	emails, err := s.users.Emails(ctx, ids)
	if err != nil {
		return ResellerPage{}, err
	}
	out := ResellerPage{Items: make([]ResellerView, 0, len(rows)), Total: total}
	for _, m := range rows {
		out.Items = append(out.Items, ResellerView{
			UserID: m.UserID, Email: emails[m.UserID], Status: m.Status, BrandName: m.BrandName, Note: m.Note, ApprovedAt: m.ApprovedAt,
		})
	}
	return out, nil
}

// ResellerUpdate 是后台改一位分销商：nil 的项不改。
type ResellerUpdate struct {
	Status *string
	Note   *string
}

// AdminUpdateReseller 暂停 / 恢复分销商、改后台备注；同值不写不审计。暂停后不能再开、续、换链接、销毁，已卖出的订阅照常能用。
func (s *Service) AdminUpdateReseller(ctx context.Context, userID uuid.UUID, in ResellerUpdate) error {
	if _, err := adminPrincipal(ctx); err != nil {
		return err
	}
	if in.Status != nil && *in.Status != StatusActive && *in.Status != StatusSuspended {
		return errs.Invalid(map[string]string{"status": "状态只能是 active、suspended"})
	}
	if in.Note != nil {
		n := strings.TrimSpace(*in.Note)
		if utf8.RuneCountInString(n) > noteMax || hasControl(n, '\n') {
			return errs.Invalid(map[string]string{"note": "备注最多 200 个字"})
		}
		in.Note = &n
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		m, ok, err := s.repo.Reseller(ctx, userID, true)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		cols := map[string]any{}
		if in.Status != nil && *in.Status != m.Status {
			cols["status"] = *in.Status
			if err := s.writeAudit(ctx, ActionStatusChanged, resourceUser, userID, map[string]any{"before": m.Status, "after": *in.Status}); err != nil {
				return err
			}
		}
		if in.Note != nil && *in.Note != m.Note {
			cols["note"] = *in.Note
			if err := s.writeAudit(ctx, ActionNoteChanged, resourceUser, userID, map[string]any{"before": m.Note, "after": *in.Note}); err != nil {
				return err
			}
		}
		if len(cols) == 0 {
			return nil
		}
		return s.repo.UpdateReseller(ctx, userID, cols, s.clock())
	})
}

// clampPage 把每页条数收在 1–adminPageMax（缺省 20）。
func clampPage(limit int) int {
	if limit <= 0 {
		return 20
	}
	return min(limit, adminPageMax)
}
