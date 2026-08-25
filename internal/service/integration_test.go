package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/clock"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/storage/sqlite"
)

type harness struct {
	ctx         context.Context
	store       *sqlite.Store
	clock       *clock.Fixed
	auth        *service.AuthService
	admission   *service.AdmissionService
	grants      *service.GrantService
	batches     *service.BatchService
	custody     *service.CustodyService
	sales       *service.SaleService
	quality     *service.QualityService
	settlements *service.SettlementService
	jobs        *service.JobService
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	fixed := clock.NewFixed(time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC))
	deps := service.Dependencies{Store: store, Clock: fixed}
	auth, err := service.NewAuth(deps, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	admission, _ := service.NewAdmission(deps)
	grants, _ := service.NewGrants(deps)
	batches, _ := service.NewBatches(deps)
	custody, _ := service.NewCustody(deps)
	sales, _ := service.NewSales(deps)
	quality, _ := service.NewQuality(deps, 3)
	settlements, _ := service.NewSettlements(deps)
	jobs, _ := service.NewJobs(deps, 3)
	return &harness{ctx: ctx, store: store, clock: fixed, auth: auth, admission: admission, grants: grants, batches: batches, custody: custody, sales: sales, quality: quality, settlements: settlements, jobs: jobs}
}

func (h *harness) actor(t *testing.T, role domain.Role, suffix string) (service.RequestMeta, string) {
	t.Helper()
	email := fmt.Sprintf("%s-%s@example.test", role, suffix)
	password := "correct-horse-" + suffix
	user, err := h.auth.Register(h.ctx, service.RegisterUser{Email: email, DisplayName: suffix, Password: password, Role: role})
	if err != nil {
		t.Fatalf("register %s: %v", role, err)
	}
	login, err := h.auth.Login(h.ctx, email, password, "login-"+suffix)
	if err != nil {
		t.Fatalf("login %s: %v", role, err)
	}
	principal, err := h.auth.Authenticate(h.ctx, login.Token)
	if err != nil {
		t.Fatalf("authenticate %s: %v", role, err)
	}
	if principal.User.ID != user.ID {
		t.Fatalf("authenticated user = %d, want %d", principal.User.ID, user.ID)
	}
	return service.RequestMeta{Principal: principal, RequestID: "request-" + suffix}, login.Token
}

func (h *harness) approvedProducer(t *testing.T, kind domain.ProducerKind, suffix string) (service.RequestMeta, service.RequestMeta, domain.Producer) {
	t.Helper()
	ownerRole := domain.RoleProducer
	if kind == domain.KindHeritage {
		ownerRole = domain.RoleInheritor
	}
	if kind == domain.KindCreative {
		ownerRole = domain.RoleDesigner
	}
	owner, _ := h.actor(t, ownerRole, "owner-"+suffix)
	inspector, _ := h.actor(t, domain.RoleInspector, "inspector-"+suffix)
	producer, err := h.admission.Submit(h.ctx, owner, "producer "+suffix, kind, "QUAL-"+suffix)
	if err != nil {
		t.Fatalf("submit producer: %v", err)
	}
	approved, err := h.admission.Review(h.ctx, inspector, producer.ID, producer.Version, true)
	if err != nil {
		t.Fatalf("approve producer: %v", err)
	}
	return owner, inspector, approved
}

func (h *harness) acceptedBatch(t *testing.T, kind domain.ProducerKind, suffix string, quantity int) (service.RequestMeta, service.RequestMeta, domain.ProductBatch) {
	t.Helper()
	owner, inspector, producer := h.approvedProducer(t, kind, suffix)
	input := service.BatchInput{
		TraceCode:  "TRACE-" + suffix,
		ProducerID: producer.ID,
		Category:   kind,
		Title:      "batch " + suffix,
		ProducedAt: h.clock.Now().Add(-24 * time.Hour),
		ExpiresAt:  h.clock.Now().Add(90 * 24 * time.Hour),
		Quantity:   quantity,
	}
	batch, err := h.batches.Submit(h.ctx, owner, input)
	if err != nil {
		t.Fatalf("submit batch: %v", err)
	}
	accepted, err := h.batches.Accept(h.ctx, inspector, batch.ID, batch.Version, quantity, "Jiangxi")
	if err != nil {
		t.Fatalf("accept batch: %v", err)
	}
	return owner, inspector, accepted
}

func (h *harness) activeConsignment(t *testing.T, suffix string, quantity int, price int64) (service.RequestMeta, service.RequestMeta, domain.ProductBatch, domain.Consignment) {
	t.Helper()
	owner, _, batch := h.acceptedBatch(t, domain.KindTea, suffix, quantity)
	storeActor, _ := h.actor(t, domain.RoleStore, "store-"+suffix)
	transfer, err := h.custody.Prepare(h.ctx, owner, batch.ID, batch.Version, storeActor.Principal.User.ID, quantity)
	if err != nil {
		t.Fatalf("prepare transfer: %v", err)
	}
	dispatched, err := h.custody.Dispatch(h.ctx, owner, transfer.ID, transfer.Version)
	if err != nil {
		t.Fatalf("dispatch transfer: %v", err)
	}
	consignment, err := h.custody.Receive(h.ctx, storeActor, transfer.ID, dispatched.Version, price)
	if err != nil {
		t.Fatalf("receive transfer: %v", err)
	}
	return owner, storeActor, batch, consignment
}

func TestAuthLoginLogoutAndExpiryLifecycle(t *testing.T) {
	h := newHarness(t)
	meta, token := h.actor(t, domain.RoleInspector, "auth")
	if err := h.auth.Logout(h.ctx, meta); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := h.auth.Authenticate(h.ctx, token); !apperror.IsCode(err, apperror.CodeUnauthenticated) {
		t.Fatalf("revoked authentication error = %v", err)
	}
	expiring, expiringToken := h.actor(t, domain.RoleStore, "expiring")
	if expiring.Principal.User.Role != domain.RoleStore {
		t.Fatalf("role = %s", expiring.Principal.User.Role)
	}
	h.clock.Advance(2 * time.Hour)
	if _, err := h.auth.Authenticate(h.ctx, expiringToken); !apperror.IsCode(err, apperror.CodeExpired) {
		t.Fatalf("expiry boundary error = %v", err)
	}
	removed, err := h.auth.PurgeExpired(h.ctx)
	if err != nil || removed < 1 {
		t.Fatalf("purge = %d, %v", removed, err)
	}
}

func TestRoleBoundariesRejectUnrelatedActors(t *testing.T) {
	h := newHarness(t)
	storeActor, _ := h.actor(t, domain.RoleStore, "role-store")
	if _, err := h.admission.Submit(h.ctx, storeActor, "invalid producer", domain.KindTea, "Q"); !apperror.IsCode(err, apperror.CodeForbidden) {
		t.Fatalf("store admission error = %v", err)
	}
	producerActor, _ := h.actor(t, domain.RoleProducer, "role-producer")
	if _, _, err := h.admission.List(h.ctx, producerActor, "", repository.Page{}); !apperror.IsCode(err, apperror.CodeForbidden) {
		t.Fatalf("producer list error = %v", err)
	}
	if _, err := h.settlements.ClosePeriod(h.ctx, storeActor, h.clock.Now().Add(-time.Hour), h.clock.Now()); !apperror.IsCode(err, apperror.CodeForbidden) {
		t.Fatalf("store settlement error = %v", err)
	}
}

func TestAdmissionReviewAndFilteredPagination(t *testing.T) {
	h := newHarness(t)
	inspector, _ := h.actor(t, domain.RoleInspector, "list-inspector")
	for i := 0; i < 5; i++ {
		owner, _ := h.actor(t, domain.RoleProducer, fmt.Sprintf("list-owner-%d", i))
		producer, err := h.admission.Submit(h.ctx, owner, fmt.Sprintf("producer %d", i), domain.KindTea, fmt.Sprintf("QUAL-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			if _, err := h.admission.Review(h.ctx, inspector, producer.ID, producer.Version, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	values, total, err := h.admission.List(h.ctx, inspector, domain.ProducerApproved, repository.Page{Limit: 2, Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(values) != 2 {
		t.Fatalf("approved total/page = %d/%d", total, len(values))
	}
}

func TestGrantAcceptanceConsumesQuotaAtomically(t *testing.T) {
	h := newHarness(t)
	owner, inspector, producer := h.approvedProducer(t, domain.KindHeritage, "grant-success")
	grant, err := h.grants.Create(h.ctx, owner, service.GrantInput{Reference: "GRANT-SUCCESS", ProducerID: producer.ID, Category: "heritage", Territory: "Jiangxi", ValidFrom: h.clock.Now().Add(-time.Hour), ValidUntil: h.clock.Now().Add(30 * 24 * time.Hour), Quota: 20})
	if err != nil {
		t.Fatal(err)
	}
	grant, err = h.grants.Activate(h.ctx, owner, grant.ID, grant.Version)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := h.batches.Submit(h.ctx, owner, service.BatchInput{TraceCode: "TRACE-GRANT", ProducerID: producer.ID, GrantID: &grant.ID, Category: domain.KindHeritage, Title: "heritage craft", ProducedAt: h.clock.Now().Add(-time.Hour), ExpiresAt: h.clock.Now().Add(90 * 24 * time.Hour), Quantity: 12})
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := h.batches.Accept(h.ctx, inspector, batch.ID, batch.Version, 12, "jiangxi")
	if err != nil {
		t.Fatal(err)
	}
	if accepted.State != domain.BatchAccepted || accepted.AvailableQuantity != 12 {
		t.Fatalf("accepted = %+v", accepted)
	}
	var stored domain.CultureGrant
	if err := h.store.View(h.ctx, func(tx repository.Tx) error {
		var err error
		stored, err = tx.GrantByID(h.ctx, grant.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if stored.Consumed != 12 || stored.Version != grant.Version+1 {
		t.Fatalf("stored grant = %+v", stored)
	}
}

func TestGrantScopeFailureRollsBackAcceptanceAndQuota(t *testing.T) {
	h := newHarness(t)
	owner, inspector, producer := h.approvedProducer(t, domain.KindCreative, "grant-rollback")
	grant, _ := h.grants.Create(h.ctx, owner, service.GrantInput{Reference: "GRANT-ROLLBACK", ProducerID: producer.ID, Category: "creative", Territory: "Jiangxi", ValidFrom: h.clock.Now().Add(-time.Hour), ValidUntil: h.clock.Now().Add(24 * time.Hour), Quota: 10})
	grant, _ = h.grants.Activate(h.ctx, owner, grant.ID, grant.Version)
	batch, err := h.batches.Submit(h.ctx, owner, service.BatchInput{TraceCode: "TRACE-ROLLBACK", ProducerID: producer.ID, GrantID: &grant.ID, Category: domain.KindCreative, Title: "creative item", ProducedAt: h.clock.Now().Add(-time.Hour), ExpiresAt: h.clock.Now().Add(24 * time.Hour), Quantity: 8})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.batches.Accept(h.ctx, inspector, batch.ID, batch.Version, 8, "Zhejiang"); !apperror.IsCode(err, apperror.CodeForbidden) {
		t.Fatalf("scope error = %v", err)
	}
	var storedBatch domain.ProductBatch
	var storedGrant domain.CultureGrant
	if err := h.store.View(h.ctx, func(tx repository.Tx) error {
		var err error
		storedBatch, err = tx.BatchByID(h.ctx, batch.ID)
		if err != nil {
			return err
		}
		storedGrant, err = tx.GrantByID(h.ctx, grant.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if storedBatch.State != domain.BatchSubmitted || storedBatch.AcceptedQuantity != 0 || storedGrant.Consumed != 0 {
		t.Fatalf("failed acceptance leaked state: batch=%+v grant=%+v", storedBatch, storedGrant)
	}
}

func TestBulkAcceptanceReturnsPerItemSuccessAndFailure(t *testing.T) {
	h := newHarness(t)
	owner, inspector, producer := h.approvedProducer(t, domain.KindTea, "bulk")
	makeBatch := func(trace string, quantity int) domain.ProductBatch {
		batch, err := h.batches.Submit(h.ctx, owner, service.BatchInput{TraceCode: trace, ProducerID: producer.ID, Category: domain.KindTea, Title: trace, ProducedAt: h.clock.Now().Add(-time.Hour), ExpiresAt: h.clock.Now().Add(24 * time.Hour), Quantity: quantity})
		if err != nil {
			t.Fatal(err)
		}
		return batch
	}
	valid := makeBatch("BULK-VALID", 10)
	invalid := makeBatch("BULK-INVALID", 3)
	results, err := h.batches.BulkAccept(h.ctx, inspector, []service.AcceptItem{
		{BatchID: valid.ID, ExpectedVersion: valid.Version, Quantity: 8, Territory: "Jiangxi"},
		{BatchID: invalid.ID, ExpectedVersion: invalid.Version, Quantity: 9, Territory: "Jiangxi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Batch == nil || results[0].Error != nil || results[1].Batch != nil || results[1].Error == nil {
		t.Fatalf("bulk results = %+v", results)
	}
	if results[1].Error.Code != apperror.CodeValidation {
		t.Fatalf("failed item code = %s", results[1].Error.Code)
	}
	var storedValid, storedInvalid domain.ProductBatch
	if err := h.store.View(h.ctx, func(tx repository.Tx) error {
		var err error
		storedValid, err = tx.BatchByID(h.ctx, valid.ID)
		if err == nil {
			storedInvalid, err = tx.BatchByID(h.ctx, invalid.ID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if storedValid.State != domain.BatchAccepted || storedInvalid.State != domain.BatchSubmitted {
		t.Fatalf("bulk persistence = valid:%s invalid:%s", storedValid.State, storedInvalid.State)
	}
}

func TestCustodyTransferRequiresOwnerAndStore(t *testing.T) {
	h := newHarness(t)
	owner, _, batch := h.acceptedBatch(t, domain.KindTea, "custody", 20)
	storeActor, _ := h.actor(t, domain.RoleStore, "custody-store")
	otherOwner, _ := h.actor(t, domain.RoleProducer, "custody-other")
	if _, err := h.custody.Prepare(h.ctx, otherOwner, batch.ID, batch.Version, storeActor.Principal.User.ID, 5); err == nil {
		t.Fatal("another producer prepared transfer")
	}
	transfer, err := h.custody.Prepare(h.ctx, owner, batch.ID, batch.Version, storeActor.Principal.User.ID, 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.custody.Receive(h.ctx, storeActor, transfer.ID, transfer.Version, 1000); err == nil {
		t.Fatal("prepared transfer was received before dispatch")
	}
	dispatched, err := h.custody.Dispatch(h.ctx, owner, transfer.ID, transfer.Version)
	if err != nil {
		t.Fatal(err)
	}
	consignment, err := h.custody.Receive(h.ctx, storeActor, transfer.ID, dispatched.Version, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if consignment.State != domain.ConsignmentActive || consignment.Quantity != 20 {
		t.Fatalf("consignment = %+v", consignment)
	}
}

func TestSaleRedemptionIsIdempotentAndRejectsMismatchedReuse(t *testing.T) {
	h := newHarness(t)
	_, storeActor, _, consignment := h.activeConsignment(t, "idempotent", 10, 2500)
	input := service.RedeemInput{ConsignmentID: consignment.ID, ExpectedVersion: consignment.Version, Quantity: 3, IdempotencyKey: "pos-command-1"}
	first, err := h.sales.Redeem(h.ctx, storeActor, input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.sales.Redeem(h.ctx, storeActor, input)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID || first.Reference != second.Reference {
		t.Fatalf("idempotent results differ: %+v %+v", first, second)
	}
	input.Quantity = 4
	if _, err := h.sales.Redeem(h.ctx, storeActor, input); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("mismatched key error = %v", err)
	}
	var stored domain.Consignment
	if err := h.store.View(h.ctx, func(tx repository.Tx) error {
		var err error
		stored, err = tx.ConsignmentByID(h.ctx, consignment.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if stored.SoldQuantity != 3 {
		t.Fatalf("sold quantity = %d, want 3", stored.SoldQuantity)
	}
}

func TestConcurrentSaleCommandsProtectQuantity(t *testing.T) {
	h := newHarness(t)
	_, storeActor, _, consignment := h.activeConsignment(t, "concurrent-sale", 5, 1000)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := h.sales.Redeem(h.ctx, storeActor, service.RedeemInput{ConsignmentID: consignment.ID, ExpectedVersion: consignment.Version, Quantity: 4, IdempotencyKey: fmt.Sprintf("concurrent-%d", i)})
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var successes int
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		if !apperror.IsCode(err, apperror.CodeConflict) {
			t.Fatalf("concurrent sale error = %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful sales = %d, want 1", successes)
	}
}

func TestQualityRecallPersistsStateAndDurableJobTogether(t *testing.T) {
	h := newHarness(t)
	_, storeActor, batch, consignment := h.activeConsignment(t, "recall", 12, 1000)
	inspector, _ := h.actor(t, domain.RoleInspector, "recall-inspector")
	dispute, err := h.quality.OpenDispute(h.ctx, inspector, batch.ID, consignment.ID, consignment.Version, 4, "seal damage")
	if err != nil {
		t.Fatal(err)
	}
	if dispute.State != domain.DisputeOpen || dispute.Quantity != 4 {
		t.Fatalf("dispute = %+v", dispute)
	}
	recall, err := h.quality.ResolveRecall(h.ctx, inspector, dispute.ID, dispute.Version, "scope entire batch")
	if err != nil {
		t.Fatal(err)
	}
	if recall.State != domain.RecallPlanned || recall.TargetQuantity != batch.AcceptedQuantity {
		t.Fatalf("recall = %+v", recall)
	}
	job, err := h.store.ClaimDueJob(h.ctx, h.clock.Now())
	if err != nil {
		t.Fatalf("claim recall job: %v", err)
	}
	var payload map[string]int64
	if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
		t.Fatal(err)
	}
	if job.Kind != "activate_recall" || payload["recall_id"] != recall.ID {
		t.Fatalf("job = %+v payload=%v", job, payload)
	}
	if err := h.jobs.Execute(h.ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := h.store.CompleteJob(h.ctx, job.ID, h.clock.Now()); err != nil {
		t.Fatal(err)
	}
	var active domain.Recall
	if err := h.store.View(h.ctx, func(tx repository.Tx) error {
		var err error
		active, err = tx.RecallByID(h.ctx, recall.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	partial, err := h.quality.ReceiveReturn(h.ctx, storeActor, active.ID, active.Version, 5, "producer quarantine")
	if err != nil {
		t.Fatal(err)
	}
	if partial.RecoveredQuantity != 5 || partial.State != domain.RecallActive {
		t.Fatalf("partial return = %+v", partial)
	}
	complete, err := h.quality.ReceiveReturn(h.ctx, storeActor, partial.ID, partial.Version, partial.TargetQuantity-5, "producer quarantine")
	if err != nil {
		t.Fatal(err)
	}
	if complete.RecoveredQuantity != complete.TargetQuantity || complete.State != domain.RecallCompleted {
		t.Fatalf("complete return = %+v", complete)
	}
}

func TestSettlementClaimsEligibleSalesOnceAndBalancesShares(t *testing.T) {
	h := newHarness(t)
	_, storeActor, _, consignment := h.activeConsignment(t, "settlement", 10, 1000)
	if _, err := h.sales.Redeem(h.ctx, storeActor, service.RedeemInput{ConsignmentID: consignment.ID, ExpectedVersion: consignment.Version, Quantity: 4, IdempotencyKey: "settlement-sale"}); err != nil {
		t.Fatal(err)
	}
	h.clock.Advance(time.Hour)
	settler, _ := h.actor(t, domain.RoleSettlement, "settler")
	settlement, err := h.settlements.ClosePeriod(h.ctx, settler, h.clock.Now().Add(-2*time.Hour), h.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if settlement.State != domain.SettlementPosted || settlement.GrossCents != 4000 {
		t.Fatalf("settlement = %+v", settlement)
	}
	if err := settlement.Split.Validate(settlement.GrossCents); err != nil {
		t.Fatalf("split does not balance: %v", err)
	}
	if _, err := h.settlements.ClosePeriod(h.ctx, settler, h.clock.Now().Add(-2*time.Hour), h.clock.Now()); !apperror.IsCode(err, apperror.CodeNotFound) {
		t.Fatalf("second settlement error = %v", err)
	}
}

func TestCancelledContextAbortsSettlementClosePeriod(t *testing.T) {
	h := newHarness(t)
	_, storeActor, _, consignment := h.activeConsignment(t, "cancel-settlement", 10, 1000)
	if _, err := h.sales.Redeem(h.ctx, storeActor, service.RedeemInput{ConsignmentID: consignment.ID, ExpectedVersion: consignment.Version, Quantity: 4, IdempotencyKey: "cancel-settlement-sale"}); err != nil {
		t.Fatal(err)
	}
	h.clock.Advance(time.Hour)
	settler, _ := h.actor(t, domain.RoleSettlement, "cancel-settler")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := h.settlements.ClosePeriod(ctx, settler, h.clock.Now().Add(-2*time.Hour), h.clock.Now())
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled close period error = %v", err)
	}
	var unsettled int64
	if err := h.store.View(h.ctx, func(tx repository.Tx) error {
		sales, err := tx.UnsettledSales(h.ctx, h.clock.Now().Add(-2*time.Hour), h.clock.Now())
		unsettled = int64(len(sales))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if unsettled == 0 {
		t.Fatalf("cancelled close period persisted settlement on sale")
	}
}

func TestCancelledContextStopsServiceBeforeMutation(t *testing.T) {
	h := newHarness(t)
	owner, _ := h.actor(t, domain.RoleProducer, "cancelled")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := h.admission.Submit(ctx, owner, "cancelled producer", domain.KindTea, "CANCELLED")
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled submit error = %v", err)
	}
	var count int
	values, _, listErr := h.admission.List(h.ctx, service.RequestMeta{Principal: service.Principal{User: domain.User{ID: 999, Role: domain.RoleInspector, Active: true}}, RequestID: "check"}, "", repository.Page{})
	if listErr != nil {
		t.Fatal(listErr)
	}
	for _, value := range values {
		if value.QualificationRef == "CANCELLED" {
			count++
		}
	}
	if count != 0 {
		t.Fatalf("cancelled mutation persisted %d producers", count)
	}
}
