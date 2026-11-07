package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"

	nodesvc "github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/testkit"
)

// import-xboard-nodes 的真实写入：已有节点搬排序、倍率、标签、权限组（只补不删），缺的建成草稿并带入口中转，隐藏的不迁。
func TestImportXboardNodes(t *testing.T) {
	d := testkit.DB(t)
	_, rdb := testkit.Redis(t)
	r := &runtime{cfg: testConfig(t), log: zap.NewNop(), db: d, redis: rdb}
	svc, err := buildServices(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(svc.close)
	ctx := testkit.TxCtx(t, d)
	ctx = authn.With(ctx, authn.Principal{UserID: uuid.New(), SessionID: "import-xboard-nodes-test", Audience: authn.AudienceAdmin})

	poolA, err := svc.node.CreatePool(ctx, nodesvc.PoolCreate{Name: "导入测试甲"})
	if err != nil {
		t.Fatal(err)
	}
	poolB, err := svc.node.CreatePool(ctx, nodesvc.PoolCreate{Name: "导入测试乙"})
	if err != nil {
		t.Fatal(err)
	}
	codes := map[uuid.UUID]string{}
	pools, err := svc.node.ListPools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pools {
		codes[p.ID] = p.Code
	}
	kp, err := svc.node.NewRealityKeypair()
	if err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`{"security":"reality","flow":"xtls-rprx-vision","network":"tcp","reality_settings":{"server_name":"www.example.com","dest":"www.example.com:443","private_key":%q,"public_key":%q,"short_id":%q}}`, kp.PrivateKey, kp.PublicKey, kp.ShortID)
	xbCfg := fmt.Sprintf(`{"tls":2,"flow":"xtls-rprx-vision","network":"tcp","reality_settings":{"server_name":"www.example.com","server_port":"443","private_key":%q,"public_key":%q,"short_id":%q}}`, kp.PrivateKey, kp.PublicKey, kp.ShortID)
	have, err := svc.node.CreateNode(ctx, nodesvc.NodeInput{Name: "测试节点甲", NodeType: "vless", ServerPort: 443, PoolIDs: []uuid.UUID{poolA}, ProtocolConfig: []byte(cfg)})
	if err != nil {
		var e *errs.Error
		if errors.As(err, &e) {
			t.Fatalf("%v %v", err, e.Fields)
		}
		t.Fatal(err)
	}

	on := intp(1)
	nodes := []xbNode{
		{ID: 1, Type: "vless", Name: "🇭🇰测试节点甲", Rate: "1.50", Sort: 20, Show: 1, Enabled: on, MachineID: i64p(1), GroupIDs: []int64{1, 2}, Tags: []string{"IEPL"}},
		{ID: 2, Type: "vless", Name: "🇯🇵测试草稿", Rate: "2.00", Sort: 30, Show: 1, Enabled: on, MachineID: i64p(9), GroupIDs: []int64{2}, Tags: []string{"极速"}, ProtocolSettings: []byte(xbCfg), Host: "entry.example.test", Port: "443", ServerPort: 2053},
		{ID: 3, Type: "vless", Name: "测试隐藏", ProtocolSettings: []byte(xbCfg), Rate: "1", Sort: 40, Show: 0, Enabled: on, MachineID: i64p(9), GroupIDs: []int64{2}},
		{ID: 4, Type: "vless", Name: "测试占位入口", ProtocolSettings: []byte(xbCfg), Rate: "1", Sort: 50, Show: 1, Enabled: on, MachineID: i64p(9), GroupIDs: []int64{2}, Host: "Skip.Example.Test", Port: "443", ServerPort: 2053},
	}
	rep, err := runXbNodeImport(ctx, svc, nodes, map[int64]string{1: codes[poolA], 2: codes[poolB]}, []string{"skip.example.test"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Updated != 1 || rep.Drafts != 2 || rep.Skipped != 1 || rep.SortSet != 1 || rep.RateSet != 1 || rep.TagsSet != 1 || rep.PoolAdd != 1 || rep.Relays != 1 || len(rep.Failures) != 0 {
		t.Fatalf("汇总不对：%+v", rep)
	}

	got, err := svc.node.GetAdminNode(ctx, have.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SortOrder != 20 || !got.TrafficRate.Equal(decimal.RequireFromString("1.5")) || len(got.Tags) != 1 || len(got.PoolIDs) != 2 {
		t.Fatalf("已有节点没搬对：sort=%d rate=%s tags=%v pools=%v", got.SortOrder, got.TrafficRate, got.Tags, got.PoolIDs)
	}
	rows, _, err := svc.node.QueryNodes(ctx, nodesvc.NodeQuery{Search: "测试草稿", Limit: 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("草稿应有 1 个：%v %v", rows, err)
	}
	dr := rows[0]
	if dr.ServingStatus != nodesvc.NodeDraft || dr.SortOrder != 30 || dr.RelayCount != 1 || dr.CountryCode == nil || *dr.CountryCode != "JP" || dr.Delivered {
		t.Fatalf("草稿不对（要草稿、不下发、带国家与 1 条中转）：%+v", dr)
	}
	if len(dr.Pools) != 1 || dr.Pools[0].ID != poolB {
		t.Fatalf("草稿权限组不对：%+v", dr.Pools)
	}
	ph, _, err := svc.node.QueryNodes(ctx, nodesvc.NodeQuery{Search: "测试占位入口", Limit: 10})
	if err != nil || len(ph) != 1 || ph[0].ServingStatus != nodesvc.NodeDraft || ph[0].RelayCount != 0 {
		t.Fatalf("占位入口的草稿应建出但不带中转：%+v %v", ph, err)
	}
	if hid, _, _ := svc.node.QueryNodes(ctx, nodesvc.NodeQuery{Search: "测试隐藏", Limit: 10}); len(hid) != 0 {
		t.Fatal("隐藏的不该被建出来")
	}
}
