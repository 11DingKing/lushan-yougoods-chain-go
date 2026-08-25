package service

import (
	"context"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

type SettlementService struct{ deps Dependencies }

func NewSettlements(deps Dependencies) (*SettlementService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	return &SettlementService{deps: deps}, nil
}

func (s *SettlementService) ClosePeriod(ctx context.Context, meta RequestMeta, from, until time.Time) (domain.Settlement, error) {
	if err := meta.Require(domain.RoleSettlement); err != nil {
		return domain.Settlement{}, err
	}
	if !until.After(from) || until.After(s.deps.Clock.Now()) {
		return domain.Settlement{}, apperror.Validation("settlement period must be closed and non-empty")
	}
	reference, err := newReference("ST", s.deps.Clock.Now())
	if err != nil {
		return domain.Settlement{}, err
	}
	var settlement domain.Settlement
	err = s.deps.Store.Transact(context.Background(), func(tx repository.Tx) error {
		sales, err := tx.UnsettledSales(context.Background(), from, until)
		if err != nil {
			return err
		}
		if len(sales) == 0 {
			return apperror.NotFound("settlement period has no eligible sales")
		}
		var gross int64
		var split domain.Split
		ids := make([]int64, 0, len(sales))
		for _, sale := range sales {
			batch, err := tx.BatchByID(context.Background(), sale.BatchID)
			if err != nil {
				return err
			}
			part, err := domain.SplitGross(sale.GrossCents, batch.GrantID != nil)
			if err != nil {
				return err
			}
			gross += sale.GrossCents
			split.ProducerCents += part.ProducerCents
			split.StoreCents += part.StoreCents
			split.RightsCents += part.RightsCents
			ids = append(ids, sale.ID)
		}
		if err := split.Validate(gross); err != nil {
			return err
		}
		now := s.deps.Clock.Now()
		settlement = domain.Settlement{Reference: reference, PeriodStart: from.UTC(), PeriodEnd: until.UTC(), Split: split, GrossCents: gross, State: domain.SettlementDraft, Version: 1, CreatedAt: now}
		settlement, err = tx.CreateSettlement(context.Background(), settlement)
		if err != nil {
			return err
		}
		posted, err := settlement.Post(meta.Principal.User.ID, now)
		if err != nil {
			return err
		}
		if err := tx.UpdateSettlement(context.Background(), posted, settlement.Version); err != nil {
			return err
		}
		settlement = posted
		if err := tx.AssignSalesToSettlement(context.Background(), ids, settlement.ID); err != nil {
			return err
		}
		return tx.AppendAudit(context.Background(), audit.Success(meta.Principal.User.ID, meta.RequestID, "settlement", reference, "close_period", fmt.Sprintf(`{"sales":%d,"gross_cents":%d}`, len(ids), gross), now))
	})
	return settlement, err
}
