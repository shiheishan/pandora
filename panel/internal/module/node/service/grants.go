package service

// 独立节点授权（node_grants）：把某个节点单独授权给某个用户，只出现在他的订阅里、只放行他连这个节点。
// 授权不看池与用户组；用户仍须有生效订阅（订阅拉取与名单都先判订阅，授权只是在套餐线路之外并上这几个节点）。
// 同一个节点可授权给多个用户（不限人数）；流量照常记在用户自己的订阅上（并入套餐流量，不另设额度）。

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/node/model"
	"github.com/aegispanel/aegis/internal/module/node/repo"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 授权状态与来源（库里 node_grants 的 CHECK 同口径）。
const (
	GrantActive  = "active"
	GrantRevoked = "revoked"
	GrantExpired = "expired"

	GrantSourceAdmin = "admin"
	GrantSourceOrder = "order"
)

const grantNoteMax = 200

// Grant 是后台看到的一条独立节点授权。
type Grant struct {
	ID        uuid.UUID
	NodeID    uuid.UUID
	NodeName  string
	UserID    uuid.UUID
	UserEmail string
	// SubscriptionID 是节点绑定的那一份订阅；为空 = 还没绑（不服务）
	SubscriptionID *uuid.UUID
	Source         string
	Status         string
	// Effective 为真表示此刻真的生效：状态有效且没过期（到期但周期任务还没翻状态的不算）
	Effective bool
	ExpiresAt *time.Time
	Note      string
	CreatedBy *uuid.UUID
	CreatedAt time.Time
	RevokedAt *time.Time
}

// GrantInput 是新增授权的入参。ExpiresAt 为 nil 表示长期有效；备注最多 200 字。
// SubscriptionID 是绑哪一份订阅（必须是这个用户的）；为空时绑他当前合格的那份，一份都没有就先不绑（不服务，等用户或管理员绑定）。
type GrantInput struct {
	NodeID         uuid.UUID
	UserID         uuid.UUID
	SubscriptionID *uuid.UUID
	ExpiresAt      *time.Time
	Note           string
}

// GrantPatch 是改授权的入参：只改传了的项。ClearExpiry 为真把到期时间清成长期有效；SubscriptionID 非空是改绑到这一份。
type GrantPatch struct {
	ExpiresAt      *time.Time
	ClearExpiry    bool
	Note           *string
	SubscriptionID *uuid.UUID
}

func (s *Service) grantView(row repo.GrantRow, emails map[uuid.UUID]string, now time.Time) Grant {
	g := row.NodeGrant
	eff := g.Status == GrantActive && (g.ExpiresAt == nil || g.ExpiresAt.After(now))
	return Grant{
		ID: g.ID, NodeID: g.NodeID, NodeName: row.NodeName, UserID: g.UserID, UserEmail: emails[g.UserID],
		SubscriptionID: g.SubscriptionID, Source: g.Source, Status: g.Status, Effective: eff, ExpiresAt: g.ExpiresAt, Note: g.Note,
		CreatedBy: g.CreatedBy, CreatedAt: g.CreatedAt, RevokedAt: g.RevokedAt,
	}
}

func (s *Service) grantViews(ctx context.Context, rows []repo.GrantRow) ([]Grant, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.UserID)
	}
	slices.SortFunc(ids, compareUUID)
	ids = slices.Compact(ids)
	emails := map[uuid.UUID]string{}
	if s.devUsers != nil && len(ids) > 0 {
		var err error
		if emails, err = s.devUsers.Emails(ctx, ids); err != nil {
			return nil, err
		}
	}
	now := s.now()
	out := make([]Grant, len(rows))
	for i, r := range rows {
		out[i] = s.grantView(r, emails, now)
	}
	return out, nil
}

// ListUserGrants 列出一个用户的全部独立节点授权（含收回、到期的），新的在前。
func (s *Service) ListUserGrants(ctx context.Context, userID uuid.UUID) ([]Grant, error) {
	rows, err := s.repo.ListGrantsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.grantViews(ctx, rows)
}

// ListNodeGrants 列出一个节点的全部授权（含收回、到期的），新的在前。节点不存在回 NotFound。
func (s *Service) ListNodeGrants(ctx context.Context, nodeID uuid.UUID) ([]Grant, error) {
	if _, ok, err := s.repo.NodeByID(ctx, nodeID, false); err != nil {
		return nil, err
	} else if !ok {
		return nil, errs.New(errs.NotFound)
	}
	rows, err := s.repo.ListGrantsByNode(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	return s.grantViews(ctx, rows)
}

func checkGrantNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > grantNoteMax {
		return "", inventoryInvalid("note", "备注最多 200 个字")
	}
	return note, nil
}

func (s *Service) checkGrantExpiry(t *time.Time) error {
	if t != nil && !t.After(s.now()) {
		return inventoryInvalid("expires_at", "到期时间要晚于现在")
	}
	return nil
}

// CreateGrant 把一个节点授权给一个用户，写审计，提交后推进名单纪元（订阅线路缓存随之清掉）。
// 节点不存在或已删除回 NotFound；用户不存在回校验错误；同一（节点, 用户）已有有效授权回 Conflict。
func (s *Service) CreateGrant(ctx context.Context, in GrantInput) (Grant, error) {
	note, err := checkGrantNote(in.Note)
	if err != nil {
		return Grant{}, err
	}
	if err := s.checkGrantExpiry(in.ExpiresAt); err != nil {
		return Grant{}, err
	}
	if s.devUsers == nil {
		return Grant{}, errDeliveryPortMissing
	}
	emails, err := s.devUsers.Emails(ctx, []uuid.UUID{in.UserID})
	if err != nil {
		return Grant{}, err
	}
	if _, ok := emails[in.UserID]; !ok {
		return Grant{}, inventoryInvalid("user_id", "用户不存在")
	}
	if err := s.checkAdminBind(ctx, in.UserID, in.SubscriptionID); err != nil {
		return Grant{}, err
	}
	var out Grant
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		node, ok, err := s.repo.NodeByID(ctx, in.NodeID, false)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		subID := in.SubscriptionID
		if subID == nil {
			// 没指定就绑他当前合格的那份；一份都没有先不绑（不服务），之后用户买了套餐自己绑或管理员来绑
			targets, err := s.bindTargetsFor(ctx, in.UserID, in.NodeID)
			if err != nil {
				return err
			}
			if len(targets) > 0 {
				subID = &targets[0].ID
			}
		}
		g := &model.NodeGrant{
			NodeID: in.NodeID, UserID: in.UserID, SubscriptionID: subID, Source: GrantSourceAdmin, Status: GrantActive,
			ExpiresAt: in.ExpiresAt, Note: note, CreatedBy: actorID(ctx),
		}
		if err := s.repo.InsertGrant(ctx, g); err != nil {
			return grantMapDBErr(err)
		}
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action:       "node.grant_create",
			ResourceType: "user",
			ResourceID:   &in.UserID,
			Data:         grantAuditData(g, node.Name),
		}); err != nil {
			return err
		}
		s.MarkUsersChanged(ctx)
		out = s.grantView(repo.GrantRow{NodeGrant: *g, NodeName: displayOrName(node)}, emails, s.now())
		return nil
	})
	return out, err
}

// UpdateGrant 改一条有效授权的到期时间与备注。已收回或已到期的授权不能改（要重新授权）。
func (s *Service) UpdateGrant(ctx context.Context, id uuid.UUID, p GrantPatch) (Grant, error) {
	if p.ExpiresAt != nil && p.ClearExpiry {
		return Grant{}, inventoryInvalid("expires_at", "到期时间与长期有效不能同时给")
	}
	if err := s.checkGrantExpiry(p.ExpiresAt); err != nil {
		return Grant{}, err
	}
	var note string
	if p.Note != nil {
		var err error
		if note, err = checkGrantNote(*p.Note); err != nil {
			return Grant{}, err
		}
	}
	var out Grant
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		g, ok, err := s.repo.LockGrant(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		if g.Status != GrantActive || (g.ExpiresAt != nil && !g.ExpiresAt.After(s.now())) {
			return errs.Newf(errs.Conflict, "这条授权已收回或已到期，要重新授权")
		}
		if p.SubscriptionID != nil {
			if g.SubscriptionID == nil || *g.SubscriptionID != *p.SubscriptionID {
				if err := s.checkAdminBind(ctx, g.UserID, p.SubscriptionID); err != nil {
					return err
				}
				if err := s.rebindLocked(ctx, g, *p.SubscriptionID, "node.grant_rebind"); err != nil {
					return err
				}
				g.SubscriptionID = p.SubscriptionID
			}
			// 只改放哪一份（含放到已在的那份）：到这里就完了
			if p.ExpiresAt == nil && !p.ClearExpiry && p.Note == nil {
				return s.grantOut(ctx, g, id, &out)
			}
		}
		before := grantAuditData(&g, "")
		fields := map[string]any{}
		switch {
		case p.ExpiresAt != nil:
			fields["expires_at"] = *p.ExpiresAt
			g.ExpiresAt = p.ExpiresAt
		case p.ClearExpiry:
			fields["expires_at"] = nil
			g.ExpiresAt = nil
		}
		if p.Note != nil {
			fields["note"] = note
			g.Note = note
		}
		if len(fields) == 0 {
			return inventoryInvalid("expires_at", "没有要改的内容")
		}
		if err := s.repo.UpdateGrantFields(ctx, id, fields); err != nil {
			return grantMapDBErr(err)
		}
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action:       "node.grant_update",
			ResourceType: "user",
			ResourceID:   &g.UserID,
			Data:         map[string]any{"before": before, "after": grantAuditData(&g, "")},
		}); err != nil {
			return err
		}
		s.MarkUsersChanged(ctx)
		return s.grantOut(ctx, g, id, &out)
	})
	return out, err
}

// grantOut 读回这条授权的后台视图。
func (s *Service) grantOut(ctx context.Context, g model.NodeGrant, id uuid.UUID, out *Grant) error {
	rows, err := s.repo.ListGrantsByUser(ctx, g.UserID)
	if err != nil {
		return err
	}
	views, err := s.grantViews(ctx, rows)
	if err != nil {
		return err
	}
	for _, v := range views {
		if v.ID == id {
			*out = v
		}
	}
	return nil
}

// RevokeGrant 收回一条授权：立刻不再放行、订阅里也不再出现。已收回、已到期的回 Conflict。
func (s *Service) RevokeGrant(ctx context.Context, id uuid.UUID) error {
	return s.tx.Do(ctx, func(ctx context.Context) error {
		g, ok, err := s.repo.LockGrant(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		done, err := s.repo.RevokeGrant(ctx, id, s.now())
		if err != nil {
			return err
		}
		if !done {
			return errs.Newf(errs.Conflict, "这条授权已经收回或已到期")
		}
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action:       "node.grant_revoke",
			ResourceType: "user",
			ResourceID:   &g.UserID,
			Data:         grantAuditData(&g, ""),
		}); err != nil {
			return err
		}
		s.MarkUsersChanged(ctx)
		return nil
	})
}

// ExpireGrants 把到期的有效授权翻成 expired；翻了就推进名单纪元（周期任务每分钟调一次）。返回翻了多少条。
func (s *Service) ExpireGrants(ctx context.Context) (int64, error) {
	n, err := s.repo.ExpireDueGrants(ctx, s.now())
	if err != nil || n == 0 {
		return n, err
	}
	return n, s.bumpErr(ctx, UsersEpochKey, "users")
}

func grantAuditData(g *model.NodeGrant, nodeName string) map[string]any {
	d := map[string]any{"grant_id": g.ID.String(), "node_id": g.NodeID.String(), "user_id": g.UserID.String(), "note": g.Note}
	if nodeName != "" {
		d["node_name"] = nodeName
	}
	if g.ExpiresAt != nil {
		d["expires_at"] = g.ExpiresAt.UTC().Format(time.RFC3339)
	} else {
		d["expires_at"] = nil
	}
	return d
}

func displayOrName(n model.Node) string {
	if n.DisplayName != nil && *n.DisplayName != "" {
		return *n.DisplayName
	}
	return n.Name
}

func grantMapDBErr(err error) error {
	switch {
	case errors.Is(err, repo.ErrGrantExists):
		return errs.Newf(errs.Conflict, "这个用户已经有这个节点的有效授权")
	case errors.Is(err, repo.ErrGrantCheck):
		return errs.Newf(errs.ValidationFailed, "授权数据不合法")
	}
	return err
}
