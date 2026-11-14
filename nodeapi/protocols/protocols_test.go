package protocols

import (
	"sort"
	"testing"
)

func TestDescriptorShape(t *testing.T) {
	all := All()
	if len(all) == 0 {
		t.Fatal("协议名单为空")
	}
	seen := map[string]bool{}
	for _, p := range all {
		if p.Name == "" || p.Status == "" || len(p.Networks) == 0 {
			t.Errorf("协议描述不完整: %+v", p)
		}
		if seen[p.Name] {
			t.Errorf("协议 %q 重复", p.Name)
		}
		seen[p.Name] = true
	}
	names := Names()
	if !sort.StringsAreSorted(names) || len(names) != len(all) {
		t.Fatalf("Names 应排序且与 All 等长: %v", names)
	}
	for name, schemes := range DNSProviders() {
		if len(schemes) == 0 {
			t.Errorf("托管商 %q 没有凭据方案", name)
		}
		for _, scheme := range schemes {
			if len(scheme) == 0 {
				t.Errorf("托管商 %q 有空的凭据方案", name)
			}
		}
	}
}

// 预留协议不进 All / Names（节点端能力矩阵与面板可下发名单），只进 ReservedNames。
func TestReservedProtocolsSeparated(t *testing.T) {
	reserved := ReservedNames()
	if !sort.StringsAreSorted(reserved) {
		t.Fatalf("ReservedNames 应排序: %v", reserved)
	}
	for _, want := range []string{"fless", "fraw", "hy3"} {
		found := false
		for _, name := range reserved {
			found = found || name == want
		}
		if !found {
			t.Errorf("预留名单缺 %q: %v", want, reserved)
		}
	}
	live := map[string]bool{}
	for _, name := range Names() {
		live[name] = true
	}
	for _, p := range All() {
		if p.Status == StatusReserved {
			t.Errorf("All 不应含预留协议 %q", p.Name)
		}
	}
	for _, name := range reserved {
		if live[name] {
			t.Errorf("预留协议 %q 不应在 Names 里", name)
		}
	}
}

func TestAllReturnsCopies(t *testing.T) {
	first := All()
	first[0].Networks[0] = "changed"
	if All()[0].Networks[0] == "changed" {
		t.Fatal("All 返回了内部切片")
	}
	providers := DNSProviders()
	delete(providers, "cloudflare")
	if _, ok := DNSProviders()["cloudflare"]; !ok {
		t.Fatal("DNSProviders 返回了内部 map")
	}
}
