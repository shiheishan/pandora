package service

import (
	"testing"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/repo"
)

// 订阅按入口服务器能力过滤外部落地成员：不支持的去掉，自己的落地留着；成员全被去掉时整行去掉；不改入参。
func TestGateChainExternal(t *testing.T) {
	oldSrv, newSrv := uuid.New(), uuid.New()
	allowed := func(sid uuid.UUID, typ string) bool { return sid == newSrv && typ != "" }
	mixed := &repo.DeliveryChain{Members: []repo.DeliveryChainMember{{Code: 1}, {Code: 2, ExternalType: "socks"}}}
	onlyExt := &repo.DeliveryChain{Members: []repo.DeliveryChainMember{{Code: 3, ExternalType: "http"}}}
	rows := []repo.DeliveryNodeRow{
		{ServerID: oldSrv},
		{ServerID: oldSrv, Chain: mixed},
		{ServerID: oldSrv, Chain: onlyExt},
		{ServerID: newSrv, Chain: mixed},
	}
	got := gateChainExternal(rows, allowed)
	if len(got) != 3 {
		t.Fatalf("应剩 3 行（只有外部成员的旧入口整行去掉）：%d", len(got))
	}
	if got[0].Chain != nil {
		t.Fatal("普通节点行原样保留")
	}
	if m := got[1].Chain.Members; len(m) != 1 || m[0].Code != 1 {
		t.Fatalf("旧入口只留自己的落地：%+v", m)
	}
	if m := got[2].Chain.Members; len(m) != 2 {
		t.Fatalf("新入口外部成员照出：%+v", m)
	}
	if len(mixed.Members) != 2 || rows[1].Chain != mixed {
		t.Fatal("不能改入参里的链式组")
	}
}
