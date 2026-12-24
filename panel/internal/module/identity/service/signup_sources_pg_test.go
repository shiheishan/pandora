package service

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
)

// 注册来源随账号一起落库：主机名去 www. 与末尾的点、渠道标记转小写、邀请码转大写；格式不对的一项、将来的落地时刻记为空，不挡注册；
// 什么都没带的也记一行（直接访问）。SignupsWithSource 按注册时刻取得到。
func TestPGSignupSource(t *testing.T) {
	e, ctx := newEnv(t)
	admin := e.mkUser(t, ctx, uniqEmail(t, "srcadmin"), "Passw0rdLong1")
	setRegistration(t, asAdmin(ctx, admin.ID), e.settings, settingssvc.RegistrationOpen, false)
	register := func(src SignupSource) uuid.UUID {
		t.Helper()
		start, err := e.svc.StartRegistration(ctx, uniqEmail(t, "src"), "", "")
		if err != nil {
			t.Fatal(err)
		}
		u, err := e.svc.CompleteRegistration(ctx, start.Token, "", "abc12345", src)
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	type row struct {
		host, channel, invite sql.NullString
		landed                sql.NullTime
	}
	read := func(id uuid.UUID) row {
		t.Helper()
		var r row
		if err := e.row(ctx, `SELECT referrer_host, channel, invite_code, landed_at FROM user_signup_sources WHERE user_id = ?`, id).
			Scan(&r.host, &r.channel, &r.invite, &r.landed); err != nil {
			t.Fatal(err)
		}
		return r
	}

	landed := time.Now().Add(-49 * time.Hour).UTC().Truncate(time.Second)
	good := register(SignupSource{ReferrerHost: " WWW.Google.COM. ", Channel: "TG_Group", InviteCode: "ab12", LandedAt: &landed})
	r := read(good)
	if r.host.String != "google.com" || r.channel.String != "tg_group" || r.invite.String != "AB12" || !r.landed.Time.Equal(landed) {
		t.Fatalf("规整后的来源 %+v", r)
	}

	future := time.Now().Add(24 * time.Hour)
	bad := register(SignupSource{ReferrerHost: "evil.example/path", Channel: "bad channel!", InviteCode: "中文", LandedAt: &future})
	if r := read(bad); r.host.Valid || r.channel.Valid || r.invite.Valid || r.landed.Valid {
		t.Fatalf("格式不对的应记为空 %+v", r)
	}

	// 不记 IP：IPv4 字面量的来路记为空，同一份来源里别的项照记
	ipHost := register(SignupSource{ReferrerHost: "203.0.113.7", Channel: "tg"})
	if r := read(ipHost); r.host.Valid || r.channel.String != "tg" {
		t.Fatalf("IP 来路应记为空、渠道照记 %+v", r)
	}

	direct := register(SignupSource{})
	if r := read(direct); r.host.Valid || r.channel.Valid || r.invite.Valid {
		t.Fatalf("直接访问应是一行空来源 %+v", r)
	}

	got, err := e.svc.SignupsWithSource(ctx, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	found := map[uuid.UUID]SignupWithSource{}
	for _, s := range got {
		found[s.UserID] = s
	}
	if g := found[good]; g.Channel != "tg_group" || g.ReferrerHost != "google.com" || g.InviteCode != "AB12" {
		t.Fatalf("SignupsWithSource 里的 good = %+v", g)
	}
	if _, ok := found[direct]; !ok {
		t.Fatal("直接访问注册的账号也应在 SignupsWithSource 里")
	}
	if _, ok := found[admin.ID]; ok {
		t.Fatal("不经注册入口建的账号不应在 SignupsWithSource 里")
	}
}
