package domain

import (
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func TestDisputeResolutionAllowsOnlyBusinessOutcomes(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	dispute := QualityDispute{State: DisputeOpen, Version: 1, Quantity: 4}
	for _, target := range []DisputeState{DisputeReleased, DisputeReturnRequired, DisputeRecallRequired} {
		resolved, err := dispute.Resolve(target, "inspection conclusion", now)
		if err != nil {
			t.Fatalf("resolve %s: %v", target, err)
		}
		if resolved.State != target || resolved.Version != 2 || resolved.ResolvedAt == nil || resolved.ResolutionNote == nil {
			t.Fatalf("resolved = %+v", resolved)
		}
	}
	if _, err := dispute.Resolve(DisputeState("discarded"), "", now); !apperror.IsCode(err, apperror.CodeValidation) {
		t.Fatalf("unknown resolution error = %v", err)
	}
}

func TestResolvedDisputeCannotChangeOutcome(t *testing.T) {
	t.Parallel()
	dispute := QualityDispute{State: DisputeReleased, Version: 2}
	if _, err := dispute.Resolve(DisputeRecallRequired, "changed mind", time.Now()); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("second resolution error = %v", err)
	}
}

func TestRecallActivationAndRecovery(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	recall := Recall{TargetQuantity: 10, State: RecallPlanned, Version: 1, CreatedAt: now, UpdatedAt: now}
	if _, err := recall.Recover(1, now); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("planned recovery error = %v", err)
	}
	active, err := recall.Activate(now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	partial, err := active.Recover(4, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if partial.RecoveredQuantity != 4 || partial.State != RecallActive {
		t.Fatalf("partial recovery = %+v", partial)
	}
	complete, err := partial.Recover(6, now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if complete.RecoveredQuantity != 10 || complete.State != RecallCompleted {
		t.Fatalf("complete recovery = %+v", complete)
	}
}

func TestRecallRejectsQuantityOverflow(t *testing.T) {
	t.Parallel()
	recall := Recall{TargetQuantity: 5, RecoveredQuantity: 3, State: RecallActive, Version: 2}
	for _, quantity := range []int{0, -1, 3} {
		if _, err := recall.Recover(quantity, time.Now()); !apperror.IsCode(err, apperror.CodeConflict) {
			t.Fatalf("quantity %d error = %v", quantity, err)
		}
	}
}

func TestSplitGrossBalancesWithAndWithoutRights(t *testing.T) {
	t.Parallel()
	cases := []struct {
		gross  int64
		rights bool
		want   Split
	}{
		{10000, false, Split{ProducerCents: 7500, StoreCents: 2500, RightsCents: 0}},
		{10000, true, Split{ProducerCents: 6500, StoreCents: 2500, RightsCents: 1000}},
		{101, true, Split{ProducerCents: 66, StoreCents: 25, RightsCents: 10}},
	}
	for _, tc := range cases {
		got, err := SplitGross(tc.gross, tc.rights)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Fatalf("SplitGross(%d,%t) = %+v, want %+v", tc.gross, tc.rights, got, tc.want)
		}
		if err := got.Validate(tc.gross); err != nil {
			t.Fatalf("balanced split rejected: %v", err)
		}
	}
}

func TestSplitValidationRejectsUnbalancedAndNegativeShares(t *testing.T) {
	t.Parallel()
	if _, err := SplitGross(0, false); !apperror.IsCode(err, apperror.CodeValidation) {
		t.Fatalf("zero gross error = %v", err)
	}
	for _, split := range []Split{
		{ProducerCents: -1, StoreCents: 1},
		{ProducerCents: 50, StoreCents: 40},
		{ProducerCents: 50, StoreCents: 40, RightsCents: 20},
	} {
		if err := split.Validate(100); err == nil {
			t.Fatalf("split %+v unexpectedly valid", split)
		}
	}
}

func TestSettlementPostingRequiresBalancedDraft(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	draft := Settlement{GrossCents: 100, Split: Split{ProducerCents: 65, StoreCents: 25, RightsCents: 10}, State: SettlementDraft, Version: 1}
	posted, err := draft.Post(42, now)
	if err != nil {
		t.Fatal(err)
	}
	if posted.State != SettlementPosted || posted.PostedBy == nil || *posted.PostedBy != 42 || posted.PostedAt == nil || posted.Version != 2 {
		t.Fatalf("posted = %+v", posted)
	}
	if _, err := posted.Post(42, now); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("repeat post error = %v", err)
	}
	unbalanced := draft
	unbalanced.Split.ProducerCents++
	if _, err := unbalanced.Post(42, now); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("unbalanced post error = %v", err)
	}
}

func TestJobRetryDelayIsBoundedExponential(t *testing.T) {
	t.Parallel()
	cases := []struct {
		attempts int
		want     time.Duration
	}{
		{0, time.Second},
		{1, time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
		{8, 128 * time.Second},
		{20, 128 * time.Second},
	}
	for _, tc := range cases {
		if got := (Job{Attempts: tc.attempts}).RetryDelay(); got != tc.want {
			t.Fatalf("attempts %d delay = %s, want %s", tc.attempts, got, tc.want)
		}
	}
}
