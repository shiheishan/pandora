package app

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	behaviorsvc "github.com/aegispanel/aegis/internal/module/behavior/service"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
)

// 站内行为上报的真实路径（真路由、真中间件、真限流、真库）：这个不要登录的口把一批事件记到谁头上，
// 以及账号被彻底删除以后还会不会往他名下写。
func TestBehaviorReportRealPath(t *testing.T) {
	s := newStack(t)
	_, admTok := s.admin()
	userID, tok := s.user()
	visitor := uuid.NewString()
	body := `{"visitor":"` + visitor + `","events":[{"kind":"landing","code":"m-recall-0101","ago":0},{"kind":"page_view","code":"plans","ago":0}]}`
	type reply struct {
		Recording bool `json:"recording"`
		Accepted  int  `json:"accepted"`
	}
	report := func(token string) (int, string) {
		hdr := map[string]string{}
		if token != "" {
			hdr["Authorization"] = "Bearer " + token
		}
		return s.do(s.pub, http.MethodPost, "/v1/behavior", body, hdr)
	}
	rows := func(where string, args ...any) int64 {
		return s.count(`SELECT count(*) FROM behavior_events WHERE visitor_id = ? AND `+where, append([]any{visitor}, args...)...)
	}

	// 用户端攒批时靠访问令牌载荷里的 sub 认「还是不是同一个账号」（frontend customer/track/start.ts 的 accountOf）：
	// 令牌换了格式、sub 不再是用户 id 时这里先红，提醒同步那一头
	if parts := strings.Split(tok, "."); len(parts) != 3 {
		t.Fatalf("访问令牌应是三段的 JWT，实际 %d 段", len(parts))
	} else if payload, err := base64.RawURLEncoding.DecodeString(parts[1]); err != nil {
		t.Fatalf("访问令牌的载荷不是不带补位的 base64url：%v", err)
	} else if claims := decode[struct {
		Sub string `json:"sub"`
	}](t, string(payload)); claims.Sub != userID.String() {
		t.Fatalf("访问令牌的 sub = %q，应是用户 id %s", claims.Sub, userID)
	}

	// 总开关是迁移种的关：照样回成功，告诉浏览器别再报，不落库
	if code, resp := report(tok); code != http.StatusOK || decode[reply](t, resp) != (reply{}) || rows("true") != 0 {
		t.Fatalf("开关关着：%d %s，行数 %d", code, resp, rows("true"))
	}
	s.enableSwitch(admTok, settingssvc.SwitchBehaviorTracking)

	// 没登录：记成访客的行，不挂账号
	if code, resp := report(""); code != http.StatusOK || decode[reply](t, resp) != (reply{Recording: true, Accepted: 2}) {
		t.Fatalf("没登录的上报：%d %s", code, resp)
	}
	if rows("user_id IS NULL") != 2 || rows("user_id IS NOT NULL") != 0 {
		t.Fatalf("没登录的两行应不挂账号：匿名 %d，挂账号 %d", rows("user_id IS NULL"), rows("user_id IS NOT NULL"))
	}
	// 带令牌：账号由服务端按登录主体填
	if code, resp := report(tok); code != http.StatusOK || decode[reply](t, resp) != (reply{Recording: true, Accepted: 2}) {
		t.Fatalf("登录着的上报：%d %s", code, resp)
	}
	if rows("user_id = ?", userID) != 2 || rows("kind = 'landing' AND code = 'm-recall-0101' AND user_id = ?", userID) != 1 {
		t.Fatalf("登录着的两行应挂在他名下：%d", rows("user_id = ?", userID))
	}
	// 令牌不对：回 401（浏览器丢掉这一批），不会悄悄当成没登录的记一遍：登录着时看的页面不能变成没登录的行
	if code, resp := report("not-a-token"); code != http.StatusUnauthorized || rows("true") != 4 {
		t.Fatalf("坏令牌：%d %s，行数 %d", code, resp, rows("true"))
	}

	// 彻底删除：他的行，连同他用过的访客号上没登录的行，都清掉
	if code, resp := s.api(s.adm, admTok, http.MethodPost, "/v1/users/"+userID.String()+"/purge", `{"reason":"测试彻底删除"}`); code != http.StatusOK {
		t.Fatalf("彻底删除：%d %s", code, resp)
	}
	if rows("true") != 0 {
		t.Fatalf("彻底删除后还剩 %d 行", rows("true"))
	}
	// 删除提交时已经过了鉴权的在途上报（主体是删之前认出来的）：不再往他名下写，否则删干净的账号又长出行
	stale := authn.With(context.Background(), authn.Principal{UserID: userID})
	out, err := s.svc.behavior.Record(stale, behaviorsvc.Batch{Visitor: visitor, Events: []behaviorsvc.Incoming{
		{Kind: behaviorsvc.KindPageView, Code: "orders"},
	}})
	if err != nil || out.Accepted != 0 || rows("true") != 0 {
		t.Fatalf("删完以后的在途上报不该落库：%+v %v，行数 %d", out, err, rows("true"))
	}
}
