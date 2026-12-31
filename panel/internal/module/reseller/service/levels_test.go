package service

import (
	"testing"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
)

// 表：花满 ¥5,000 → 6.2 折（3800），花满 ¥10,000 → 6 折（4000）。「满」含门槛本身，差 1 分不算。
func TestLevelDiscountBoundary(t *testing.T) {
	levels := []settingssvc.ResellerLevel{{Spend: 500000, DiscountBP: 3800}, {Spend: 1000000, DiscountBP: 4000}}
	for _, c := range []struct {
		spent int64
		want  int
	}{{0, 0}, {499999, 0}, {500000, 3800}, {670700, 3800}, {999999, 3800}, {1000000, 4000}, {2000000, 4000}} {
		if got := levelDiscount(levels, c.spent); got != c.want {
			t.Errorf("上月 %d 分：要 %d，得到 %d", c.spent, c.want, got)
		}
	}
	// 专属 6.5 折（3500）时表里有更优惠的；专属 5.8 折（4200）时没有，空表也没有：这两种不查库
	if !betterLevel(levels, 3500) || betterLevel(levels, 4200) || betterLevel(nil, 0) {
		t.Fatal("betterLevel 判错")
	}
}
