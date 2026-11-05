package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/commission/model"
	ledgersvc "github.com/aegispanel/aegis/internal/module/ledger/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/money"
)

// OpeningSourceXboard 是期初佣金的来源：七七云（Xboard）迁入。
const OpeningSourceXboard = "xboard"

// ErrOpeningInsufficient 是迁入时用户的余额不够把这笔佣金搬回佣金科目（迁入的钱已被花掉一部分，需要人工核对）。
var ErrOpeningInsufficient = errs.Newf(errs.Conflict, "用户余额不足，无法把迁入佣金搬回可提现佣金，请先核对账本")

// ImportOpening 给迁入的账号记期初可提现佣金：借 用户余额 / 贷 可提现佣金（commission_opening），写 commission_openings。
// 迁入时旧站的余额与佣金被合并记进了余额，这里把佣金那部分搬回佣金科目，让它能提现、与余额分开。
// 同一人同一来源只记一次，已记过返回 false；金额必须为正、至多两位小数。
func (s *Service) ImportOpening(ctx context.Context, userID uuid.UUID, amount decimal.Decimal, source string) (bool, error) {
	if !amount.IsPositive() || money.Check(amount) != nil {
		return false, errs.Invalid(map[string]string{"amount": "金额必须大于 0，最多两位小数"})
	}
	if source != OpeningSourceXboard {
		return false, errs.Invalid(map[string]string{"source": "不认识的来源"})
	}
	done := false
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.repo.LockUser(ctx, userID); err != nil {
			return err
		}
		if err := s.rejectDeleted(ctx, userID); err != nil {
			return err
		}
		exists, err := s.repo.OpeningExists(ctx, userID, source)
		if err != nil || exists {
			return err
		}
		id, err := newID()
		if err != nil {
			return err
		}
		txnID, err := s.ledger.Post(ctx, ledgersvc.Posting{
			Kind:       ledgersvc.KindCommissionOpening,
			SourceType: SourceCommissionOpening,
			SourceID:   id,
			Memo:       "迁入的邀请佣金，搬回可提现佣金",
			Legs: []ledgersvc.Leg{
				{Account: ledgersvc.UserAccount(ledgersvc.UserBalance, userID), Direction: ledgersvc.Debit, Amount: amount},
				{Account: ledgersvc.UserAccount(ledgersvc.UserCommissionAvailable, userID), Direction: ledgersvc.Credit, Amount: amount},
			},
		})
		if err != nil {
			if errors.Is(err, ledgersvc.ErrInsufficientBalance) {
				return ErrOpeningInsufficient
			}
			return err
		}
		if err := s.repo.InsertOpening(ctx, &model.Opening{ID: id, UserID: userID, Amount: amount, Source: source, LedgerTxnID: txnID}); err != nil {
			return err
		}
		done = true
		return s.audit.Write(ctx, auditsvc.Event{
			Action:       ActionOpeningImported,
			ResourceType: ResourceLedgerTransaction,
			ResourceID:   &txnID,
			Data:         map[string]any{"amount": amount.StringFixed(2), "source": source},
		})
	})
	return done && err == nil, err
}

func newID() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.Internal, err)
	}
	return id, nil
}
