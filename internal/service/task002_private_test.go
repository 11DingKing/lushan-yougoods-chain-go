package service_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
)

func TestGrantExpiryWorkerDoesNotExpireBeforeDeadline(t *testing.T) {
	h := newHarness(t)
	owner, _, producer := h.approvedProducer(t, domain.KindHeritage, "grant-worker-window")
	grant, err := h.grants.Create(h.ctx, owner, GrantInputForTask002(producer.ID, h.clock.Now().Add(30*time.Second)))
	if err != nil { t.Fatalf("create grant: %v", err) }
	grant, err = h.grants.Activate(h.ctx, owner, grant.ID, grant.Version)
	if err != nil { t.Fatalf("activate grant: %v", err) }
	payload, _ := json.Marshal(map[string]int64{"grant_id": grant.ID})
	err = h.jobs.Execute(h.ctx, domain.Job{ID: 42, Kind: "expire_grant", Payload: string(payload)})
	if !apperror.IsCode(err, apperror.CodeConflict) { t.Fatalf("early expiry error = %v, want conflict", err) }
}

func GrantInputForTask002(producerID int64, until time.Time) service.GrantInput {
	return service.GrantInput{Reference: "GRANT-TASK002", ProducerID: producerID, Category: "heritage", Territory: "Jiangxi", ValidFrom: until.Add(-time.Hour), ValidUntil: until, Quota: 9}
}
