package hysteria2

import "testing"

func TestBudgetShare(t *testing.T) {
	cases := []struct {
		capBPS uint64
		n      int
		want   uint64
	}{
		{6_250_000, 1, 6_250_000},
		{6_250_000, 2, 3_125_000},
		{6_250_000, 10, 625_000},
		{6_250_000, 100, minBrutalShareBPS},
		{0, 3, minBrutalShareBPS},
	}
	for _, tc := range cases {
		if got := budgetShare(tc.capBPS, tc.n); got != tc.want {
			t.Fatalf("budgetShare(%d, %d) = %d, want %d", tc.capBPS, tc.n, got, tc.want)
		}
	}
}

func TestBrutalAllot(t *testing.T) {
	// 份额永远不超过这条连接自己的 base。
	if got := brutalAllot(20_000_000, 3_125_000); got != 3_125_000 {
		t.Fatalf("allot=%d, want 3125000", got)
	}
	if got := brutalAllot(2_000_000, 3_125_000); got != 2_000_000 {
		t.Fatalf("allot=%d, want 2000000", got)
	}
}
