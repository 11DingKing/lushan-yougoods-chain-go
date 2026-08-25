package service_test

import (
	"context"
	"testing"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
)

func TestBulkAcceptanceStopsWhenContextIsCancelled(t *testing.T) {
	h := newHarness(t)
	_, _ = h.actor(t, domain.RoleInspector, "cancel-bulk")
	ctx, cancel := context.WithCancel(h.ctx)
	cancel()
	meta, _ := h.actor(t, domain.RoleInspector, "cancel-bulk-actor")
	results, err := h.batches.BulkAccept(ctx, meta, []service.AcceptItem{{BatchID: 999, ExpectedVersion: 1, Quantity: 1, Territory: "Jiangxi"}})
	if err == nil || len(results) != 0 { t.Fatalf("cancelled bulk result = %#v, err=%v", results, err) }
	if err != context.Canceled { t.Fatalf("cancelled bulk error = %v, want context canceled", err) }
}
