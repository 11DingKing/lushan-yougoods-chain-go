package domain

import (
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func validBatch(t *testing.T, category ProducerKind, grantID *int64) ProductBatch {
	t.Helper()
	now := time.Date(2026, 8, 25, 8, 0, 0, 0, time.UTC)
	batch, err := NewBatch("TRACE-001", 1, grantID, category, "庐山云雾茶", now.Add(-24*time.Hour), now.Add(180*24*time.Hour), now, 100)
	if err != nil {
		t.Fatalf("NewBatch: %v", err)
	}
	return batch
}

func TestNewBatchRequiresGrantForCulturalCategories(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	for _, category := range []ProducerKind{KindHeritage, KindCreative} {
		_, err := NewBatch("T", 1, nil, category, "文化产品", now.Add(-time.Hour), now.Add(time.Hour), now, 1)
		if !apperror.IsCode(err, apperror.CodeValidation) {
			t.Fatalf("category %s error = %v", category, err)
		}
	}
	grantID := int64(8)
	for _, category := range []ProducerKind{KindHeritage, KindCreative} {
		if _, err := NewBatch("T-"+string(category), 1, &grantID, category, "文化产品", now.Add(-time.Hour), now.Add(time.Hour), now, 1); err != nil {
			t.Fatalf("category %s with grant rejected: %v", category, err)
		}
	}
}

func TestNewBatchValidatesTimeAndQuantity(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	cases := []struct {
		name       string
		trace      string
		producerID int64
		title      string
		produced   time.Time
		expires    time.Time
		quantity   int
	}{
		{"trace", "", 1, "tea", now.Add(-time.Hour), now.Add(time.Hour), 1},
		{"producer", "T", 0, "tea", now.Add(-time.Hour), now.Add(time.Hour), 1},
		{"title", "T", 1, "", now.Add(-time.Hour), now.Add(time.Hour), 1},
		{"future production", "T", 1, "tea", now.Add(time.Hour), now.Add(2 * time.Hour), 1},
		{"past expiry", "T", 1, "tea", now.Add(-2 * time.Hour), now.Add(-time.Hour), 1},
		{"reverse dates", "T", 1, "tea", now, now.Add(-time.Hour), 1},
		{"quantity", "T", 1, "tea", now.Add(-time.Hour), now.Add(time.Hour), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewBatch(tc.trace, tc.producerID, nil, KindTea, tc.title, tc.produced, tc.expires, now, tc.quantity)
			if !apperror.IsCode(err, apperror.CodeValidation) {
				t.Fatalf("error = %v, want validation", err)
			}
		})
	}
}

func TestBatchAcceptanceInitializesCustody(t *testing.T) {
	t.Parallel()
	batch := validBatch(t, KindTea, nil)
	accepted, err := batch.Accept(80, batch.CreatedAt.Add(time.Hour))
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if accepted.State != BatchAccepted || accepted.AcceptedQuantity != 80 || accepted.AvailableQuantity != 80 {
		t.Fatalf("accepted batch = %+v", accepted)
	}
	if accepted.Version != batch.Version+1 {
		t.Fatalf("version = %d, want %d", accepted.Version, batch.Version+1)
	}
	if _, err := accepted.Accept(10, batch.CreatedAt.Add(2*time.Hour)); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("repeat acceptance error = %v", err)
	}
}

func TestBatchAcceptanceRejectsInvalidQuantityAndExpiry(t *testing.T) {
	t.Parallel()
	batch := validBatch(t, KindTea, nil)
	for _, quantity := range []int{-1, 0, 101} {
		if _, err := batch.Accept(quantity, batch.CreatedAt); !apperror.IsCode(err, apperror.CodeValidation) {
			t.Fatalf("quantity %d error = %v", quantity, err)
		}
	}
	if _, err := batch.Accept(1, batch.ExpiresAt); !apperror.IsCode(err, apperror.CodeExpired) {
		t.Fatalf("expired acceptance error = %v", err)
	}
}

func TestBatchReserveProtectsAvailableCustody(t *testing.T) {
	t.Parallel()
	batch := validBatch(t, KindTea, nil)
	batch, _ = batch.Accept(80, batch.CreatedAt)
	reserved, err := batch.Reserve(30, batch.CreatedAt.Add(time.Hour))
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if reserved.AvailableQuantity != 50 || reserved.AcceptedQuantity != 80 {
		t.Fatalf("reserved quantities = %+v", reserved)
	}
	for _, quantity := range []int{0, 51} {
		if _, err := reserved.Reserve(quantity, batch.CreatedAt.Add(time.Hour)); !apperror.IsCode(err, apperror.CodeConflict) {
			t.Fatalf("quantity %d error = %v", quantity, err)
		}
	}
}

func TestBatchIsolationAndRecallPreserveQuantities(t *testing.T) {
	t.Parallel()
	batch := validBatch(t, KindFood, nil)
	batch, _ = batch.Accept(50, batch.CreatedAt)
	isolated, err := batch.Isolate(12, batch.CreatedAt.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if isolated.AvailableQuantity != 38 || isolated.IsolatedQuantity != 12 {
		t.Fatalf("isolation result = %+v", isolated)
	}
	recalled, err := isolated.Recall(batch.CreatedAt.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if recalled.State != BatchRecalled || recalled.AvailableQuantity != 38 || recalled.IsolatedQuantity != 12 {
		t.Fatalf("recall corrupted quantities: %+v", recalled)
	}
	if _, err := recalled.Reserve(1, batch.CreatedAt.Add(time.Hour)); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("recalled batch reserve error = %v", err)
	}
}

func TestBatchReserveRejectsExpiryBoundary(t *testing.T) {
	t.Parallel()
	batch := validBatch(t, KindTea, nil)
	batch, _ = batch.Accept(80, batch.CreatedAt)
	if batch.ReserveWindowOpen(batch.ExpiresAt) {
		t.Fatalf("reserve window open at expiry boundary")
	}
	if _, err := batch.Reserve(1, batch.ExpiresAt); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("expiry boundary reserve error = %v", err)
	}
}
