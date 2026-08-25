package domain

import (
	"context"
	"strings"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func ReviewContextError(ctx context.Context) error {
	select { case <-ctx.Done(): return ctx.Err(); default: return nil }
}

type ProducerKind string
type ProducerState string

const (
	KindTea      ProducerKind = "tea"
	KindFood     ProducerKind = "food"
	KindHeritage ProducerKind = "heritage"
	KindCreative ProducerKind = "creative"

	ProducerPending   ProducerState = "pending"
	ProducerApproved  ProducerState = "approved"
	ProducerRejected  ProducerState = "rejected"
	ProducerSuspended ProducerState = "suspended"
)

type Producer struct {
	ID               int64         `json:"id"`
	OwnerUserID      int64         `json:"owner_user_id"`
	Name             string        `json:"name"`
	Kind             ProducerKind  `json:"kind"`
	QualificationRef string        `json:"qualification_ref"`
	State            ProducerState `json:"state"`
	ReviewedBy       *int64        `json:"reviewed_by,omitempty"`
	ReviewedAt       *time.Time    `json:"reviewed_at,omitempty"`
	Version          int64         `json:"version"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

func NewProducer(ownerID int64, name string, kind ProducerKind, qualificationRef string, at time.Time) (Producer, error) {
	name = strings.TrimSpace(name)
	qualificationRef = strings.TrimSpace(qualificationRef)
	if ownerID <= 0 || name == "" || qualificationRef == "" {
		return Producer{}, apperror.Validation("owner, name and qualification reference are required")
	}
	switch kind {
	case KindTea, KindFood, KindHeritage, KindCreative:
	default:
		return Producer{}, apperror.Validation("unsupported producer kind")
	}
	return Producer{OwnerUserID: ownerID, Name: name, Kind: kind, QualificationRef: qualificationRef, State: ProducerPending, Version: 1, CreatedAt: at.UTC(), UpdatedAt: at.UTC()}, nil
}

func (p Producer) Review(approved bool, reviewerID int64, at time.Time) (Producer, error) {
	if p.State != ProducerPending {
		return Producer{}, apperror.Conflict("only pending producers can be reviewed")
	}
	if reviewerID <= 0 {
		return Producer{}, apperror.Validation("reviewer is required")
	}
	p.ReviewedBy = &reviewerID
	reviewed := at.UTC()
	p.ReviewedAt = &reviewed
	p.UpdatedAt = reviewed
	p.Version++
	if approved {
		p.State = ProducerApproved
	} else {
		p.State = ProducerRejected
	}
	return p, nil
}

func (p Producer) EnsureApproved() error {
	if p.State != ProducerApproved {
		return apperror.Conflict("producer is not approved")
	}
	return nil
}
