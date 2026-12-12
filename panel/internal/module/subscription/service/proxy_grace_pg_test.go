package service

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// 双凭据宽限期的订阅侧全链路 PG18 测试：
//  1. 订阅拉取只输出新 proxy_uuid（永不输出旧宽限 proxy_uuid）；
//  2. 流量入账对账：同一批次同时上报主 node_uid 与影子 grace_node_uid，以及宽限到期回收后迟到的 grace_node_uid 流量，
//     全部精确扣在同一 subscription_id 名下（差值 0 字节，无 ON CONFLICT 二次更新错误）；
//  3. 全部按 node_uid 反查的接口（SubscriptionIDsByNodeUIDs、SubscriptionsByNodeUIDs、NodeUIDsByUser、SubscriptionsByUID）
//     在宽限期内与到期回收后均能识别 grace_node_uid；
//  4. MyRotate / AdminRotate / 入内鬼组 RotateNodeIdentities / AdminTerminate 均立即结束宽限（不留旧凭据后门）；
//  5. 彻底删除用户（user_purge_counts / purge_user_data）连同 grace_node_uid 的访问留证、分流审计与宽限表行一并清除。
func TestProxyUUIDGracePullBillingLookupsAndPurgePG(t *testing.T) {
	de, ctx, user, sub, token := setupPull(t)
	oldProxy := proxyUUIDOf(t, de.env, ctx, sub.ID)
	serverA := uuid.New()

	n, err := de.svc.RotateProxyUUIDsWithGrace(ctx, []uuid.UUID{sub.ID}, 24*time.Hour, []uuid.UUID{serverA})
	if err != nil || n != 1 {
		t.Fatalf("RotateProxyUUIDsWithGrace: n=%d err=%v", n, err)
	}
	newProxy := proxyUUIDOf(t, de.env, ctx, sub.ID)
	if newProxy == oldProxy {
		t.Fatal("proxy_uuid 未更新")
	}

	// 1) 在途宽限出现在 ServingSubscriptions，且带排除服务器
	serving, err := de.svc.ServingSubscriptions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var gotServing *ServingSubscription
	for i := range serving {
		if serving[i].ID == sub.ID {
			gotServing = &serving[i]
			break
		}
	}
	if gotServing == nil || gotServing.Grace == nil {
		t.Fatalf("ServingSubscriptions 未带出在途宽限: %+v", gotServing)
	}
	graceUID := gotServing.Grace.NodeUID
	if graceUID <= 0 || graceUID == sub.NodeUID || gotServing.Grace.ProxyUUID != oldProxy {
		t.Fatalf("宽限字段异常: %+v", gotServing.Grace)
	}
	if !slices.Equal(gotServing.Grace.ExcludedServerIDs, []uuid.UUID{serverA}) {
		t.Fatalf("ExcludedServerIDs = %v, want [%s]", gotServing.Grace.ExcludedServerIDs, serverA)
	}

	// 2) 拉取订阅：渲染结果只含新 proxy_uuid，不含旧 proxy_uuid
	pulled, err := pull(de, ctx, token, testPrefix)
	if err != nil {
		t.Fatalf("Pull: %v", err)
	}
	body := string(pulled.Body)
	if !strings.Contains(body, newProxy.String()) {
		t.Fatalf("拉取正文未包含新 proxy_uuid %s", newProxy)
	}
	if strings.Contains(body, oldProxy.String()) {
		t.Fatalf("拉取正文不应暴露旧宽限 proxy_uuid %s", oldProxy)
	}

	// 3) 同一批次内同时上报 old_uuid(grace_node_uid) 400B + new_uuid(node_uid) 600B：精确入账 1000B（差值 0B）
	nodeID := uuid.New()
	mapped := chargeOK(t, de.env, ctx,
		TrafficCharge{UID: graceUID, NodeID: nodeID, Bytes: 400},
		TrafficCharge{UID: sub.NodeUID, NodeID: nodeID, Bytes: 600},
	)
	if mapped[graceUID] != sub.ID || mapped[sub.NodeUID] != sub.ID {
		t.Fatalf("扣量映射异常: %+v", mapped)
	}
	if used := chargeUsageTotal(t, de.env, ctx, sub.ID); used != 1000 {
		t.Fatalf("双凭据同批入账 = %d 字节，期望 1000 字节（差值 0）", used)
	}

	// 4) 推进时钟越过 24h 宽限期，执行 ExpireDue：只停名单下发，保留归属映射，迟到流量 350B 照常入账
	tAfterGrace := de.svc.clock().Add(25 * time.Hour)
	de.svc.now = func() time.Time { return tAfterGrace }
	st, err := de.svc.ExpireDue(ctx)
	if err != nil {
		t.Fatalf("ExpireDue: %v", err)
	}
	if st.EndedProxyGraces != 1 {
		t.Fatalf("EndedProxyGraces = %d, want 1", st.EndedProxyGraces)
	}
	servingAfter, err := de.svc.ServingSubscriptions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range servingAfter {
		if s.ID == sub.ID && s.Grace != nil {
			t.Fatalf("宽限到期后 ServingSubscriptions 不应继续下发 Grace: %+v", s.Grace)
		}
	}

	// 宽限回收后迟到的流量批次（350B）照常入账同一订阅
	lateMapped := chargeOK(t, de.env, ctx, TrafficCharge{UID: graceUID, NodeID: nodeID, Bytes: 350})
	if lateMapped[graceUID] != sub.ID {
		t.Fatalf("宽限到期后迟到流量找不到归属订阅: %+v", lateMapped)
	}
	var quotaConsumed int64
	if err := de.row(ctx, `SELECT consumed FROM quota_balances WHERE subscription_id = ?`, sub.ID).Scan(&quotaConsumed); err != nil {
		t.Fatal(err)
	}
	if used := chargeUsageTotal(t, de.env, ctx, sub.ID); used != 1350 || quotaConsumed != 1350 {
		t.Fatalf("含迟到流量累计入账 daily=%d quota=%d，期望均为 1350（差值 0）", used, quotaConsumed)
	}

	// 5) 其余全部 node_uid 反查点在宽限回收后仍认 grace_node_uid
	userUIDs, err := de.svc.NodeUIDsByUser(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(userUIDs, sub.NodeUID) || !slices.Contains(userUIDs, graceUID) {
		t.Fatalf("NodeUIDsByUser = %v，应同时含 %d 与 %d", userUIDs, sub.NodeUID, graceUID)
	}
	owners, err := de.svc.SubscriptionsByNodeUIDs(ctx, []int64{sub.NodeUID, graceUID})
	if err != nil {
		t.Fatal(err)
	}
	if len(owners) != 1 || owners[0].ID != sub.ID || owners[0].UserID != user {
		t.Fatalf("SubscriptionsByNodeUIDs = %+v，期望去重后唯一订阅 %s", owners, sub.ID)
	}
	watchRows, err := de.svc.SubscriptionsByUID(ctx, []int64{graceUID})
	if err != nil {
		t.Fatal(err)
	}
	if len(watchRows) != 1 || watchRows[0].SubscriptionID != sub.ID || watchRows[0].UID != graceUID {
		t.Fatalf("SubscriptionsByUID(graceUID) = %+v", watchRows)
	}

	// 6) 彻底删除已注销用户：purge_user_data 同时清除 grace_node_uid 的留证与审计及宽限表本身
	var srvID uuid.UUID
	var auditID int64
	if err := de.row(ctx, `INSERT INTO servers (name) VALUES ('grace-purge-srv') RETURNING id`).Scan(&srvID); err != nil {
		t.Fatal(err)
	}
	if err := de.row(ctx, `INSERT INTO audit_names (name) VALUES ('grace-purge-rule') RETURNING id`).Scan(&auditID); err != nil {
		t.Fatal(err)
	}
	de.exec(t, ctx, `INSERT INTO audit_daily (node_uid, day, audit_id, server_id, hits) VALUES (?, current_date, ?, ?, 5)`, graceUID, auditID, srvID)
	de.exec(t, ctx, `INSERT INTO access_packed_daily (node_uid, day, n, origin_ids, blob) VALUES (?, current_date, 1, '{1}', '\x0102')`, graceUID)
	de.exec(t, ctx, `UPDATE users SET status = 'deleted', deleted_at = now() WHERE id = ?`, user)
	var purgeJSON string
	if err := de.row(ctx, `SELECT purge_user_data(?)::text`, user).Scan(&purgeJSON); err != nil {
		t.Fatalf("purge_user_data: %v", err)
	}
	if left := countRows(t, de.env, ctx, `SELECT count(*) FROM subscription_proxy_graces WHERE grace_node_uid = ?`, graceUID); left != 0 {
		t.Fatalf("purge_user_data 后宽限表残留 %d 行", left)
	}
	if left := countRows(t, de.env, ctx, `SELECT count(*) FROM audit_daily WHERE node_uid = ?`, graceUID); left != 0 {
		t.Fatalf("purge_user_data 后 audit_daily(graceUID) 残留 %d 行", left)
	}
	if left := countRows(t, de.env, ctx, `SELECT count(*) FROM access_packed_daily WHERE node_uid = ?`, graceUID); left != 0 {
		t.Fatalf("purge_user_data 后 access_packed_daily(graceUID) 残留 %d 行", left)
	}
}

// 单份换链（MyRotate / AdminRotate）、移入内鬼组（RotateNodeIdentities）与后台终止（AdminTerminate）必须立即结束在途宽限。
func TestSingleRotateInsiderAndTerminateRevokeGraceImmediatelyPG(t *testing.T) {
	t.Run("MyRotate", func(t *testing.T) {
		de, ctx, user, sub := rotateSetup(t)
		if _, err := de.svc.RotateProxyUUIDsWithGrace(ctx, []uuid.UUID{sub.ID}, 24*time.Hour, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := de.svc.MyRotate(userCtx(ctx, user), sub.ID); err != nil {
			t.Fatal(err)
		}
		if active := countRows(t, de.env, ctx, `SELECT count(*) FROM subscription_proxy_graces WHERE subscription_id = ? AND ended_at IS NULL`, sub.ID); active != 0 {
			t.Fatalf("MyRotate 后仍有 %d 条在途宽限", active)
		}
	})

	t.Run("AdminRotate", func(t *testing.T) {
		de, ctx, _, sub := rotateSetup(t)
		admin := newUser(t, de.env, ctx)
		if _, err := de.svc.RotateProxyUUIDsWithGrace(ctx, []uuid.UUID{sub.ID}, 24*time.Hour, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := de.svc.AdminRotate(adminCtx(ctx, admin), sub.ID, "泄漏吊销"); err != nil {
			t.Fatal(err)
		}
		if active := countRows(t, de.env, ctx, `SELECT count(*) FROM subscription_proxy_graces WHERE subscription_id = ? AND ended_at IS NULL`, sub.ID); active != 0 {
			t.Fatalf("AdminRotate 后仍有 %d 条在途宽限", active)
		}
	})

	t.Run("InsiderGroup", func(t *testing.T) {
		de, ctx, user, sub := rotateSetup(t)
		if _, err := de.svc.RotateProxyUUIDsWithGrace(ctx, []uuid.UUID{sub.ID}, 24*time.Hour, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := de.svc.RotateNodeIdentities(ctx, user); err != nil {
			t.Fatal(err)
		}
		if active := countRows(t, de.env, ctx, `SELECT count(*) FROM subscription_proxy_graces WHERE subscription_id = ? AND ended_at IS NULL`, sub.ID); active != 0 {
			t.Fatalf("RotateNodeIdentities 后仍有 %d 条在途宽限", active)
		}
	})

	t.Run("AdminTerminate", func(t *testing.T) {
		de, ctx, _, sub := rotateSetup(t)
		admin := newUser(t, de.env, ctx)
		if _, err := de.svc.RotateProxyUUIDsWithGrace(ctx, []uuid.UUID{sub.ID}, 24*time.Hour, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := de.svc.AdminTerminate(adminCtx(ctx, admin), sub.ID, "违规终止"); err != nil {
			t.Fatal(err)
		}
		if active := countRows(t, de.env, ctx, `SELECT count(*) FROM subscription_proxy_graces WHERE subscription_id = ? AND ended_at IS NULL`, sub.ID); active != 0 {
			t.Fatalf("AdminTerminate 后仍有 %d 条在途宽限", active)
		}
	})
}
