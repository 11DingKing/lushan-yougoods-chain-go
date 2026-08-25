package domain

import (
	"context"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func QualityContextError(ctx context.Context) error {
	select { case <-ctx.Done(): return ctx.Err(); default: return nil }
}

type DisputeState string
type RecallState string

const (
	DisputeOpen           DisputeState = "open"
	DisputeReleased       DisputeState = "released"
	DisputeReturnRequired DisputeState = "return_required"
	DisputeRecallRequired DisputeState = "recall_required"

	RecallPlanned   RecallState = "planned"
	RecallActive    RecallState = "active"
	RecallCompleted RecallState = "completed"
	RecallCancelled RecallState = "cancelled"
)

type QualityDispute struct {
	ID             int64        `json:"id"`
	Reference      string       `json:"reference"`
	BatchID        int64        `json:"batch_id"`
	ConsignmentID  *int64       `json:"consignment_id,omitempty"`
	OpenedBy       int64        `json:"opened_by"`
	Quantity       int          `json:"quantity"`
	Reason         string       `json:"reason"`
	State          DisputeState `json:"state"`
	ResolutionNote *string      `json:"resolution_note,omitempty"`
	Version        int64        `json:"version"`
	CreatedAt      time.Time    `json:"created_at"`
	ResolvedAt     *time.Time   `json:"resolved_at,omitempty"`
}

func (d QualityDispute) Resolve(target DisputeState, note string, at time.Time) (QualityDispute, error) {
	if d.State != DisputeOpen {
		return QualityDispute{}, apperror.Conflict("only open disputes can be resolved")
	}
	switch target {
	case DisputeReleased, DisputeReturnRequired, DisputeRecallRequired:
	default:
		return QualityDispute{}, apperror.Validation("unsupported dispute resolution")
	}
	resolved := at.UTC()
	d.State, d.ResolutionNote, d.ResolvedAt = target, &note, &resolved
	d.Version++
	return d, nil
}

type Recall struct {
	ID                int64       `json:"id"`
	Reference         string      `json:"reference"`
	BatchID           int64       `json:"batch_id"`
	DisputeID         *int64      `json:"dispute_id,omitempty"`
	InitiatedBy       int64       `json:"initiated_by"`
	TargetQuantity    int         `json:"target_quantity"`
	RecoveredQuantity int         `json:"recovered_quantity"`
	State             RecallState `json:"state"`
	Version           int64       `json:"version"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

func (r Recall) Activate(at time.Time) (Recall, error) {
	if r.State != RecallPlanned {
		return Recall{}, apperror.Conflict("only planned recalls can be activated")
	}
	r.State, r.UpdatedAt = RecallActive, at.UTC()
	r.Version++
	return r, nil
}

func (r Recall) Recover(quantity int, at time.Time) (Recall, error) {
	if r.State != RecallActive {
		return Recall{}, apperror.Conflict("recall is not active")
	}
	if quantity <= 0 || r.RecoveredQuantity+quantity > r.TargetQuantity {
		return Recall{}, apperror.Conflict("recovered quantity exceeds recall target")
	}
	r.RecoveredQuantity += quantity
	r.Version++
	r.UpdatedAt = at.UTC()
	if r.RecoveredQuantity == r.TargetQuantity {
		r.State = RecallCompleted
	}
	return r, nil
}
