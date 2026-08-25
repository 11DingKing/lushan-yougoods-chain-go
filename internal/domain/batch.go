package domain

import (
	"strings"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

type BatchState string

const (
	BatchSubmitted BatchState = "submitted"
	BatchAccepted  BatchState = "accepted"
	BatchRejected  BatchState = "rejected"
	BatchRecalled  BatchState = "recalled"
	BatchClosed    BatchState = "closed"
)

type ProductBatch struct {
	ID                int64        `json:"id"`
	TraceCode         string       `json:"trace_code"`
	ProducerID        int64        `json:"producer_id"`
	GrantID           *int64       `json:"grant_id,omitempty"`
	Category          ProducerKind `json:"category"`
	Title             string       `json:"title"`
	ProducedAt        time.Time    `json:"produced_at"`
	ExpiresAt         time.Time    `json:"expires_at"`
	SubmittedQuantity int          `json:"submitted_quantity"`
	AcceptedQuantity  int          `json:"accepted_quantity"`
	AvailableQuantity int          `json:"available_quantity"`
	IsolatedQuantity  int          `json:"isolated_quantity"`
	State             BatchState   `json:"state"`
	Version           int64        `json:"version"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
}

func NewBatch(traceCode string, producerID int64, grantID *int64, category ProducerKind, title string, producedAt, expiresAt, now time.Time, quantity int) (ProductBatch, error) {
	traceCode, title = strings.TrimSpace(traceCode), strings.TrimSpace(title)
	if traceCode == "" || title == "" || producerID <= 0 || quantity <= 0 {
		return ProductBatch{}, apperror.Validation("trace code, title, producer and quantity are required")
	}
	if producedAt.After(now) || !expiresAt.After(producedAt) || !expiresAt.After(now) {
		return ProductBatch{}, apperror.Validation("production and expiry dates are invalid")
	}
	if (category == KindHeritage || category == KindCreative) && grantID == nil {
		return ProductBatch{}, apperror.Validation("cultural batches require a grant")
	}
	return ProductBatch{TraceCode: traceCode, ProducerID: producerID, GrantID: grantID, Category: category, Title: title, ProducedAt: producedAt.UTC(), ExpiresAt: expiresAt.UTC(), SubmittedQuantity: quantity, State: BatchSubmitted, Version: 1, CreatedAt: now.UTC(), UpdatedAt: now.UTC()}, nil
}

func (b ProductBatch) Accept(quantity int, now time.Time) (ProductBatch, error) {
	if b.State != BatchSubmitted {
		return ProductBatch{}, apperror.Conflict("only submitted batches can be accepted")
	}
	if !b.AcceptanceWindowOpen(now) {
		return ProductBatch{}, apperror.Expired("batch has expired")
	}
	if quantity <= 0 || quantity > b.SubmittedQuantity {
		return ProductBatch{}, apperror.Validation("accepted quantity is outside submitted quantity")
	}
	b.State = BatchAccepted
	b.AcceptedQuantity = quantity
	b.AvailableQuantity = quantity
	b.Version++
	b.UpdatedAt = now.UTC()
	return b, nil
}

// AcceptanceWindowOpen centralizes the time boundary used by inspection workflows.
func (b ProductBatch) AcceptanceWindowOpen(now time.Time) bool {
	return now.Before(b.ExpiresAt)
}

func (b ProductBatch) Reserve(quantity int, now time.Time) (ProductBatch, error) {
	if b.State != BatchAccepted || !now.Before(b.ExpiresAt) {
		return ProductBatch{}, apperror.Conflict("batch is not available for custody transfer")
	}
	if quantity <= 0 || quantity > b.AvailableQuantity {
		return ProductBatch{}, apperror.Conflict("batch has insufficient available custody")
	}
	b.AvailableQuantity -= quantity
	b.Version++
	b.UpdatedAt = now.UTC()
	return b, nil
}

func (b ProductBatch) Isolate(quantity int, now time.Time) (ProductBatch, error) {
	if b.State != BatchAccepted {
		return ProductBatch{}, apperror.Conflict("only accepted batches can be isolated")
	}
	if quantity <= 0 || quantity > b.AvailableQuantity {
		return ProductBatch{}, apperror.Conflict("insufficient batch quantity to isolate")
	}
	b.AvailableQuantity -= quantity
	b.IsolatedQuantity += quantity
	b.Version++
	b.UpdatedAt = now.UTC()
	return b, nil
}

func (b ProductBatch) Recall(now time.Time) (ProductBatch, error) {
	if b.State != BatchAccepted {
		return ProductBatch{}, apperror.Conflict("only accepted batches can be recalled")
	}
	b.State = BatchRecalled
	b.Version++
	b.UpdatedAt = now.UTC()
	return b, nil
}
