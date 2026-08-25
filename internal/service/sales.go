package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

type SaleService struct {
	deps           Dependencies
	idempotencyTTL time.Duration
}

func NewSales(deps Dependencies) (*SaleService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	return &SaleService{deps: deps, idempotencyTTL: 24 * time.Hour}, nil
}

type RedeemInput struct {
	ConsignmentID, ExpectedVersion int64
	Quantity                       int
	IdempotencyKey                 string
}

func (s *SaleService) Redeem(ctx context.Context, meta RequestMeta, input RedeemInput) (domain.Sale, error) {
	if err := meta.Require(domain.RoleStore); err != nil {
		return domain.Sale{}, err
	}
	if input.IdempotencyKey == "" {
		return domain.Sale{}, apperror.Validation("idempotency key is required")
	}
	fingerprint, err := requestHash(input)
	if err != nil {
		return domain.Sale{}, err
	}
	now := s.deps.Clock.Now()
	reference, err := newReference("SL", now)
	if err != nil {
		return domain.Sale{}, err
	}
	var sale domain.Sale
	err = s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		record, findErr := tx.IdempotencyByKey(ctx, meta.Principal.User.ID, "redeem_sale", input.IdempotencyKey)
		if findErr == nil {
			if record.RequestHash != fingerprint {
				return apperror.Conflict("idempotency key was used for a different request")
			}
			return decodeResult(record.ResponseJSON, &sale)
		}
		if !apperror.IsCode(findErr, apperror.CodeNotFound) {
			return findErr
		}
		consignment, err := tx.ConsignmentByID(ctx, input.ConsignmentID)
		if err != nil {
			return err
		}
		if consignment.StoreUserID != meta.Principal.User.ID {
			return apperror.Forbidden("consignment belongs to another store")
		}
		if consignment.Version != input.ExpectedVersion {
			return apperror.Conflict("consignment version changed")
		}
		updated, err := consignment.Sell(input.Quantity, now)
		if err != nil {
			return err
		}
		if err := tx.UpdateConsignment(ctx, updated, input.ExpectedVersion); err != nil {
			return err
		}
		sale = domain.Sale{Reference: reference, ConsignmentID: consignment.ID, BatchID: consignment.BatchID, StoreUserID: consignment.StoreUserID, Quantity: input.Quantity, GrossCents: int64(input.Quantity) * consignment.UnitPriceCents, OccurredAt: now, CreatedAt: now}
		sale, err = tx.CreateSale(ctx, sale)
		if err != nil {
			return err
		}
		payload, err := json.Marshal(sale)
		if err != nil {
			return err
		}
		record = repository.IdempotencyRecord{ActorUserID: meta.Principal.User.ID, Operation: "redeem_sale", Key: input.IdempotencyKey, RequestHash: fingerprint, ResultRef: sale.Reference, ResponseJSON: string(payload), CreatedAt: now, ExpiresAt: now.Add(s.idempotencyTTL)}
		if err := tx.CreateIdempotency(ctx, record); err != nil {
			return err
		}
		if err := tx.AppendBatchEvent(ctx, sale.BatchID, "sale_redeemed", meta.Principal.User.DisplayName, "visitor", input.Quantity, meta.Principal.User.ID, meta.RequestID, fmt.Sprintf(`{"sale":%q}`, sale.Reference), now); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "sale", sale.Reference, "redeem_sale", "{}", now))
	})
	return sale, err
}
