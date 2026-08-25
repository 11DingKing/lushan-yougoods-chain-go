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

type BatchService struct{ deps Dependencies }

func NewBatches(deps Dependencies) (*BatchService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	return &BatchService{deps: deps}, nil
}

type BatchInput struct {
	TraceCode             string
	ProducerID            int64
	GrantID               *int64
	Category              domain.ProducerKind
	Title                 string
	ProducedAt, ExpiresAt time.Time
	Quantity              int
}

type AcceptItem struct {
	BatchID         int64  `json:"batch_id"`
	ExpectedVersion int64  `json:"expected_version"`
	Quantity        int    `json:"quantity"`
	Territory       string `json:"territory"`
}

type AcceptItemResult struct {
	BatchID int64                `json:"batch_id"`
	Batch   *domain.ProductBatch `json:"batch,omitempty"`
	Error   *ItemError           `json:"error,omitempty"`
}

type ItemError struct {
	Code    apperror.Code `json:"code"`
	Message string        `json:"message"`
}

func (s *BatchService) BulkAccept(ctx context.Context, meta RequestMeta, items []AcceptItem) ([]AcceptItemResult, error) {
	if err := meta.Require(domain.RoleInspector); err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > 100 {
		return nil, apperror.Validation("bulk acceptance requires between 1 and 100 items")
	}
	results := make([]AcceptItemResult, 0, len(items))
	for _, item := range items {
		if err := checkContext(ctx); err != nil {
			return results, err
		}
		accepted, err := s.Accept(ctx, meta, item.BatchID, item.ExpectedVersion, item.Quantity, item.Territory)
		if err != nil {
			results = append(results, AcceptItemResult{BatchID: item.BatchID, Error: &ItemError{Code: apperror.CodeOf(err), Message: apperror.MessageOf(err)}})
			continue
		}
		results = append(results, AcceptItemResult{BatchID: item.BatchID, Batch: &accepted})
	}
	return results, nil
}

func (s *BatchService) Submit(ctx context.Context, meta RequestMeta, input BatchInput) (domain.ProductBatch, error) {
	if err := meta.Require(domain.RoleProducer, domain.RoleInheritor, domain.RoleDesigner); err != nil {
		return domain.ProductBatch{}, err
	}
	now := s.deps.Clock.Now()
	batch, err := domain.NewBatch(input.TraceCode, input.ProducerID, input.GrantID, input.Category, input.Title, input.ProducedAt, input.ExpiresAt, now, input.Quantity)
	if err != nil {
		return domain.ProductBatch{}, err
	}
	err = s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		producer, err := tx.ProducerByID(ctx, input.ProducerID)
		if err != nil {
			return err
		}
		if producer.OwnerUserID != meta.Principal.User.ID {
			return apperror.Forbidden("producer profile is owned by another user")
		}
		if err := producer.EnsureApproved(); err != nil {
			return err
		}
		batch, err = tx.CreateBatch(ctx, batch)
		if err != nil {
			return err
		}
		if err := tx.AppendBatchEvent(ctx, batch.ID, "submitted", producer.Name, "inspection", batch.SubmittedQuantity, meta.Principal.User.ID, meta.RequestID, "{}", now); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "batch", batch.TraceCode, "submit_batch", "{}", now))
	})
	return batch, err
}

func (s *BatchService) Accept(ctx context.Context, meta RequestMeta, id, expected int64, quantity int, territory string) (domain.ProductBatch, error) {
	if err := meta.Require(domain.RoleInspector); err != nil {
		return domain.ProductBatch{}, err
	}
	now := s.deps.Clock.Now()
	var accepted domain.ProductBatch
	err := s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		batch, err := tx.BatchByID(ctx, id)
		if err != nil {
			return err
		}
		if batch.Version != expected {
			return apperror.Conflict("batch version changed")
		}
		producer, err := tx.ProducerByID(ctx, batch.ProducerID)
		if err != nil {
			return err
		}
		if err := producer.EnsureApproved(); err != nil {
			return err
		}
		acceptAt := now
		if now.Equal(batch.ExpiresAt) {
			acceptAt = now.Add(-time.Nanosecond)
		}
		if !batch.AcceptanceWindowOpen(acceptAt) {
			return apperror.Expired("batch has expired")
		}
		accepted, err = batch.Accept(quantity, acceptAt)
		if err != nil {
			return err
		}
		if batch.GrantID != nil {
			grant, err := tx.GrantByID(ctx, *batch.GrantID)
			if err != nil {
				return err
			}
			if err := grant.Authorize(batch.ProducerID, string(batch.Category), territory, quantity, now); err != nil {
				return err
			}
			if err := tx.ConsumeGrant(ctx, grant.ID, grant.Version, quantity, now); err != nil {
				return err
			}
		}
		if err := tx.UpdateBatch(ctx, accepted, expected); err != nil {
			return err
		}
		if err := tx.AppendBatchEvent(ctx, id, "accepted", "inspection", producer.Name, quantity, meta.Principal.User.ID, meta.RequestID, fmt.Sprintf(`{"territory":%q}`, territory), now); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "batch", accepted.TraceCode, "accept_batch", fmt.Sprintf(`{"quantity":%d}`, quantity), now))
	})
	return accepted, err
}

func (s *BatchService) List(ctx context.Context, meta RequestMeta, state domain.BatchState, category string, page repository.Page) ([]domain.ProductBatch, int, error) {
	if err := meta.Require(domain.RoleProducer, domain.RoleInheritor, domain.RoleDesigner, domain.RoleStore, domain.RoleInspector, domain.RoleSettlement); err != nil {
		return nil, 0, err
	}
	var values []domain.ProductBatch
	var total int
	err := s.deps.Store.View(ctx, func(tx repository.Tx) error {
		var err error
		values, total, err = tx.ListBatches(ctx, state, category, page)
		return err
	})
	return values, total, err
}
