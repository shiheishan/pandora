package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/reqmeta"
	"github.com/google/uuid"
)

// 老带新试用：开着「试用只给带邀请码注册的人」时，没邀请码、邀请人没付过费、和邀请人同源、邀请人本月已送满 5 个的都照常注册但不送；
// 本月名额按「领到试用的人」数，不按「邀请注册的人」数（前面被挡下的 2 位不占名额）。
func TestPGReferralOnlyTrial(t *testing.T) {
	e, ctx := newEnv(t)
	actx := signupAdminCtx(t, e, ctx)
	setRegistration(t, actx, e.settings, settingssvc.RegistrationOpen, false)
	trials := &fakeTrials{}
	e.svc.UseTrialGranter(trials)
	orders := &fakeExportOpsOrders{paid: map[uuid.UUID]bool{}}
	e.svc.UseOpsOrders(orders)

	planStr := uuid.New().String()
	hours, on := 72, true
	if err := e.settings.SetSignup(actx, settingssvc.SignupUpdate{
		TrialPlanID: &planStr, TrialHours: &hours, TrialReferralOnly: &on,
	}); err != nil {
		t.Fatal(err)
	}

	atIP := func(ip string) context.Context {
		return reqmeta.With(ctx, reqmeta.Meta{IP: ip, UserAgent: "test-agent/1.0"})
	}
	referrer := e.mkUser(t, ctx, uniqEmail(t, "referrer"), "Passw0rdLong1")
	// 邀请人自己在 198.51.100.20 登录过（同源检查比的是审计里的来源地址）
	if err := e.svc.writeSelfAudit(atIP("198.51.100.20"), referrer.ID, auditsvc.Event{Action: "user.login"}); err != nil {
		t.Fatal(err)
	}
	inv, _, err := e.svc.MyInvite(ctx, referrer.ID)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	register := func(ip, code string) uuid.UUID {
		t.Helper()
		n++
		c := atIP(ip)
		start, err := e.svc.StartRegistration(c, uniqEmail(t, fmt.Sprintf("referee%d", n)), code, "")
		if err != nil {
			t.Fatal(err)
		}
		u, err := e.svc.CompleteRegistration(c, start.Token, "", "abc12345", SignupSource{})
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	granted := func(id uuid.UUID) bool {
		for _, c := range trials.calls {
			if c.userID == id {
				return true
			}
		}
		return false
	}

	if id := register("198.51.100.31", ""); granted(id) {
		t.Fatal("没带邀请码的不该送")
	}
	if id := register("198.51.100.32", inv.Code); granted(id) {
		t.Fatal("邀请人没付过费不该送")
	}
	if got, _ := e.svc.MyInviteCodes(ctx, referrer.ID); got.RefereeTrial != (RefereeTrial{}) {
		t.Fatalf("没付过费的邀请页不该提试用：%+v", got.RefereeTrial)
	}

	orders.paid[referrer.ID] = true
	// 上个月邀到、领过试用的 3 位不占这个月的名额（月份按邀请关系的绑定时刻切）
	for i := range 3 {
		old := e.mkUser(t, ctx, uniqEmail(t, fmt.Sprintf("lastmonth%d", i)), "Passw0rdLong1")
		if err := e.exec(ctx, `INSERT INTO referrals (referee_user_id, referrer_user_id, bound_at) VALUES (?, ?, now() - interval '40 days')`, old.ID, referrer.ID); err != nil {
			t.Fatal(err)
		}
		trials.calls = append(trials.calls, trialCall{userID: old.ID})
	}
	if id := register("198.51.100.20", inv.Code); granted(id) {
		t.Fatal("和邀请人同一来源地址不该送")
	}
	if got, _ := e.svc.MyInviteCodes(ctx, referrer.ID); got.RefereeTrial != (RefereeTrial{Hours: 72, Left: 5}) {
		t.Fatalf("付过费、本月还没送过：%+v，期望 72 小时、还剩 5 位", got.RefereeTrial)
	}
	for i := range 5 {
		id := register(fmt.Sprintf("198.51.100.%d", 41+i), inv.Code)
		if !granted(id) {
			t.Fatalf("第 %d 位该送", i+1)
		}
	}
	if last := trials.calls[len(trials.calls)-1]; last.hours != 72 {
		t.Fatalf("试用参数 %+v，期望 72 小时", last)
	}
	if id := register("198.51.100.46", inv.Code); granted(id) {
		t.Fatal("本月第 6 位不该送")
	}
	if got, _ := e.svc.MyInviteCodes(ctx, referrer.ID); got.RefereeTrial != (RefereeTrial{Hours: 72, Left: 0}) {
		t.Fatalf("送满后：%+v，期望还剩 0 位", got.RefereeTrial)
	}

	// 关掉以后回到人人送：没带邀请码也送
	off := false
	if err := e.settings.SetSignup(actx, settingssvc.SignupUpdate{TrialReferralOnly: &off}); err != nil {
		t.Fatal(err)
	}
	if id := register("198.51.100.51", ""); !granted(id) {
		t.Fatal("关着时没带邀请码也该送")
	}
	if got, _ := e.svc.MyInviteCodes(ctx, referrer.ID); got.RefereeTrial != (RefereeTrial{}) {
		t.Fatalf("关着时邀请页不该提试用：%+v", got.RefereeTrial)
	}
}

// 自然月按站点时区切：UTC 12-31 17:00 在东八区已是 1 月 1 日。
func TestPGReferralTrialSiteMonth(t *testing.T) {
	e, ctx := newEnv(t)
	actx := signupAdminCtx(t, e, ctx)
	tz := "Asia/Shanghai"
	if err := e.settings.SetSite(actx, settingssvc.SiteUpdate{Timezone: &tz}); err != nil {
		t.Fatal(err)
	}
	from, to, err := e.svc.siteMonth(ctx, time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 31, 16, 0, 0, 0, time.UTC); !from.Equal(want) {
		t.Fatalf("月初 %s，期望 %s（东八区 1 月 1 日零点）", from.UTC(), want)
	}
	if want := time.Date(2027, 1, 31, 16, 0, 0, 0, time.UTC); !to.Equal(want) {
		t.Fatalf("月末 %s，期望 %s（东八区 2 月 1 日零点）", to.UTC(), want)
	}
}
