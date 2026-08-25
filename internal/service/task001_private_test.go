package service_test

import (
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
)

func TestAcceptanceAtExpiryIsRejected(t *testing.T) {
	h := newHarness(t)
	owner, inspector, producer := h.approvedProducer(t, domain.KindTea, "expiry-boundary")
	expires := h.clock.Now().Add(2 * time.Hour)
	batch, err := h.batches.Submit(h.ctx, owner, BatchInputForTask001(producer.ID, expires))
	if err != nil {
		t.Fatalf("submit batch: %v", err)
	}
	h.clock.Advance(2 * time.Hour)
	if _, err := h.batches.Accept(h.ctx, inspector, batch.ID, batch.Version, batch.SubmittedQuantity, "Jiangxi"); !apperror.IsCode(err, apperror.CodeExpired) {
		t.Fatalf("acceptance at expiry error = %v, want expired", err)
	}
}

func BatchInputForTask001(producerID int64, expires time.Time) service.BatchInput {
	return service.BatchInput{TraceCode: "TRACE-TASK001", ProducerID: producerID, Category: domain.KindTea, Title: "boundary tea", ProducedAt: expires.Add(-24 * time.Hour), ExpiresAt: expires, Quantity: 3}
}
