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
	ordersvc "github.com/aegispanel/aegis/internal/module/order/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
)

// xbHistoryRow 是 Xboard 历史导出（订单、邀请码、佣金记录混在一个 NDJSON，用 kind 区分）的一行；只列迁入用到的字段。
type xbHistoryRow struct {
	Kind           string  `json:"kind"`
	ID             int64   `json:"id"`
	TradeNo        string  `json:"trade_no"`
	Email          string  `json:"email"`
	UserID         int64   `json:"user_id"`
	InviteUserID   *int64  `json:"invite_user_id"`
	PlanName       *string `json:"plan_name"`
	PaymentName    *string `json:"payment_name"`
	Type           int     `json:"type"`
	Period         string  `json:"period"`
	TotalAmount    *int64  `json:"total_amount"`
	HandlingAmount *int64  `json:"handling_amount"`
	DiscountAmount *int64  `json:"discount_amount"`
	BalanceAmount  *int64  `json:"balance_amount"`
	Status         int     `json:"status"`
	PaidAt         *int64  `json:"paid_at"`
	CreatedAt      int64   `json:"created_at"`
	// 邀请码行
	Code string `json:"code"`
	PV   int64  `json:"pv"`
	// 佣金记录行
	InviteEmail string `json:"invite_email"`
	UserEmail   string `json:"user_email"`
	GetAmount   int64  `json:"get_amount"`
}

// historyReport 是一次历史迁入（或演练）的汇总，不含邮箱。
type historyReport struct {
	Orders, OrdersAdded, OrdersNoUser int
	// 按「状态/类型」汇总的单数与金额（分），用来和 Xboard 对数
	ByKind                       map[string]int64
	CountByKind                  map[string]int
	Invites, InvitesAdded        int
	InvitesNoUser                int
	CommissionRows, CommissionOK int
	CommissionCents              int64
}

var (
	xbOrderKinds    = map[int]string{1: "new", 2: "renewal", 3: "upgrade", 4: "reset_traffic"}
	xbOrderStatuses = map[int]string{2: "cancelled", 3: "completed", 4: "offset"}
	xbPeriods       = map[string]bool{"monthly": true, "quarterly": true, "half_yearly": true, "yearly": true, "two_yearly": true, "three_yearly": true, "onetime": true, "reset_traffic": true}
)

func newImportXboardHistoryCmd(configPath *string) *cobra.Command {
	var file string
	var apply bool
	cmd := &cobra.Command{
		Use:   "import-xboard-history",
		Short: "把 Xboard 的历史订单、佣金记录与邀请码迁入（默认只演练：全部做完再回滚；--apply 才提交）",
		RunE: func(c *cobra.Command, _ []string) error {
			if file == "" {
				return errors.New("--file 必填")
			}
			rows, err := readXbHistory(file)
			if err != nil {
				return err
			}
			return withServicesFor(c.Context(), *configPath, importTimeout, func(ctx context.Context, svc *services) error {
				rep, err := runXbHistory(ctx, svc, rows, apply)
				printHistoryReport(c.OutOrStdout(), rep, apply)
				return err
			})
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "历史导出文件（NDJSON，必填）")
	cmd.Flags().BoolVar(&apply, "apply", false, "提交；不带则演练后回滚")
	return cmd
}

func readXbHistory(path string) ([]xbHistoryRow, error) {
	f, err := os.Open(path) //nolint:gosec // 路径是管理员在服务器本机给的命令行参数
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []xbHistoryRow
	r := bufio.NewReaderSize(f, 1<<20)
	for n := 1; ; n++ {
		line, err := r.ReadBytes('\n')
		if len(line) > 1 {
			var row xbHistoryRow
			if jerr := json.Unmarshal(line, &row); jerr != nil {
				return nil, fmt.Errorf("第 %d 行不是合法 JSON", n)
			}
			out = append(out, row)
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func centsOf(v *int64) decimal.Decimal {
	if v == nil {
		return decimal.Zero
	}
	return decimal.New(*v, -2)
}

// runXbHistory 在一个事务里写入全部历史订单与邀请码；apply 为假时最后回滚。可重复跑：已有的订单与邀请码跳过。
func runXbHistory(ctx context.Context, svc *services, rows []xbHistoryRow, apply bool) (historyReport, error) {
	rep := historyReport{ByKind: map[string]int64{}, CountByKind: map[string]int{}}
	admins, err := svc.auth.AdminIDs(ctx)
	if err != nil {
		return rep, err
	}
	if len(admins) == 0 {
		return rep, errors.New("面板里没有管理员，迁入需要管理员身份")
	}
	ctx = authn.With(ctx, authn.Principal{UserID: admins[0], SessionID: "import-xboard-history", Audience: authn.AudienceAdmin})

	// Xboard 用户 id → 邮箱：三类行里都带着
	emails := map[int64]string{}
	commission := map[string]int64{} // 订单号 → 邀请人拿到的佣金（分）
	for _, r := range rows {
		switch r.Kind {
		case "order", "invite":
			if r.UserID > 0 && r.Email != "" {
				emails[r.UserID] = r.Email
			}
		case "commission":
			rep.CommissionRows++
			commission[r.TradeNo] += r.GetAmount
		}
	}

	users := map[int64]uuid.UUID{}
	lookup := func(ctx context.Context, xid int64) (uuid.UUID, bool, error) {
		if id, ok := users[xid]; ok {
			return id, id != uuid.Nil, nil
		}
		email, ok := emails[xid]
		if !ok {
			users[xid] = uuid.Nil
			return uuid.Nil, false, nil
		}
		u, err := svc.identity.FindByEmail(ctx, email)
		if err != nil {
			if isNotFound(err) {
				users[xid] = uuid.Nil
				return uuid.Nil, false, nil
			}
			return uuid.Nil, false, err
		}
		users[xid] = u.ID
		return u.ID, true, nil
	}

	var orders []ordersvc.LegacyOrderInput
	var invites []identitysvc.ImportedInvite
	for _, r := range rows {
		switch r.Kind {
		case "order":
			rep.Orders++
			uid, ok, err := lookup(ctx, r.UserID)
			if err != nil {
				return rep, err
			}
			if !ok {
				rep.OrdersNoUser++
				continue
			}
			kind, okKind := xbOrderKinds[r.Type]
			status, okStatus := xbOrderStatuses[r.Status]
			if !okKind || !okStatus || !xbPeriods[r.Period] {
				return rep, fmt.Errorf("订单 %d 的类型/状态/周期不认识：%d/%d/%s", r.ID, r.Type, r.Status, r.Period)
			}
			in := ordersvc.LegacyOrderInput{
				Source: "xboard", SourceOrderID: r.ID, TradeNo: r.TradeNo, UserID: uid, Kind: kind, Status: status,
				Period: r.Period, TotalAmount: centsOf(r.TotalAmount), DiscountAmount: centsOf(r.DiscountAmount),
				HandlingAmount: centsOf(r.HandlingAmount), BalanceAmount: centsOf(r.BalanceAmount),
				CommissionAmount: decimal.New(commission[r.TradeNo], -2),
				CreatedAt:        time.Unix(r.CreatedAt, 0).UTC(),
			}
			if r.PlanName != nil {
				in.PlanName = *r.PlanName
			}
			if r.PaymentName != nil {
				in.PaymentName = *r.PaymentName
			}
			if r.PaidAt != nil && *r.PaidAt > 0 {
				t := time.Unix(*r.PaidAt, 0).UTC()
				in.PaidAt = &t
			}
			if r.InviteUserID != nil {
				if ref, ok, err := lookup(ctx, *r.InviteUserID); err != nil {
					return rep, err
				} else if ok {
					in.ReferrerUserID = &ref
				}
			}
			if commission[r.TradeNo] > 0 {
				rep.CommissionOK++
				rep.CommissionCents += commission[r.TradeNo]
			}
			orders = append(orders, in)
			key := status + "/" + kind
			rep.ByKind[key] += centsInt(r.TotalAmount)
			rep.CountByKind[key]++
		case "invite":
			rep.Invites++
			uid, ok, err := lookup(ctx, r.UserID)
			if err != nil {
				return rep, err
			}
			if !ok {
				rep.InvitesNoUser++
				continue
			}
			invites = append(invites, identitysvc.ImportedInvite{
				OwnerID: uid, Code: r.Code, VisitCount: r.PV, CreatedAt: time.Unix(r.CreatedAt, 0).UTC(),
			})
		}
	}

	err = svc.tx.Do(ctx, func(ctx context.Context) error {
		n, err := svc.order.ImportLegacyOrders(ctx, orders)
		if err != nil {
			return err
		}
		rep.OrdersAdded = int(n)
		added, err := svc.identity.ImportInvites(ctx, "xboard", invites)
		if err != nil {
			return err
		}
		rep.InvitesAdded = int(added)
		if !apply {
			return errImportDryRun
		}
		return nil
	})
	if errors.Is(err, errImportDryRun) {
		err = nil
	}
	return rep, err
}

func centsInt(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func printHistoryReport(w io.Writer, r historyReport, applied bool) {
	mode := "演练（已回滚，库里没有任何改动）"
	if applied {
		mode = "已提交"
	}
	fmt.Fprintf(w, "模式：%s\n订单：导出 %d，新写入 %d，找不到账号跳过 %d\n", mode, r.Orders, r.OrdersAdded, r.OrdersNoUser)
	keys := make([]string, 0, len(r.ByKind))
	for k := range r.ByKind {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "  %-22s %5d 单  %10d 分\n", k, r.CountByKind[k], r.ByKind[k])
	}
	fmt.Fprintf(w, "佣金记录 %d 条，挂到订单上的 %d 单，合计 %d 分\n邀请码：导出 %d，新写入 %d，找不到账号跳过 %d\n",
		r.CommissionRows, r.CommissionOK, r.CommissionCents, r.Invites, r.InvitesAdded, r.InvitesNoUser)
}
