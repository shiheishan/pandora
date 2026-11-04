package service

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"
)

var importTestToken = strings.Repeat("a1", 16)

// 订阅套餐、按月重置：沿用令牌，上限与已用按旧系统写，本月窗口对齐旧系统的下次重置。
func TestImportSubscriptionMonthPlanPG(t *testing.T) {
	e := newEnv(t)
	ctx := e.txCtx()
	user := newUser(t, e, ctx)
	planID, versionID := newMonthResetPlan(t, e, ctx, quotaSpec{MetricTraffic, PeriodMonth, i64(100 * gib)})
	now := e.svc.clock()
	end := now.AddDate(0, 5, 0)
	next := now.AddDate(0, 0, 9).Truncate(time.Second)
	sub, err := e.svc.ImportSubscription(ctx, ImportedSubscription{
		UserID: user, PlanID: planID, PlanVersionID: versionID, Token: importTestToken,
		End: &end, TrafficLimit: 80 * gib, TrafficUsed: 30 * gib, NextReset: &next,
	})
	if err != nil {
		t.Fatalf("迁入: %v", err)
	}
	if sub.Status != StatusActive || !sub.PeriodEnd.Equal(end.Truncate(time.Microsecond)) {
		t.Fatalf("状态/到期不对：%+v", sub)
	}
	q := quotaOf(t, e, ctx, sub.ID, MetricTraffic, PeriodMonth)
	if q.Limit == nil || *q.Limit != 80*gib || q.Consumed != 30*gib {
		t.Fatalf("上限/已用：%+v", q)
	}
	if q.PeriodEnd == nil || !q.PeriodEnd.Equal(next) {
		t.Fatalf("本月窗口应对齐旧系统的下次重置：%v want %v", q.PeriodEnd, next)
	}
	c, ok, err := e.svc.repo.ActiveCredential(ctx, sub.ID)
	if err != nil || !ok {
		t.Fatalf("凭据: %v %v", ok, err)
	}
	sum := sha256.Sum256([]byte(importTestToken))
	if !bytes.Equal(c.TokenHash, sum[:]) {
		t.Fatal("订阅令牌应沿用旧令牌")
	}
}

// 订阅套餐的用户已过期：迁入后直接是 expired。没有到期时间的订阅套餐用户回 ErrNeedExpiry，不留半截数据。
func TestImportSubscriptionExpiredAndNoExpiryPG(t *testing.T) {
	e := newEnv(t)
	ctx := e.txCtx()
	user := newUser(t, e, ctx)
	planID, versionID := newMonthResetPlan(t, e, ctx, quotaSpec{MetricTraffic, PeriodMonth, i64(100 * gib)})
	past := e.svc.clock().AddDate(0, -2, 0)
	sub, err := e.svc.ImportSubscription(ctx, ImportedSubscription{
		UserID: user, PlanID: planID, PlanVersionID: versionID, Token: importTestToken,
		End: &past, TrafficLimit: 10 * gib,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != StatusExpired {
		t.Fatalf("应为 expired：%s", sub.Status)
	}
	user2 := newUser(t, e, ctx)
	_, err = e.svc.ImportSubscription(ctx, ImportedSubscription{
		UserID: user2, PlanID: planID, PlanVersionID: versionID, Token: strings.Repeat("b2", 16), TrafficLimit: gib,
	})
	if !errors.Is(err, ErrNeedExpiry) {
		t.Fatalf("应回 ErrNeedExpiry：%v", err)
	}
}

// 一次性套餐没有到期时间 = 永久，总量与已用照写。
func TestImportSubscriptionOneTimePermanentPG(t *testing.T) {
	e := newEnv(t)
	ctx := e.txCtx()
	user := newUser(t, e, ctx)
	planID, versionID := newOneTimePlan(t, e, ctx, quotaSpec{MetricTraffic, PeriodTotal, i64(150 * gib)})
	sub, err := e.svc.ImportSubscription(ctx, ImportedSubscription{
		UserID: user, PlanID: planID, PlanVersionID: versionID, Token: importTestToken,
		TrafficLimit: 150 * gib, TrafficUsed: 7 * gib,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !IsPermanent(sub.PeriodEnd) || sub.Status != StatusActive {
		t.Fatalf("应永久生效：%+v", sub)
	}
	q := quotaOf(t, e, ctx, sub.ID, MetricTraffic, PeriodTotal)
	if q.Limit == nil || *q.Limit != 150*gib || q.Consumed != 7*gib {
		t.Fatalf("总量/已用：%+v", q)
	}
}
