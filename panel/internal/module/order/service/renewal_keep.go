package service

import (
	"context"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
)

// RenewalPrices 是续费保持原价设置的读取面（属 settings）；*settingssvc.Service 直接满足。每次现查库，改了下一次报价即生效。
type RenewalPrices interface {
	RenewalPrice(ctx context.Context) (settingssvc.RenewalPrice, error)
}

// UseRenewalPrices 接上续费保持原价设置（启动装配时调用，不并发安全）。
func (s *Service) UseRenewalPrices(p RenewalPrices) { s.renewPrices = p }

// renewalKeep 是这份订阅的保留价（catalog 的 KeepFor）：只从本人这份订阅的 price_id 与到期时间算，不收请求里的值。
// 开关关着、没装配（测试）或订阅没有价格记录时为 nil，续费照原来的规则取价。读设置出错照常返回错误，不当成关着悄悄按现价收。
func (s *Service) renewalKeep(ctx context.Context, sub subsvc.Subscription) (*catalogsvc.RenewalKeep, error) {
	days, err := s.keepDays(ctx)
	if err != nil {
		return nil, err
	}
	return catalogsvc.KeepFor(days, sub.Price.PriceID, sub.PeriodEnd), nil
}

// keepDays 是现在生效的保留天数：开关关着或没装配时为 0。一次预览里逐份取价的只读一次，各份用同一个开关状态。
func (s *Service) keepDays(ctx context.Context) (int, error) {
	if s.renewPrices == nil {
		return 0, nil
	}
	cfg, err := s.renewPrices.RenewalPrice(ctx)
	if err != nil {
		return 0, err
	}
	return cfg.ActiveKeepDays(), nil
}
