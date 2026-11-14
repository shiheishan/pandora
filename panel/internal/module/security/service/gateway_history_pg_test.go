package service

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/pkg/crypto"
	"github.com/aegispanel/aegis/internal/pkg/testkit"
	"github.com/google/uuid"
)

func TestGatewayHistoryImportPG(t *testing.T) {
	e := newPGEnv(t)
	sealer, err := crypto.NewSealer(bytes.Repeat([]byte{0x42}, 32), 1)
	if err != nil {
		t.Fatal(err)
	}
	e.svc.UseDefenseSealer(sealer)
	user := e.user("history-owner@example.test")
	batch := uuid.New()
	row := GatewayImportRow{Source: "qiqiyun", SourceID: "qiqiyun:request:1", Kind: "request", At: e.svc.clock().Add(-time.Hour), UserID: &user, IP: "::ffff:127.0.0.1", Summary: "历史拉取", Evidence: json.RawMessage(`{"status":200,"action":"allow"}`)}
	r, err := e.svc.ImportGatewayHistory(e.ctx, batch, []GatewayImportRow{row}, false)
	if err != nil || r.Added != 1 {
		t.Fatalf("演练: %+v %v", r, err)
	}
	list, err := e.svc.ListGatewayHistory(e.ctx, GatewayHistoryFilter{Limit: 50})
	if err != nil || list.Total != 0 {
		t.Fatalf("演练不能写入: %+v %v", list, err)
	}
	r, err = e.svc.ImportGatewayHistory(e.ctx, batch, []GatewayImportRow{row}, true)
	if err != nil || r.Added != 1 {
		t.Fatalf("导入: %+v %v", r, err)
	}
	r, err = e.svc.ImportGatewayHistory(e.ctx, uuid.New(), []GatewayImportRow{row}, true)
	if err != nil || r.Added != 0 || r.Existing != 1 {
		t.Fatalf("重复: %+v %v", r, err)
	}
	list, err = e.svc.ListGatewayHistory(e.ctx, GatewayHistoryFilter{UserID: &user, Limit: 50})
	if err != nil || list.Total != 1 || len(list.Rows) != 1 {
		t.Fatalf("按账号读: %+v %v", list, err)
	}
	got := list.Rows[0]
	if got.SourceQuality != "loopback" || got.IP != "127.0.0.1" || got.Email != "history-owner@example.test" || !bytes.Equal(got.Evidence, []byte(`{"action":"allow","status":200}`)) {
		t.Fatalf("还原: %+v", got)
	}
	var stored struct{ Evidence []byte }
	if err := testkit.DB(t).Conn(e.ctx).Raw("SELECT evidence FROM guard_gateway_history WHERE source_id = ?", row.SourceID).Scan(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored.Evidence, []byte("allow")) {
		t.Fatal("证据未封存")
	}
	row.Summary = "覆盖原始证据"
	if _, err = e.svc.ImportGatewayHistory(e.ctx, batch, []GatewayImportRow{row}, true); err == nil {
		t.Fatal("不同内容不能覆盖")
	}
	n, err := e.svc.RollbackGatewayHistory(e.ctx, batch)
	if err != nil || n != 1 {
		t.Fatalf("撤回: %d %v", n, err)
	}
	list, err = e.svc.ListGatewayHistory(e.ctx, GatewayHistoryFilter{Limit: 50})
	if err != nil || list.Total != 0 {
		t.Fatalf("撤回应为空: %+v %v", list, err)
	}
}
