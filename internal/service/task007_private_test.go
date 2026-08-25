package service_test

import (
	"context"
	"testing"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

func TestAdmissionListHonoursCancellation(t *testing.T) {
	h := newHarness(t)
	inspector, _ := h.actor(t, domain.RoleInspector, "list-cancel")
	ctx, cancel := context.WithCancel(h.ctx); cancel()
	if _, _, err := h.admission.List(ctx, inspector, "", repository.Page{Limit: 10}); err == nil { t.Fatal("cancelled list unexpectedly succeeded") }
}
