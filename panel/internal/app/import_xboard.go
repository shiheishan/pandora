package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/spf13/cobra"

	identitysvc "github.com/aegispanel/aegis/internal/module/identity/service"
	ledgersvc "github.com/aegispanel/aegis/internal/module/ledger/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// importTimeout 是一次迁入的总时限：几千个账号在同一个事务里写完。
const importTimeout = 30 * time.Minute

// noExpiryGrantYears 是七七云里订阅套餐却没有到期时间的用户，迁入时从导入日起给的年数（用户 11-04 定两年）。
const noExpiryGrantYears = 2

// errImportDryRun 让演练的事务回滚；它不是失败。
var errImportDryRun = errors.New("import-xboard: 演练，回滚")

// xbUser 是 Xboard 用户导出的一行（NDJSON，只读导出脚本生成）。金额单位是分，流量单位是字节，时间是 unix 秒。
type xbUser struct {
	ID                int64   `json:"id"`
	Email             string  `json:"email"`
	Password          string  `json:"password"`
	Balance           int64   `json:"balance"`
	CommissionBalance int64   `json:"commission_balance"`
	InviteUserID      *int64  `json:"invite_user_id"`
	Banned            int     `json:"banned"`
	IsAdmin           int     `json:"is_admin"`
	IsStaff           int     `json:"is_staff"`
	Token             string  `json:"token"`
	PlanID            *int64  `json:"plan_id"`
	TransferEnable    int64   `json:"transfer_enable"`
	U                 int64   `json:"u"`
	D                 int64   `json:"d"`
	ExpiredAt         *int64  `json:"expired_at"`
	NextResetAt       *int64  `json:"next_reset_at"`
	LastLoginAt       *int64  `json:"last_login_at"`
	CreatedAt         int64   `json:"created_at"`
	Remarks           *string `json:"remarks"`
}

// importReport 是一次迁入（或演练）的汇总，不含邮箱等个人信息。
type importReport struct {
	Users, Existing, StaffSkipped, Invalid int
	Subscriptions, ExpiredSubs, Permanent  int
	// GrantedExpiry 是订阅套餐却没有到期时间、按约定补了到期（导入日起 noExpiryGrantYears 年）的 Xboard 用户 id
	GrantedExpiry []int64
	// AddedSubs 是补订阅模式下给已有账号新建的订阅数
	AddedSubs                     int
	Balances                      int
	BalanceCents, CommissionCents int64
	Referrers, ReferrerMissing    int
	// fresh 是本次新建的账号（只有它们补邀请关系，已迁账号的邀请关系不再动）
	fresh map[int64]bool
}

type planRef struct {
	id      uuid.UUID
	version uuid.UUID
}

func newImportXboardCmd(configPath *string) *cobra.Command {
	var file, planMap string
	var apply, accountsOnly bool
	cmd := &cobra.Command{
		Use:   "import-xboard",
		Short: "把 Xboard 导出的用户迁入（默认只演练：全部做完再回滚；--apply 才提交）",
		RunE: func(c *cobra.Command, _ []string) error {
			if file == "" || planMap == "" {
				return errors.New("--file 与 --plan-map 必填")
			}
			users, err := readXbUsers(file)
			if err != nil {
				return err
			}
			plans, err := readPlanMap(planMap)
			if err != nil {
				return err
			}
			return withServicesFor(c.Context(), *configPath, importTimeout, func(ctx context.Context, svc *services) error {
				rep, err := runXbImport(ctx, svc, users, plans, apply, accountsOnly)
				printImportReport(c.OutOrStdout(), rep, apply)
				return err
			})
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "用户导出文件（NDJSON，必填）")
	cmd.Flags().StringVar(&planMap, "plan-map", "", "Xboard 套餐 id → 面板套餐 id 的 JSON 文件（必填）")
	cmd.Flags().BoolVar(&apply, "apply", false, "提交；不带则演练后回滚")
	cmd.Flags().BoolVar(&accountsOnly, "accounts-only", false, "只迁账号、余额与邀请关系，不建订阅；之后不带它再跑一遍，给已迁账号补订阅")
	return cmd
}

func readXbUsers(path string) ([]xbUser, error) {
	f, err := os.Open(path) //nolint:gosec // 路径是管理员在服务器本机给的命令行参数
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []xbUser
	r := bufio.NewReaderSize(f, 1<<20)
	for n := 1; ; n++ {
		line, err := r.ReadBytes('\n')
		if len(line) > 1 {
			var u xbUser
			if jerr := json.Unmarshal(line, &u); jerr != nil {
				return nil, fmt.Errorf("第 %d 行不是合法 JSON", n)
			}
			out = append(out, u)
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func readPlanMap(path string) (map[int64]uuid.UUID, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // 路径是管理员在服务器本机给的命令行参数
	if err != nil {
		return nil, err
	}
	var m map[int64]uuid.UUID
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("套餐映射文件: %w", err)
	}
	return m, nil
}

func unixPtr(v *int64) *time.Time {
	if v == nil || *v <= 0 {
		return nil
	}
	t := time.Unix(*v, 0).UTC()
	return &t
}

// runXbImport 在一个事务里迁入全部用户；apply 为假时最后回滚。账号以邮箱判重（已有的跳过，重跑安全）。
func runXbImport(ctx context.Context, svc *services, users []xbUser, plans map[int64]uuid.UUID, apply, accountsOnly bool) (importReport, error) {
	rep := importReport{fresh: map[int64]bool{}}
	admins, err := svc.auth.AdminIDs(ctx)
	if err != nil {
		return rep, err
	}
	if len(admins) == 0 {
		return rep, errors.New("面板里没有管理员，迁入的入账与邀请关系需要管理员身份")
	}
	ctx = authn.With(ctx, authn.Principal{UserID: admins[0], SessionID: "import-xboard", Audience: authn.AudienceAdmin})

	ids := make([]uuid.UUID, 0, len(plans))
	for _, id := range plans {
		ids = append(ids, id)
	}
	found, err := svc.catalog.PlansByIDs(ctx, ids)
	if err != nil {
		return rep, err
	}
	refs := map[int64]planRef{}
	for xid, pid := range plans {
		p, ok := found[pid]
		if !ok || p.CurrentVersionID == nil {
			return rep, fmt.Errorf("套餐映射里 Xboard 套餐 %d 对应的面板套餐不存在或没有发布版本", xid)
		}
		refs[xid] = planRef{id: pid, version: *p.CurrentVersionID}
	}
	for _, u := range users {
		if u.PlanID != nil && refs[*u.PlanID].id == uuid.Nil && u.IsAdmin == 0 && u.IsStaff == 0 {
			return rep, fmt.Errorf("用户 %d 的 Xboard 套餐 %d 不在映射里", u.ID, *u.PlanID)
		}
	}

	imported := map[int64]uuid.UUID{}
	err = svc.tx.Do(ctx, func(ctx context.Context) error {
		for _, u := range users {
			if err := importOneXbUser(ctx, svc, u, refs, imported, accountsOnly, &rep); err != nil {
				return fmt.Errorf("导入 Xboard 用户 %d: %w", u.ID, err)
			}
		}
		if err := importXbReferrers(ctx, svc, users, imported, &rep); err != nil {
			return err
		}
		if !apply {
			return errImportDryRun
		}
		return nil
	})
	if errors.Is(err, errImportDryRun) {
		err = nil
	}
	sort.Slice(rep.GrantedExpiry, func(i, j int) bool { return rep.GrantedExpiry[i] < rep.GrantedExpiry[j] })
	return rep, err
}

func importOneXbUser(ctx context.Context, svc *services, u xbUser, refs map[int64]planRef, imported map[int64]uuid.UUID, accountsOnly bool, rep *importReport) error {
	if u.IsAdmin != 0 || u.IsStaff != 0 {
		rep.StaffSkipped++
		return nil
	}
	if !identitysvc.ValidEmail(u.Email) {
		rep.Invalid++
		return nil
	}
	if ex, err := svc.identity.FindByEmail(ctx, u.Email); err == nil {
		// 账号已迁入：只在「补订阅」模式下给还没有订阅的账号补上订阅，余额与口令不再动
		rep.Existing++
		imported[u.ID] = ex.ID
		if accountsOnly || u.PlanID == nil {
			return nil
		}
		have, err := svc.sub.ByUser(ctx, ex.ID)
		if err != nil {
			return err
		}
		if len(have.Subscriptions) > 0 {
			return nil
		}
		if err := importXbSubscription(ctx, svc, u, ex.ID, refs, rep); err != nil {
			return err
		}
		rep.AddedSubs++
		return nil
	} else if !isNotFound(err) {
		return err
	}
	created := time.Unix(u.CreatedAt, 0).UTC()
	note := fmt.Sprintf("迁自七七云（原 id %d）", u.ID)
	nu, err := svc.identity.ImportUser(ctx, identitysvc.ImportedUser{
		Email: u.Email, BcryptHash: u.Password, Banned: u.Banned != 0,
		CreatedAt: created, LastLoginAt: unixPtr(u.LastLoginAt), AdminNote: note,
	})
	if err != nil {
		return err
	}
	rep.Users++
	rep.fresh[u.ID] = true
	imported[u.ID] = nu.ID

	if total := u.Balance + u.CommissionBalance; total > 0 {
		if _, err := svc.ledger.AdjustBalance(ctx, ledgersvc.Adjustment{
			UserID: nu.ID, Amount: decimal.New(total, -2),
			Reason: fmt.Sprintf("迁移入账：七七云余额 %d 分，佣金 %d 分", u.Balance, u.CommissionBalance),
		}); err != nil {
			return err
		}
		rep.Balances++
		rep.BalanceCents += u.Balance
		rep.CommissionCents += u.CommissionBalance
	}
	if u.PlanID == nil || accountsOnly {
		return nil
	}
	return importXbSubscription(ctx, svc, u, nu.ID, refs, rep)
}

// importXbSubscription 给已建好的账号开迁入的订阅。订阅套餐却没有到期时间的，从导入日起给 noExpiryGrantYears 年。
func importXbSubscription(ctx context.Context, svc *services, u xbUser, userID uuid.UUID, refs map[int64]planRef, rep *importReport) error {
	ref := refs[*u.PlanID]
	end := unixPtr(u.ExpiredAt)
	in := subsvc.ImportedSubscription{
		UserID: userID, PlanID: ref.id, PlanVersionID: ref.version, Token: u.Token, End: end,
		TrafficLimit: u.TransferEnable, TrafficUsed: u.U + u.D, NextReset: unixPtr(u.NextResetAt),
	}
	sub, err := svc.sub.ImportSubscription(ctx, in)
	if errors.Is(err, subsvc.ErrNeedExpiry) {
		granted := time.Now().UTC().AddDate(noExpiryGrantYears, 0, 0)
		end, in.End = &granted, &granted
		if sub, err = svc.sub.ImportSubscription(ctx, in); err == nil {
			rep.GrantedExpiry = append(rep.GrantedExpiry, u.ID)
		}
	}
	if err != nil {
		return err
	}
	rep.Subscriptions++
	if sub.Status == subsvc.StatusExpired {
		rep.ExpiredSubs++
	}
	if end == nil {
		rep.Permanent++
	}
	return nil
}

func importXbReferrers(ctx context.Context, svc *services, users []xbUser, imported map[int64]uuid.UUID, rep *importReport) error {
	for _, u := range users {
		if u.InviteUserID == nil {
			continue
		}
		if !rep.fresh[u.ID] {
			continue
		}
		me, ok := imported[u.ID]
		if !ok {
			continue
		}
		ref, ok := imported[*u.InviteUserID]
		if !ok {
			rep.ReferrerMissing++
			continue
		}
		if err := svc.identity.AdminSetReferrer(ctx, me, &ref, "迁移带入七七云的邀请关系"); err != nil {
			return fmt.Errorf("导入 Xboard 用户 %d 的邀请人: %w", u.ID, err)
		}
		rep.Referrers++
	}
	return nil
}

func isNotFound(err error) bool {
	var e *errs.Error
	return errors.As(err, &e) && e.Code == errs.NotFound
}

func printImportReport(w io.Writer, r importReport, applied bool) {
	mode := "演练（已回滚，库里没有任何改动）"
	if applied {
		mode = "已提交"
	}
	fmt.Fprintf(w, "模式：%s\n新建账号 %d，已存在跳过 %d，管理员/员工跳过 %d，邮箱不合格跳过 %d\n", mode, r.Users, r.Existing, r.StaffSkipped, r.Invalid)
	fmt.Fprintf(w, "订阅 %d（其中已过期 %d，永久 %d）；订阅套餐无到期时间、已补 %d 年到期 %d 人；补订阅模式新建 %d\n", r.Subscriptions, r.ExpiredSubs, r.Permanent, noExpiryGrantYears, len(r.GrantedExpiry), r.AddedSubs)
	fmt.Fprintf(w, "入账 %d 人，余额合计 %d 分，佣金合计 %d 分\n邀请关系 %d，邀请人未迁入 %d\n", r.Balances, r.BalanceCents, r.CommissionCents, r.Referrers, r.ReferrerMissing)
}
