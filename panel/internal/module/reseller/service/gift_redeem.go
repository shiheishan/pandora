package service

// 分销礼品卡：客户这一侧（公共兑换页，免注册、不露站点品牌；xiaobai 12-13 定，12-19 下线旧密码卡）。
//
//   - 只认本店管理的卡：免密码，兑换成普通分销订阅。已兑换的卡再输一次就取回那份订阅当前的链接（xiaobai 12-20 定），不扣款、不另开。
//   - 旧密码卡（shop_managed 为假）不再能预览、兑换：与卡密不存在、已作废、没取出过回同一句话，不让人借报错探卡密。
//   - 预览 PreviewGiftCard：兑换前先看是什么套餐；已兑换的卡也给套餐并标 redeemed。

import (
	"context"
	"errors"
	"regexp"

	"github.com/google/uuid"

	ordersvc "github.com/aegispanel/aegis/internal/module/order/service"
	"github.com/aegispanel/aegis/internal/module/reseller/model"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// ErrGiftCodeUnusable 是卡密用不了：输错、已作废、还没交到客户手里、旧密码卡，一律这一句（已兑换的能取回，不走这里）。
var ErrGiftCodeUnusable = errs.Newf(errs.Conflict, "这个兑换码用不了：可能输错了或已作废。请核对后再试，或联系卖家。")

// GiftPreview 是兑换前看到的那张卡：套餐与流量；Redeemed 为真是已经兑换过。
type GiftPreview struct {
	PlanName     string
	Permanent    bool
	TrafficLimit *int64
	Redeemed     bool
}

// PreviewGiftCard 兑换前看卡：输错、已退款、还没取出过的一律 ErrGiftCodeUnusable。不给链接。
func (s *Service) PreviewGiftCard(ctx context.Context, code string) (GiftPreview, error) {
	body, ok := normalizeGift(code, giftCodeLen)
	if !ok {
		return GiftPreview{}, ErrGiftCodeUnusable
	}
	card, found, err := s.repo.GiftCardByCode(ctx, s.giftHash(giftHashCode, body))
	if err != nil {
		return GiftPreview{}, err
	}
	if !found || !giftAccessible(ctx, card) {
		return GiftPreview{}, ErrGiftCodeUnusable
	}
	if card.RedeemedAt == nil {
		q, err := s.currentGiftQuote(ctx, card, 0)
		if err != nil {
			return GiftPreview{}, err
		}
		return GiftPreview{PlanName: q.PlanName, Permanent: q.Permanent, TrafficLimit: q.TrafficLimit}, nil
	}
	v, err := s.subs.GiftCardView(ctx, card.SubscriptionID, card.ResellerID)
	if err != nil {
		return GiftPreview{}, err
	}
	return GiftPreview{PlanName: v.PlanName, Permanent: v.Permanent, TrafficLimit: v.TrafficLimit, Redeemed: true}, nil
}

type shopOwnerKey struct{}

// WithShopOwner 只由已核实店铺绑定的中间件设置。平台入口不设置。
func WithShopOwner(ctx context.Context, owner ShopBinding) context.Context {
	return context.WithValue(ctx, shopOwnerKey{}, owner)
}

// giftAccessible：本店管理、取出过、没作废的卡；店铺域名上只认本店的。
func giftAccessible(ctx context.Context, card model.GiftCard) bool {
	shop, bound := ctx.Value(shopOwnerKey{}).(ShopBinding)
	return card.ShopManaged && card.VoidedAt == nil && card.RevealedAt != nil && (!bound || card.ResellerID == shop.Owner)
}

func (s *Service) lockGiftShop(ctx context.Context) error {
	shop, bound := ctx.Value(shopOwnerKey{}).(ShopBinding)
	if !bound {
		return nil
	}
	ok, err := s.repo.LockShopBinding(ctx, shop.Owner, shop.Challenge, shop.Host)
	if err != nil {
		return err
	}
	if !ok {
		return ErrGiftCodeUnusable
	}
	return nil
}

// GiftSubscriptionID 仅允许本店用完整卡密定位自己管理的订阅。
func (s *Service) GiftSubscriptionID(ctx context.Context, code string) (uuid.UUID, error) {
	p, err := s.requireReseller(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	body, ok := normalizeGift(code, giftCodeLen)
	if !ok {
		return uuid.Nil, errGiftCardMissing
	}
	c, found, err := s.repo.GiftCardByCode(ctx, s.giftHash(giftHashCode, body))
	if err != nil {
		return uuid.Nil, err
	}
	if !found || !c.ShopManaged || c.ResellerID != p.UserID || c.RedeemedAt == nil {
		return uuid.Nil, errGiftCardMissing
	}
	return c.SubscriptionID, nil
}

var retryTokenPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// RedeemGiftCard 兑换时锁卡，扣款、开订阅、清卡密与记录重试凭证一起提交。
func (s *Service) RedeemGiftCard(ctx context.Context, code, retryToken string) (subsvc.GiftCardView, error) {
	body, ok := normalizeGift(code, giftCodeLen)
	if !ok {
		return subsvc.GiftCardView{}, ErrGiftCodeUnusable
	}
	hash := s.giftHash(giftHashCode, body)
	card, found, err := s.repo.GiftCardByCode(ctx, hash)
	if err != nil {
		return subsvc.GiftCardView{}, err
	}
	if !found || !giftAccessible(ctx, card) {
		return subsvc.GiftCardView{}, ErrGiftCodeUnusable
	}
	if !retryTokenPattern.MatchString(retryToken) {
		return subsvc.GiftCardView{}, errs.Newf(errs.ValidationFailed, "请刷新页面后重新兑换")
	}
	if card.RedeemedAt != nil {
		return s.redeemAgain(ctx, card)
	}
	var again *model.GiftCard
	var view subsvc.GiftCardView
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		owner, err := s.lockActive(ctx, card.ResellerID)
		if err != nil {
			if errors.Is(err, errSuspended) || errors.Is(err, errNotReseller) {
				return errGiftUnavailable
			}
			return err
		}
		if err := s.lockGiftShop(ctx); err != nil {
			return err
		}
		c, ok, err := s.repo.LockGiftCardByCode(ctx, hash)
		if err != nil {
			return err
		}
		if !ok || !giftAccessible(ctx, c) || c.ResellerID != card.ResellerID {
			return ErrGiftCodeUnusable
		}
		if c.RedeemedAt != nil {
			// 两次请求并发（网络重试）：后到的按取回处理
			again = &c
			return nil
		}
		if err := s.settleGift(ctx, &c, owner); err != nil {
			return err
		}
		view, err = s.subs.GiftCardView(ctx, c.SubscriptionID, c.ResellerID)
		if err != nil {
			return err
		}
		if view.Link == "" {
			return errGiftUnavailable
		}
		c.RetryHash = s.retryHash(c, retryToken, view.Link)
		if ok, err := s.repo.RedeemGiftCard(ctx, c, s.clock()); err != nil {
			return err
		} else if !ok {
			return ErrGiftCodeUnusable
		}
		return s.writeAudit(ctx, ActionGiftCardRedeemed, resourceGiftCard, c.ID, map[string]any{
			"pay_on_redeem": c.PayOnRedeem, "unit_price": c.UnitPrice.StringFixed(2),
			"reseller_id": c.ResellerID.String(), "subscription_id": c.SubscriptionID.String(),
		})
	})
	if err != nil {
		return subsvc.GiftCardView{}, err
	}
	if again != nil {
		return s.redeemAgain(ctx, *again)
	}
	return view, nil
}

var errGiftUnavailable = errs.Newf(errs.Conflict, "店家暂时无法开通这份套餐，兑换码未使用。请联系店家后重试。")

func (s *Service) currentGiftQuote(ctx context.Context, c model.GiftCard, discount int) (ordersvc.GiftQuote, error) {
	b, err := s.repo.GiftBatch(ctx, c)
	if err != nil {
		return ordersvc.GiftQuote{}, err
	}
	return s.orders.GiftQuote(ctx, c.ResellerID, b.PlanID, b.PriceID, discount, true)
}

// settleGift 只在锁住分销商和未兑新卡后调用。订阅、账本和卡密随外层事务一起提交。
func (s *Service) settleGift(ctx context.Context, c *model.GiftCard, owner model.Reseller) error {
	cfg, err := s.settings.ResellerSettings(ctx)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return errGiftUnavailable
	}
	if err := s.subs.ResellerReady(ctx); err != nil {
		return err
	}
	start, err := s.dayStart(ctx, s.clock())
	if err != nil {
		return err
	}
	b, err := s.repo.GiftBatch(ctx, *c)
	if err != nil {
		return err
	}
	discount, err := s.effectiveDiscount(ctx, owner, cfg)
	if err != nil {
		return err
	}
	q, err := s.orders.GiftQuote(ctx, c.ResellerID, b.PlanID, b.PriceID, discount, true)
	if err != nil {
		return err
	}
	quotas, tier, err := s.pricingTerms(ctx, owner)
	if err != nil {
		return err
	}
	got, err := s.orders.OpenResellerBatch(ctx, ordersvc.ResellerBatch{
		UserID: c.ResellerID, PlanID: b.PlanID, PriceID: q.PriceID, Labels: []string{""},
		DiscountBP: discount, DailyLimit: dailyLimitOf(owner, cfg), Quotas: quotas, Tier: tier, DayStart: start, Actor: ordersvc.Actor{Kind: ordersvc.ActorSystem},
	})
	if err != nil {
		if errors.Is(err, ordersvc.ErrResellerBalance) {
			return errGiftUnavailable
		}
		return err
	}
	// 卡上记实扣：只开一份，用了折扣额度时 Total 比平时单价 UnitPrice 少
	c.SubscriptionID, c.UnitPrice = got.SubscriptionIDs[0], got.Total
	return nil
}

// retryHash 只为满足库约束（兑换后必有 retry_hash）照写；12-20 起取回不再核对它，清掉列与约束要另写迁移。
func (s *Service) retryHash(card model.GiftCard, token, link string) []byte {
	return s.giftHash("retry:", card.ID.String()+":"+token+":"+link)
}

var errGiftSubscriptionStopped = errs.Newf(errs.Conflict, "这份订阅已被卖家停用，不能再取回链接。请联系卖家。")

// redeemAgain 是已兑换的卡再输一次：给回那份订阅当前的链接（卖家换过链接就是新的），已停用的说清楚找卖家。
// 卡密本身就是凭证：店铺域名上照旧只认本店、经同一套按 IP 限频。
func (s *Service) redeemAgain(ctx context.Context, card model.GiftCard) (subsvc.GiftCardView, error) {
	var v subsvc.GiftCardView
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.lockGiftShop(ctx); err != nil {
			return err
		}
		var err error
		v, err = s.subs.GiftCardView(ctx, card.SubscriptionID, card.ResellerID)
		return err
	})
	if errors.Is(err, subsvc.ErrNotFound) || (err == nil && v.Link == "") {
		return subsvc.GiftCardView{}, errGiftSubscriptionStopped
	}
	if err != nil {
		return subsvc.GiftCardView{}, err
	}
	return v, nil
}
