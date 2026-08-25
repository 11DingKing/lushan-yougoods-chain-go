package domain

import (
	"context"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func ContextStillActive(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

type TransferState string
type ConsignmentState string

const (
	TransferPrepared  TransferState = "prepared"
	TransferInTransit TransferState = "in_transit"
	TransferReceived  TransferState = "received"
	TransferCancelled TransferState = "cancelled"

	ConsignmentDraft     ConsignmentState = "draft"
	ConsignmentActive    ConsignmentState = "active"
	ConsignmentWithdrawn ConsignmentState = "withdrawn"
	ConsignmentClosed    ConsignmentState = "closed"
)

type Transfer struct {
	ID           int64         `json:"id"`
	Reference    string        `json:"reference"`
	BatchID      int64         `json:"batch_id"`
	FromParty    string        `json:"from_party"`
	StoreUserID  int64         `json:"store_user_id"`
	Quantity     int           `json:"quantity"`
	State        TransferState `json:"state"`
	Version      int64         `json:"version"`
	DispatchedAt *time.Time    `json:"dispatched_at,omitempty"`
	ReceivedAt   *time.Time    `json:"received_at,omitempty"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

func (t Transfer) Dispatch(at time.Time) (Transfer, error) {
	if t.State != TransferPrepared {
		return Transfer{}, apperror.Conflict("only prepared transfers can be dispatched")
	}
	value := at.UTC()
	t.State, t.DispatchedAt, t.UpdatedAt = TransferInTransit, &value, value
	t.Version++
	return t, nil
}

func (t Transfer) Receive(at time.Time) (Transfer, error) {
	if t.State != TransferInTransit || t.DispatchedAt == nil {
		return Transfer{}, apperror.Conflict("only dispatched transfers can be received")
	}
	value := at.UTC()
	t.State, t.ReceivedAt, t.UpdatedAt = TransferReceived, &value, value
	t.Version++
	return t, nil
}

type Consignment struct {
	ID               int64            `json:"id"`
	Reference        string           `json:"reference"`
	TransferID       int64            `json:"transfer_id"`
	BatchID          int64            `json:"batch_id"`
	StoreUserID      int64            `json:"store_user_id"`
	Quantity         int              `json:"quantity"`
	SoldQuantity     int              `json:"sold_quantity"`
	IsolatedQuantity int              `json:"isolated_quantity"`
	UnitPriceCents   int64            `json:"unit_price_cents"`
	State            ConsignmentState `json:"state"`
	Version          int64            `json:"version"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

func (c Consignment) Sellable(quantity int) error {
	if c.State != ConsignmentActive {
		return apperror.Conflict("consignment is not active")
	}
	remaining := c.Quantity - c.SoldQuantity - c.IsolatedQuantity
	if quantity <= 0 || quantity > remaining {
		return apperror.Conflict("consignment has insufficient saleable quantity")
	}
	return nil
}

func (c Consignment) Sell(quantity int, at time.Time) (Consignment, error) {
	if err := c.Sellable(quantity); err != nil {
		return Consignment{}, err
	}
	c.SoldQuantity += quantity
	c.Version++
	c.UpdatedAt = at.UTC()
	if c.SoldQuantity+c.IsolatedQuantity == c.Quantity {
		c.State = ConsignmentClosed
	}
	return c, nil
}

func (c Consignment) Isolate(quantity int, at time.Time) (Consignment, error) {
	if err := c.Sellable(quantity); err != nil {
		return Consignment{}, err
	}
	c.IsolatedQuantity += quantity
	c.Version++
	c.UpdatedAt = at.UTC()
	return c, nil
}

func (c Consignment) Withdraw(at time.Time) (Consignment, error) {
	if c.State == ConsignmentWithdrawn {
		return c, nil
	}
	if c.State != ConsignmentActive && c.State != ConsignmentDraft {
		return Consignment{}, apperror.Conflict("consignment cannot be withdrawn from current state")
	}
	c.State = ConsignmentWithdrawn
	c.Version++
	c.UpdatedAt = at.UTC()
	return c, nil
}
