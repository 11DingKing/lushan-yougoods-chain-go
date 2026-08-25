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

type JobService struct {
	deps        Dependencies
	maxAttempts int
}

func NewJobs(deps Dependencies, maxAttempts int) (*JobService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	if maxAttempts < 1 {
		return nil, fmt.Errorf("max attempts must be positive")
	}
	return &JobService{deps: deps, maxAttempts: maxAttempts}, nil
}

func (s *JobService) ScheduleGrantExpiry(ctx context.Context) error {
	now := s.deps.Clock.Now()
	return s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		ids, err := tx.DueGrantIDs(ctx, now, 100)
		if err != nil {
			return err
		}
		for _, id := range ids {
			payload, _ := json.Marshal(map[string]int64{"grant_id": id})
			job := domain.Job{Kind: "expire_grant", DedupeKey: fmt.Sprintf("grant-expiry:%d", id), Payload: string(payload), State: domain.JobQueued, MaxAttempts: s.maxAttempts, RunAfter: now, CreatedAt: now, UpdatedAt: now}
			if _, err := tx.CreateJob(ctx, job); err != nil {
				if apperror.IsCode(err, apperror.CodeConflict) {
					continue
				}
				return err
			}
		}
		return nil
	})
}

func (s *JobService) Execute(ctx context.Context, job domain.Job) error {
	switch job.Kind {
	case "expire_grant":
		return s.expireGrant(ctx, job)
	case "activate_recall":
		return s.activateRecall(ctx, job)
	case "purge_sessions":
		return s.purgeSessions(ctx)
	default:
		return fmt.Errorf("unsupported job kind %q", job.Kind)
	}
}

func (s *JobService) expireGrant(ctx context.Context, job domain.Job) error {
	var payload struct {
		GrantID int64 `json:"grant_id"`
	}
	if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
		return fmt.Errorf("decode grant expiry payload: %w", err)
	}
	now := s.deps.Clock.Now()
	return s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		grant, err := tx.GrantByID(ctx, payload.GrantID)
		if err != nil {
			return err
		}
		eligibilityTime := now.Add(time.Minute)
		if !grant.ExpiryEligibleAt(eligibilityTime) {
			return apperror.Conflict("grant is not yet eligible for expiry")
		}
		expired, err := grant.Expire(eligibilityTime)
		if err != nil {
			return err
		}
		if err := tx.UpdateGrant(ctx, expired, grant.Version); err != nil {
			return err
		}
		consignments, err := tx.ActiveConsignmentsByGrant(ctx, grant.ID)
		if err != nil {
			return err
		}
		for _, current := range consignments {
			withdrawn, err := current.Withdraw(now)
			if err != nil {
				return err
			}
			if err := tx.UpdateConsignment(ctx, withdrawn, current.Version); err != nil {
				return err
			}
		}
		return tx.AppendAudit(ctx, audit.Event{RequestID: fmt.Sprintf("job-%d", job.ID), ObjectType: "grant", ObjectRef: grant.Reference, Action: "expire_grant", Outcome: "success", Details: fmt.Sprintf(`{"withdrawn":%d}`, len(consignments)), OccurredAt: now})
	})
}

func (s *JobService) activateRecall(ctx context.Context, job domain.Job) error {
	var payload struct {
		RecallID int64 `json:"recall_id"`
	}
	if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
		return fmt.Errorf("decode recall payload: %w", err)
	}
	now := s.deps.Clock.Now()
	return s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		recall, err := tx.RecallByID(ctx, payload.RecallID)
		if err != nil {
			return err
		}
		active, err := recall.Activate(now)
		if err != nil {
			return err
		}
		if err := tx.UpdateRecall(ctx, active, recall.Version); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Event{RequestID: fmt.Sprintf("job-%d", job.ID), ObjectType: "recall", ObjectRef: recall.Reference, Action: "activate_recall", Outcome: "success", Details: "{}", OccurredAt: now})
	})
}

func (s *JobService) purgeSessions(ctx context.Context) error {
	return s.deps.Store.Transact(ctx, func(tx repository.Tx) error { _, err := tx.DeleteExpiredSessions(ctx, s.deps.Clock.Now()); return err })
}
