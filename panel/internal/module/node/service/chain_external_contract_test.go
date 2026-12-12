package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// 外部落地的面板与节点端契约：读 pdnd 的 outbound/testdata/chain_external_contract.json（pdnd 的
// TestChainExternalContract 用同一张表核对面板收下的必能构造出站）。这里核对面板按表收、拒。
func TestChainExternalMatchesPdndContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "pdnd", "outbound", "testdata", "chain_external_contract.json"))
	if err != nil {
		t.Fatalf("读 pdnd 的契约表: %v", err)
	}
	var table struct {
		Cases []struct {
			Name     string          `json:"name"`
			Type     string          `json:"type"`
			Settings json.RawMessage `json:"settings"`
			Panel    bool            `json:"panel"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Cases) < 10 {
		t.Fatalf("契约表只有 %d 条", len(table.Cases))
	}
	for _, c := range table.Cases {
		_, err := validateChainExternal(ChainExternal{Type: c.Type, Settings: c.Settings})
		if c.Panel && err != nil {
			t.Errorf("%s: 面板应收，实际 %v", c.Name, err)
		}
		if !c.Panel && err == nil {
			t.Errorf("%s: 面板应拒", c.Name)
		}
	}
}
