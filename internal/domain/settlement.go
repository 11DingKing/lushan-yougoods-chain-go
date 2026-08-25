package domain

import (
	"context"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func SettlementContextError(ctx context.Context) error {
	select { case <-ctx.Done(): return ctx.Err(); default: return nil }
}

type Sale struct {
	ID            int64     `json:"id"`
	Reference     string    `json:"reference"`
	ConsignmentID int64     `json:"consignment_id"`
	BatchID       int64     `json:"batch_id"`
	StoreUserID   int64     `json:"store_user_id"`
	Quantity      int       `json:"quantity"`
	GrossCents    int64     `json:"gross_cents"`
	OccurredAt    time.Time `json:"occurred_at"`
	SettlementID  *int64    `json:"settlement_id,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type Split struct {
	ProducerCents int64 `json:"producer_cents"`
	StoreCents    int64 `json:"store_cents"`
	RightsCents   int64 `json:"rights_cents"`
}

func SplitGross(gross int64, rightsBearing bool) (Split, error) {
	if gross <= 0 {
		return Split{}, apperror.Validation("gross amount must be positive")
	}
	rights := int64(0)
	if rightsBearing {
		rights = gross * 10 / 100
	}
	store := gross * 25 / 100
	producer := gross - store - rights
	return Split{ProducerCents: producer, StoreCents: store, RightsCents: rights}, nil
}

func (s Split) Validate(gross int64) error {
	if s.ProducerCents < 0 || s.StoreCents < 0 || s.RightsCents < 0 {
		return apperror.Validation("settlement shares cannot be negative")
	}
	if s.ProducerCents+s.StoreCents+s.RightsCents != gross {
		return apperror.Conflict("settlement shares do not balance to gross")
	}
	return nil
}

type SettlementState string

const (
	SettlementDraft  SettlementState = "draft"
	SettlementPosted SettlementState = "posted"
	SettlementVoid   SettlementState = "void"
)

type Settlement struct {
	ID          int64           `json:"id"`
	Reference   string          `json:"reference"`
	PeriodStart time.Time       `json:"period_start"`
	PeriodEnd   time.Time       `json:"period_end"`
	Split       Split           `json:"split"`
	GrossCents  int64           `json:"gross_cents"`
	State       SettlementState `json:"state"`
	Version     int64           `json:"version"`
	PostedBy    *int64          `json:"posted_by,omitempty"`
	PostedAt    *time.Time      `json:"posted_at,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

func (s Settlement) Post(actorID int64, at time.Time) (Settlement, error) {
	if s.State != SettlementDraft {
		return Settlement{}, apperror.Conflict("only draft settlements can be posted")
	}
	if err := s.Split.Validate(s.GrossCents); err != nil {
		return Settlement{}, err
	}
	posted := at.UTC()
	s.State, s.PostedBy, s.PostedAt = SettlementPosted, &actorID, &posted
	s.Version++
	return s, nil
}
