package service

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 按来源看的付费、续费批次的新购单、销售页按渠道拆的续费占比。
// a 注册后第 1 天新购 30、第 31 天续费 12（30 天外）、第 2 天充值 100（不算）、注册前一天 7（不算）、第 3 天分销进货 50（不算）；
// b 只有一张待付单；c 没有订单。
func TestGrowthReadsPG(t *testing.T) {
	e, ctx := newEnv(t)
	a, b, c := e.mkUser(t, ctx), e.mkUser(t, ctx), e.mkUser(t, ctx)
	t0 := time.Now().UTC().Add(-40 * 24 * time.Hour).Truncate(time.Second)
	day := func(n int) time.Time { return t0.Add(time.Duration(n) * 24 * time.Hour) }
	planID, versionID, priceID := e.mkPlan(t, ctx, 1000, "month")
	subA := e.provision(t, ctx, a, planID, versionID, priceID, 1000).ID
	insert := func(uid uuid.UUID, kind, channel, status, amount string, at time.Time) {
		t.Helper()
		total := dec(amount)
		paid, paidAt, fulfilledAt := decimal.Zero, (*time.Time)(nil), (*time.Time)(nil)
		if status == "paid" || status == "fulfilled" {
			paid, paidAt = total, &at
		}
		if status == "fulfilled" {
			fulfilledAt = &at
		}
		var sub *uuid.UUID
		if kind == KindRenewal {
			sub = &subA
		}
		e.mustExec(t, ctx, `
			INSERT INTO orders (order_no, user_id, kind, channel, status, subscription_id, subtotal_amount, total_amount, payable_amount, paid_amount,
			                    expires_at, paid_at, fulfilled_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			fmt.Sprintf("GROW%s", strings.ToUpper(randHex(12))), uid, kind, channel, status, sub,
			total, total, total, paid, at.Add(30*time.Minute), paidAt, fulfilledAt, at, at)
	}
	// 已履约的新购单要挂订阅，这里的单用「已付」（两种状态都算付了钱）；新购单的履约时刻另用一张真买的单测
	insert(a, KindNew, ChannelRetail, StatusPaid, "30.00", day(1))
	insert(a, KindRenewal, ChannelRetail, StatusFulfilled, "12.00", day(31))
	insert(a, KindTopup, ChannelRetail, StatusFulfilled, "100.00", day(2))
	insert(a, KindNew, ChannelRetail, StatusPaid, "7.00", day(-1))
	insert(a, KindRenewal, ChannelReseller, StatusPaid, "50.00", day(3))
	insert(b, KindNew, ChannelRetail, StatusPending, "20.00", day(1))
	d := e.mkUser(t, ctx)
	e.giveBalance(t, ctx, d, 1000)
	bought := e.buyNew(t, ctx, d, planID, priceID, Checkout{UseBalance: dec("10")})
	if bought.Status != StatusFulfilled {
		t.Fatalf("余额单状态 %s", bought.Status)
	}
	e.mustExec(t, ctx, `UPDATE orders SET paid_at = ?, fulfilled_at = ? WHERE id = ?`, day(1), day(1), bought.OrderID)

	paid, err := e.svc.SignupPaidByUsers(ctx, map[uuid.UUID]time.Time{a: t0, b: t0, c: t0})
	if err != nil {
		t.Fatal(err)
	}
	if len(paid) != 1 || !paid[a].Paid30d.Equal(dec("30")) {
		t.Fatalf("注册后付费 = %+v", paid)
	}

	news, err := e.svc.FulfilledNewOrderTimes(ctx, []uuid.UUID{a, b, d}, day(0), day(2))
	if err != nil {
		t.Fatal(err)
	}
	if len(news) != 1 || len(news[d]) != 1 || !news[d][0].Equal(day(1)) {
		t.Fatalf("新购单 = %+v", news)
	}

	sb, err := e.svc.SalesBreakdown(ctx, day(0), day(32))
	if err != nil {
		t.Fatal(err)
	}
	if len(sb.Channels) != 2 || sb.Channels[0].Channel != ChannelRetail || sb.Channels[1].Channel != ChannelReseller {
		t.Fatalf("渠道 = %+v", sb.Channels)
	}
	// 测试库里可能有别的用例留下的单：只核对这几张单让两个渠道至少有多少
	if sb.Channels[0].Sales.LessThan(dec("42")) || sb.Channels[0].Renewal.LessThan(dec("12")) || sb.Channels[1].Renewal.LessThan(dec("50")) {
		t.Fatalf("渠道金额 = %+v", sb.Channels)
	}
	var retail, reseller decimal.Decimal
	for _, k := range sb.Kinds {
		if k.Kind == KindRenewal {
			retail = k.Amount
		}
	}
	reseller = sb.Channels[0].Renewal.Add(sb.Channels[1].Renewal)
	if !retail.Equal(reseller) {
		t.Fatalf("按类型的续费 %s 应等于两个渠道的续费之和 %s", retail, reseller)
	}
}
