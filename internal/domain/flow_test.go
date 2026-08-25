package domain

import (
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func TestTransferRequiresDispatchBeforeReceipt(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	transfer := Transfer{Reference: "TR-1", State: TransferPrepared, Version: 1, CreatedAt: now, UpdatedAt: now}
	if _, err := transfer.Receive(now); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("prepared receive error = %v", err)
	}
	dispatched, err := transfer.Dispatch(now.Add(time.Minute))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if dispatched.State != TransferInTransit || dispatched.DispatchedAt == nil || dispatched.Version != 2 {
		t.Fatalf("dispatched = %+v", dispatched)
	}
	received, err := dispatched.Receive(now.Add(2 * time.Minute))
	if err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if received.State != TransferReceived || received.ReceivedAt == nil || received.Version != 3 {
		t.Fatalf("received = %+v", received)
	}
}

func TestTransferTerminalStatesRejectFurtherTransitions(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	for _, state := range []TransferState{TransferReceived, TransferCancelled} {
		transfer := Transfer{State: state, Version: 4}
		if _, err := transfer.Dispatch(now); !apperror.IsCode(err, apperror.CodeConflict) {
			t.Fatalf("state %s dispatch error = %v", state, err)
		}
		if _, err := transfer.Receive(now); !apperror.IsCode(err, apperror.CodeConflict) {
			t.Fatalf("state %s receive error = %v", state, err)
		}
	}
}

func TestConsignmentSaleTracksCapacityAndClosure(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	consignment := Consignment{Quantity: 10, UnitPriceCents: 2500, State: ConsignmentActive, Version: 1, UpdatedAt: now}
	first, err := consignment.Sell(4, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if first.SoldQuantity != 4 || first.State != ConsignmentActive || first.Version != 2 {
		t.Fatalf("first sale = %+v", first)
	}
	second, err := first.Sell(6, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if second.SoldQuantity != 10 || second.State != ConsignmentClosed {
		t.Fatalf("closing sale = %+v", second)
	}
	if _, err := second.Sell(1, now); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("closed sale error = %v", err)
	}
}

func TestConsignmentIsolationReducesSaleableCapacity(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	consignment := Consignment{Quantity: 12, SoldQuantity: 2, State: ConsignmentActive, Version: 3}
	isolated, err := consignment.Isolate(5, now)
	if err != nil {
		t.Fatal(err)
	}
	if isolated.IsolatedQuantity != 5 || isolated.SoldQuantity != 2 || isolated.Version != 4 {
		t.Fatalf("isolated = %+v", isolated)
	}
	if err := isolated.Sellable(6); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("oversell error = %v", err)
	}
	if err := isolated.Sellable(5); err != nil {
		t.Fatalf("remaining saleable capacity rejected: %v", err)
	}
}

func TestConsignmentWithdrawIsIdempotent(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	for _, start := range []ConsignmentState{ConsignmentDraft, ConsignmentActive} {
		value := Consignment{State: start, Version: 1}
		withdrawn, err := value.Withdraw(now)
		if err != nil {
			t.Fatalf("state %s: %v", start, err)
		}
		if withdrawn.State != ConsignmentWithdrawn || withdrawn.Version != 2 {
			t.Fatalf("withdrawn = %+v", withdrawn)
		}
		again, err := withdrawn.Withdraw(now.Add(time.Hour))
		if err != nil || again.Version != withdrawn.Version {
			t.Fatalf("repeat withdrawal = %+v, %v", again, err)
		}
	}
	closed := Consignment{State: ConsignmentClosed}
	if _, err := closed.Withdraw(now); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("closed withdrawal error = %v", err)
	}
}
