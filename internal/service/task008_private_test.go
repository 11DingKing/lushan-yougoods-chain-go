package service_test

import (
	"context"
	"testing"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

func TestBatchListHonoursCancellation(t *testing.T) {
	h := newHarness(t)
	store, _ := h.actor(t, domain.RoleStore, "batch-list-cancel")
	ctx, cancel := context.WithCancel(h.ctx); cancel()
	if _, _, err := h.batches.List(ctx, store, "", "", repository.Page{Limit: 10}); err == nil { t.Fatal("cancelled batch list unexpectedly succeeded") }
}
