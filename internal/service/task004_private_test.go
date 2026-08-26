package service_test

import (
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
)

func TestCustodyPreparationAtExpiryIsRejected(t *testing.T) {
	h := newHarness(t)
	owner, _, batch := h.acceptedBatch(t, domain.KindTea, "custody-expiry", 4)
	store, _ := h.actor(t, domain.RoleStore, "custody-expiry-store")
	h.clock.Advance(90 * 24 * time.Hour)
	_, err := h.custody.Prepare(h.ctx, owner, batch.ID, batch.Version, store.Principal.User.ID, 1)
	if !apperror.IsCode(err, apperror.CodeConflict) && !apperror.IsCode(err, apperror.CodeExpired) { t.Fatalf("expired custody error = %v", err) }
}
