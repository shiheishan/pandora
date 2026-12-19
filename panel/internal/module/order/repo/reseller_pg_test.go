package repo

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/aegispanel/aegis/internal/pkg/testkit"
)

// 分销中心统计在通用计划下不能对每份分销订阅都整张扫一遍凭据表（12-19 生产 slow sql：
// 一个经销商 1075 份分销订阅时单条 0.5–1.2 秒）。pgx 按连接预备语句，PostgreSQL 第 6 次起可能改用通用计划，
// 通用计划按「平均每个用户」估行数，以为经销商只有一两份订阅，没有按订阅查的索引时就选了嵌套循环套全表扫描。
// 造的数据仿生产的形状：一个经销商上千份分销订阅，其余订阅分在上千个普通用户名下。
func TestResellerDailyGenericPlanUsesCredentialIndexPG(t *testing.T) {
	d := testkit.DB(t)
	ctx := testkit.TxCtx(t, d)
	exec := func(q string, args ...any) {
		t.Helper()
		if err := d.Conn(ctx).Exec(q, args...).Error; err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO users (email) SELECT 'rd-' || g || '@example.test' FROM generate_series(0, 1200) g`)
	exec(`INSERT INTO plans (code, name, kind) VALUES ('rd-plan', '统计计划用例', 'subscription')`)
	exec(`INSERT INTO plan_versions (plan_id, version, max_devices) SELECT id, 1, 3 FROM plans WHERE code = 'rd-plan'`)
	// rd-0 是经销商：1000 份分销订阅；rd-1…rd-1200 各 3 份普通订阅
	exec(`INSERT INTO subscriptions (user_id, plan_id, plan_version_id, current_period_start, current_period_end,
	             snapshot_amount, snapshot_interval, snapshot_interval_count, reseller)
	      SELECT u.id, v.plan_id, v.id, now(), now() + interval '30 days', 10, 'month', 1, u.email = 'rd-0@example.test'
	        FROM users u
	        JOIN plan_versions v ON v.plan_id = (SELECT id FROM plans WHERE code = 'rd-plan')
	        CROSS JOIN generate_series(1, 1000) g
	       WHERE u.email LIKE 'rd-%@example.test' AND (u.email = 'rd-0@example.test' OR g <= 3)`)
	// 每份一条凭据；分销订阅每 7 份销毁 1 份
	exec(`INSERT INTO subscription_credentials (subscription_id, user_id, token_hash, token_prefix, token_encrypted, status, revoked_at, revoked_reason)
	      SELECT s.id, s.user_id, sha256(convert_to(s.id::text, 'UTF8')), 'p', '\x00',
	             CASE WHEN destroyed THEN 'revoked' ELSE 'active' END,
	             CASE WHEN destroyed THEN now() END,
	             CASE WHEN destroyed THEN 'reseller_destroyed' END
	        FROM (SELECT s.*, s.reseller AND s.node_uid % 7 = 0 AS destroyed
	                FROM subscriptions s JOIN users u ON u.id = s.user_id WHERE u.email LIKE 'rd-%@example.test') s`)
	exec(`ANALYZE users, subscriptions, subscription_credentials`)

	// 生产上 pgx 按连接预备语句；这里同样预备，强制用通用计划（不看参数值）再看计划。语句里的 ? 依次换成 $1…$n
	q := resellerDailySQL
	n := 0
	for strings.Contains(q, "?") {
		n++
		q = strings.Replace(q, "?", "$"+strconv.Itoa(n), 1)
	}
	exec(`PREPARE reseller_daily_generic AS ` + q)
	t.Cleanup(func() { _ = d.Conn(ctx).Exec(`DEALLOCATE reseller_daily_generic`).Error })
	exec(`SET LOCAL plan_cache_mode = force_generic_plan`)
	var raw string
	nulls := strings.TrimSuffix(strings.Repeat("NULL,", n), ",")
	if err := d.Conn(ctx).Raw(`EXPLAIN (FORMAT JSON) EXECUTE reseller_daily_generic(` + nulls + `)`).Row().Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var plans []struct {
		Plan planNode `json:"Plan"`
	}
	if err := json.Unmarshal([]byte(raw), &plans); err != nil || len(plans) != 1 {
		t.Fatalf("解析计划: %v %s", err, raw)
	}
	var walk func(n planNode)
	walk = func(n planNode) {
		if n.Relation == "subscription_credentials" && n.Type == "Seq Scan" {
			t.Fatalf("通用计划在整张扫 subscription_credentials（缺按订阅查销毁凭据的索引）：\n%s", raw)
		}
		for _, c := range n.Plans {
			walk(c)
		}
	}
	walk(plans[0].Plan)
}

type planNode struct {
	Type     string     `json:"Node Type"`
	Relation string     `json:"Relation Name"`
	Plans    []planNode `json:"Plans"`
}
