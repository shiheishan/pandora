package outbound

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// chainExternalContractCase 是 testdata/chain_external_contract.json 的一条；面板 chain_external_contract_test.go 读同一张表。
type chainExternalContractCase struct {
	Name     string         `json:"name"`
	Type     string         `json:"type"`
	Settings map[string]any `json:"settings"`
	Panel    bool           `json:"panel"`
	Node     *bool          `json:"node"`
}

// 面板收下的外部落地，入口节点必能构造成出站（一个坏成员会让整份 Runtime 构造失败）；表里标了 node=false 的，
// 节点端同样拒（面板那边也拒，两端口径一致）。
func TestChainExternalContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "chain_external_contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []chainExternalContractCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Cases) < 10 {
		t.Fatalf("契约表只有 %d 条", len(table.Cases))
	}
	for _, c := range table.Cases {
		_, err := New(Options{Tag: "chain-1", Type: c.Type, Settings: c.Settings, Dialer: NewDirect("direct", "", nil)})
		if c.Panel && err != nil {
			t.Errorf("%s: 面板收的配置节点端构造失败：%v", c.Name, err)
		}
		if c.Node != nil && !*c.Node && err == nil {
			t.Errorf("%s: 节点端应拒绝", c.Name)
		}
		if c.Node != nil && *c.Node != c.Panel && c.Panel {
			t.Errorf("%s: 表写错了：面板收的节点端必须也收", c.Name)
		}
	}
}
