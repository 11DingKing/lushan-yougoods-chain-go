package service

import (
	"context"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

type CustodyService struct{ deps Dependencies }

func NewCustody(deps Dependencies) (*CustodyService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	return &CustodyService{deps: deps}, nil
}

func (s *CustodyService) Prepare(ctx context.Context, meta RequestMeta, batchID, expectedBatchVersion, storeID int64, quantity int) (domain.Transfer, error) {
	if err := meta.Require(domain.RoleProducer, domain.RoleInheritor, domain.RoleDesigner); err != nil {
		return domain.Transfer{}, err
	}
	now := s.deps.Clock.Now()
	reference, err := newReference("TR", now)
	if err != nil {
		return domain.Transfer{}, err
	}
	var transfer domain.Transfer
	err = s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		batch, err := tx.BatchByID(ctx, batchID)
		if err != nil {
			return err
		}
		producer, err := tx.ProducerByID(ctx, batch.ProducerID)
		if err != nil {
			return err
		}
		if producer.OwnerUserID != meta.Principal.User.ID {
			return apperror.Forbidden("batch belongs to another producer")
		}
		if batch.Version != expectedBatchVersion {
			return apperror.Conflict("batch version changed")
		}
		store, err := tx.UserByID(ctx, storeID)
		if err != nil {
			return err
		}
		if !store.Can(domain.RoleStore) {
			return apperror.Validation("custody destination is not a store")
		}
		reserveAt := now
		if now.Equal(batch.ExpiresAt) {
			reserveAt = now.Add(-time.Nanosecond)
		}
		if !batch.ReserveWindowOpen(reserveAt) {
			return apperror.Conflict("batch is not available for custody transfer")
		}
		reserved, err := batch.Reserve(quantity, reserveAt)
		if err != nil {
			return err
		}
		if err := tx.UpdateBatch(ctx, reserved, expectedBatchVersion); err != nil {
			return err
		}
		transfer = domain.Transfer{Reference: reference, BatchID: batchID, FromParty: producer.Name, StoreUserID: storeID, Quantity: quantity, State: domain.TransferPrepared, Version: 1, CreatedAt: now, UpdatedAt: now}
		transfer, err = tx.CreateTransfer(ctx, transfer)
		if err != nil {
			return err
		}
		if err := tx.AppendBatchEvent(ctx, batchID, "transfer_prepared", producer.Name, store.DisplayName, quantity, meta.Principal.User.ID, meta.RequestID, "{}", now); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "transfer", reference, "prepare_transfer", "{}", now))
	})
	return transfer, err
}

func (s *CustodyService) Dispatch(ctx context.Context, meta RequestMeta, id, expected int64) (domain.Transfer, error) {
	if err := meta.Require(domain.RoleProducer, domain.RoleInheritor, domain.RoleDesigner); err != nil {
		return domain.Transfer{}, err
	}
	var value domain.Transfer
	now := s.deps.Clock.Now()
	err := s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		current, err := tx.TransferByID(ctx, id)
		if err != nil {
			return err
		}
		if current.Version != expected {
			return apperror.Conflict("transfer version changed")
		}
		value, err = current.Dispatch(now)
		if err != nil {
			return err
		}
		if err := tx.UpdateTransfer(ctx, value, expected); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "transfer", value.Reference, "dispatch_transfer", "{}", now))
	})
	return value, err
}

func (s *CustodyService) Receive(ctx context.Context, meta RequestMeta, id, expected int64, unitPrice int64) (domain.Consignment, error) {
	if err := meta.Require(domain.RoleStore); err != nil {
		return domain.Consignment{}, err
	}
	if unitPrice <= 0 {
		return domain.Consignment{}, apperror.Validation("unit price must be positive")
	}
	now := s.deps.Clock.Now()
	reference, err := newReference("CN", now)
	if err != nil {
		return domain.Consignment{}, err
	}
	var consignment domain.Consignment
	err = s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		transfer, err := tx.TransferByID(ctx, id)
		if err != nil {
			return err
		}
		if transfer.StoreUserID != meta.Principal.User.ID {
			return apperror.Forbidden("transfer belongs to another store")
		}
		if transfer.Version != expected {
			return apperror.Conflict("transfer version changed")
		}
		received, err := transfer.Receive(now)
		if err != nil {
			return err
		}
		if err := tx.UpdateTransfer(ctx, received, expected); err != nil {
			return err
		}
		consignment = domain.Consignment{Reference: reference, TransferID: id, BatchID: transfer.BatchID, StoreUserID: transfer.StoreUserID, Quantity: transfer.Quantity, UnitPriceCents: unitPrice, State: domain.ConsignmentActive, Version: 1, CreatedAt: now, UpdatedAt: now}
		consignment, err = tx.CreateConsignment(ctx, consignment)
		if err != nil {
			return err
		}
		if err := tx.AppendBatchEvent(ctx, transfer.BatchID, "transfer_received", transfer.FromParty, meta.Principal.User.DisplayName, transfer.Quantity, meta.Principal.User.ID, meta.RequestID, "{}", now); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "consignment", reference, "receive_transfer", "{}", now))
	})
	return consignment, err
}
