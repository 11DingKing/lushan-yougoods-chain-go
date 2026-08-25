package service_test

import (
	"context"
	"testing"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
)

func TestSessionPurgeHonoursCancellation(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(h.ctx)
	cancel()
	err := h.jobs.Execute(ctx, domain.Job{Kind: "purge_sessions"})
	if err != context.Canceled { t.Fatalf("purge cancellation error = %v, want context canceled", err) }
}
