package service_test

import (
	"context"
	"testing"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
)

func TestDisputeOpeningHonoursCancellation(t *testing.T) {
	h := newHarness(t)
	_, store, batch, consignment := h.activeConsignment(t, "dispute-cancel", 5, 1200)
	inspector, _ := h.actor(t, domain.RoleInspector, "dispute-cancel-inspector")
	ctx, cancel := context.WithCancel(h.ctx); cancel()
	if _, err := h.quality.OpenDispute(ctx, inspector, batch.ID, consignment.ID, consignment.Version, 1, "package damage"); err == nil { t.Fatal("cancelled dispute unexpectedly succeeded") }
	_ = store
}
