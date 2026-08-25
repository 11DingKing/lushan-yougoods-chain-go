package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
)

func TestSettlementCloseHonoursCancellation(t *testing.T) {
	h := newHarness(t)
	_, store, _, consignment := h.activeConsignment(t, "settle-cancel", 3, 1500)
	if _, err := h.sales.Redeem(h.ctx, store, service.RedeemInput{ConsignmentID: consignment.ID, ExpectedVersion: consignment.Version, Quantity: 1, IdempotencyKey: "settle-cancel-sale"}); err != nil { t.Fatal(err) }
	h.clock.Advance(time.Hour)
	settlementActor, _ := h.actor(t, domain.RoleSettlement, "settle-cancel-actor")
	ctx, cancel := context.WithCancel(h.ctx); cancel()
	if _, err := h.settlements.ClosePeriod(ctx, settlementActor, h.clock.Now().Add(-2*time.Hour), h.clock.Now().Add(-time.Minute)); err == nil { t.Fatal("cancelled settlement unexpectedly succeeded") }
}
