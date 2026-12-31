package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/module/order/model"
)

// 部分退款从最新的付费单往前摊：上月 30 号开 6.50、本月 2 号续 6.20，本月销毁按剩余价值退 7.00：
// 本月那张摊满 6.20，上月那张只摊 0.80；取消的单不摊。
func TestRefundInNewestFirst(t *testing.T) {
	dec := decimal.RequireFromString
	dec1, jan1, feb1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	old := model.Order{ID: uuid.Must(uuid.NewV7()), Channel: ChannelReseller, Status: StatusFulfilled, SubtotalAmount: dec("6.50"), TotalAmount: dec("6.50"), CreatedAt: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	renew := model.Order{ID: uuid.Must(uuid.NewV7()), Channel: ChannelReseller, Status: StatusFulfilled, SubtotalAmount: dec("6.20"), TotalAmount: dec("6.20"), CreatedAt: time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)}
	dead := model.Order{ID: uuid.Must(uuid.NewV7()), Channel: ChannelReseller, Status: StatusCancelled, SubtotalAmount: dec("9.00"), TotalAmount: dec("9.00"), CreatedAt: time.Date(2027, 1, 3, 12, 0, 0, 0, time.UTC)}
	ids := []uuid.UUID{old.ID, renew.ID, dead.ID}
	by := map[uuid.UUID]model.Order{old.ID: old, renew.ID: renew, dead.ID: dead}
	if got := refundIn(dec("7.00"), ids, by, dec1, jan1); !got.Equal(dec("0.80")) {
		t.Fatalf("上月应只减 0.80，得到 %s", got)
	}
	if got := refundIn(dec("7.00"), ids, by, jan1, feb1); !got.Equal(dec("6.20")) {
		t.Fatalf("本月应减 6.20，得到 %s", got)
	}
	// 本月那份改由分站续（售价 15.00、拿货价 6.20），待激活原数退 12.70：分站单只吃拿货价 6.20，上月那张退满 6.50
	cost := dec("6.20")
	shop := model.Order{ID: uuid.Must(uuid.NewV7()), Channel: ChannelShop, Status: StatusFulfilled, SubtotalAmount: dec("15.00"), TotalAmount: dec("15.00"), ShopCost: &cost, CreatedAt: renew.CreatedAt}
	by[shop.ID] = shop
	if got := refundIn(dec("12.70"), []uuid.UUID{old.ID, shop.ID}, by, dec1, jan1); !got.Equal(dec("6.50")) {
		t.Fatalf("分站单只摊拿货价，上月应减 6.50，得到 %s", got)
	}
}
