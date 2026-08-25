package service_test

import (
	"context"
	"testing"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
)

func TestAdmissionReviewHonoursCancellation(t *testing.T) {
	h := newHarness(t)
	owner, _ := h.actor(t, domain.RoleProducer, "review-cancel-owner")
	inspector, _ := h.actor(t, domain.RoleInspector, "review-cancel-inspector")
	producer, err := h.admission.Submit(h.ctx, owner, "review cancel", domain.KindTea, "Q-006")
	if err != nil { t.Fatal(err) }
	ctx, cancel := context.WithCancel(h.ctx); cancel()
	if _, err := h.admission.Review(ctx, inspector, producer.ID, producer.Version, true); err == nil { t.Fatal("cancelled review unexpectedly succeeded") }
}
