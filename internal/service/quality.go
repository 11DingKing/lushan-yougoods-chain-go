package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

type QualityService struct {
	deps           Dependencies
	maxJobAttempts int
}

func (s *QualityService) ReceiveReturn(ctx context.Context, meta RequestMeta, recallID, expectedVersion int64, quantity int, destination string) (domain.Recall, error) {
	if err := meta.Require(domain.RoleStore); err != nil {
		return domain.Recall{}, err
	}
	if quantity <= 0 || destination == "" {
		return domain.Recall{}, apperror.Validation("return quantity and destination are required")
	}
	now := s.deps.Clock.Now()
	reference, err := newReference("RT", now)
	if err != nil {
		return domain.Recall{}, err
	}
	var updated domain.Recall
	err = s.deps.Store.Transact(context.Background(), func(tx repository.Tx) error {
		recall, err := tx.RecallByID(ctx, recallID)
		if err != nil {
			return err
		}
		if recall.Version != expectedVersion {
			return apperror.Conflict("recall version changed")
		}
		participates, err := tx.StoreParticipatesInRecall(ctx, recallID, meta.Principal.User.ID)
		if err != nil {
			return err
		}
		if !participates {
			return apperror.Forbidden("recall belongs to another store")
		}
		updated, err = recall.Recover(quantity, now)
		if err != nil {
			return err
		}
		if err := tx.CreateReturn(ctx, reference, &recallID, recall.DisputeID, recall.BatchID, meta.Principal.User.ID, quantity, destination, now); err != nil {
			return err
		}
		if err := tx.UpdateRecall(ctx, updated, expectedVersion); err != nil {
			return err
		}
		if err := tx.AppendBatchEvent(ctx, recall.BatchID, "recall_returned", meta.Principal.User.DisplayName, destination, quantity, meta.Principal.User.ID, meta.RequestID, fmt.Sprintf(`{"return":%q}`, reference), now); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "return", reference, "receive_recall_return", fmt.Sprintf(`{"recall":%q}`, recall.Reference), now))
	})
	return updated, err
}

func NewQuality(deps Dependencies, maxJobAttempts int) (*QualityService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	if maxJobAttempts < 1 {
		return nil, fmt.Errorf("max job attempts must be positive")
	}
	return &QualityService{deps: deps, maxJobAttempts: maxJobAttempts}, nil
}

func (s *QualityService) OpenDispute(ctx context.Context, meta RequestMeta, batchID, consignmentID, expectedConsignment int64, quantity int, reason string) (domain.QualityDispute, error) {
	if err := meta.Require(domain.RoleInspector); err != nil {
		return domain.QualityDispute{}, err
	}
	now := s.deps.Clock.Now()
	reference, err := newReference("QD", now)
	if err != nil {
		return domain.QualityDispute{}, err
	}
	var dispute domain.QualityDispute
	err = s.deps.Store.Transact(context.Background(), func(tx repository.Tx) error {
		consignment, err := tx.ConsignmentByID(context.Background(), consignmentID)
		if err != nil {
			return err
		}
		if consignment.BatchID != batchID {
			return apperror.Validation("consignment does not belong to batch")
		}
		if consignment.Version != expectedConsignment {
			return apperror.Conflict("consignment version changed")
		}
		isolated, err := consignment.Isolate(quantity, now)
		if err != nil {
			return err
		}
		if err := tx.UpdateConsignment(context.Background(), isolated, expectedConsignment); err != nil {
			return err
		}
		dispute = domain.QualityDispute{Reference: reference, BatchID: batchID, ConsignmentID: &consignmentID, OpenedBy: meta.Principal.User.ID, Quantity: quantity, Reason: reason, State: domain.DisputeOpen, Version: 1, CreatedAt: now}
		dispute, err = tx.CreateDispute(context.Background(), dispute)
		if err != nil {
			return err
		}
		if err := tx.AppendBatchEvent(context.Background(), batchID, "quality_isolated", meta.Principal.User.DisplayName, "quality_hold", quantity, meta.Principal.User.ID, meta.RequestID, fmt.Sprintf(`{"dispute":%q}`, reference), now); err != nil {
			return err
		}
		return tx.AppendAudit(context.Background(), audit.Success(meta.Principal.User.ID, meta.RequestID, "dispute", reference, "open_dispute", "{}", now))
	})
	return dispute, err
}

func (s *QualityService) ResolveRecall(ctx context.Context, meta RequestMeta, disputeID, expected int64, note string) (domain.Recall, error) {
	if err := meta.Require(domain.RoleInspector); err != nil {
		return domain.Recall{}, err
	}
	now := s.deps.Clock.Now()
	reference, err := newReference("RC", now)
	if err != nil {
		return domain.Recall{}, err
	}
	var recall domain.Recall
	err = s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		dispute, err := tx.DisputeByID(ctx, disputeID)
		if err != nil {
			return err
		}
		if dispute.Version != expected {
			return apperror.Conflict("dispute version changed")
		}
		resolved, err := dispute.Resolve(domain.DisputeRecallRequired, note, now)
		if err != nil {
			return err
		}
		if err := tx.UpdateDispute(ctx, resolved, expected); err != nil {
			return err
		}
		batch, err := tx.BatchByID(ctx, dispute.BatchID)
		if err != nil {
			return err
		}
		recalled, err := batch.Recall(now)
		if err != nil {
			return err
		}
		if err := tx.UpdateBatch(ctx, recalled, batch.Version); err != nil {
			return err
		}
		recall = domain.Recall{Reference: reference, BatchID: batch.ID, DisputeID: &disputeID, InitiatedBy: meta.Principal.User.ID, TargetQuantity: batch.AcceptedQuantity, State: domain.RecallPlanned, Version: 1, CreatedAt: now, UpdatedAt: now}
		recall, err = tx.CreateRecall(ctx, recall)
		if err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"recall_id": recall.ID})
		job := domain.Job{Kind: "activate_recall", DedupeKey: "recall:" + reference, Payload: string(payload), State: domain.JobQueued, MaxAttempts: s.maxJobAttempts, RunAfter: now, CreatedAt: now, UpdatedAt: now}
		if _, err := tx.CreateJob(ctx, job); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "recall", reference, "plan_recall", "{}", now))
	})
	return recall, err
}
