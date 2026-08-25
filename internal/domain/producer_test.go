package domain

import (
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func TestNewProducerValidatesIdentityAndKind(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 25, 1, 2, 3, 0, time.UTC)
	cases := []struct {
		name          string
		ownerID       int64
		display       string
		kind          ProducerKind
		qualification string
		wantErr       bool
	}{
		{"tea", 1, "云雾茶合作社", KindTea, "QA-TEA-1", false},
		{"food", 2, "山味食品坊", KindFood, "QA-FOOD-1", false},
		{"heritage", 3, "非遗工坊", KindHeritage, "HERITAGE-1", false},
		{"creative", 4, "设计工作室", KindCreative, "DESIGN-1", false},
		{"missing owner", 0, "合作社", KindTea, "QA-1", true},
		{"missing name", 1, " ", KindTea, "QA-1", true},
		{"missing qualification", 1, "合作社", KindTea, " ", true},
		{"unknown kind", 1, "合作社", ProducerKind("tour"), "QA-1", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewProducer(tc.ownerID, tc.display, tc.kind, tc.qualification, now)
			if tc.wantErr {
				if !apperror.IsCode(err, apperror.CodeValidation) {
					t.Fatalf("error = %v, want validation", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewProducer: %v", err)
			}
			if got.State != ProducerPending || got.Version != 1 {
				t.Fatalf("new producer state/version = %s/%d", got.State, got.Version)
			}
			if !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) {
				t.Fatalf("timestamps were not normalized: %+v", got)
			}
		})
	}
}

func TestProducerReviewIsSingleTransition(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 25, 8, 0, 0, 0, time.UTC)
	producer, err := NewProducer(8, "庐山茶园", KindTea, "QUAL-8", now)
	if err != nil {
		t.Fatal(err)
	}
	reviewed, err := producer.Review(true, 99, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	if reviewed.State != ProducerApproved || reviewed.Version != 2 {
		t.Fatalf("review result = %+v", reviewed)
	}
	if reviewed.ReviewedBy == nil || *reviewed.ReviewedBy != 99 {
		t.Fatalf("reviewer = %v", reviewed.ReviewedBy)
	}
	if reviewed.ReviewedAt == nil || !reviewed.ReviewedAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("review time = %v", reviewed.ReviewedAt)
	}
	if _, err := reviewed.Review(false, 100, now.Add(2*time.Hour)); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("second review error = %v, want conflict", err)
	}
}

func TestProducerReviewCanRejectButRejectedCannotSupply(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	producer, _ := NewProducer(10, "不合格食品坊", KindFood, "QUAL-X", now)
	rejected, err := producer.Review(false, 11, now)
	if err != nil {
		t.Fatal(err)
	}
	if rejected.State != ProducerRejected {
		t.Fatalf("state = %s, want rejected", rejected.State)
	}
	if err := rejected.EnsureApproved(); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("EnsureApproved error = %v, want conflict", err)
	}
}

func TestProducerApprovalGate(t *testing.T) {
	t.Parallel()
	states := []struct {
		state ProducerState
		ok    bool
	}{
		{ProducerPending, false},
		{ProducerApproved, true},
		{ProducerRejected, false},
		{ProducerSuspended, false},
	}
	for _, tc := range states {
		t.Run(string(tc.state), func(t *testing.T) {
			err := (Producer{State: tc.state}).EnsureApproved()
			if tc.ok && err != nil {
				t.Fatalf("approved state rejected: %v", err)
			}
			if !tc.ok && !apperror.IsCode(err, apperror.CodeConflict) {
				t.Fatalf("state %s error = %v", tc.state, err)
			}
		})
	}
}
