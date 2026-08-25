package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

func seedJob(t *testing.T, store *Store, key string, runAfter time.Time, maxAttempts int) domain.Job {
	t.Helper()
	job := domain.Job{Kind: "test", DedupeKey: key, Payload: `{}`, State: domain.JobQueued, MaxAttempts: maxAttempts, RunAfter: runAfter, CreatedAt: runAfter, UpdatedAt: runAfter}
	err := store.Transact(context.Background(), func(tx repository.Tx) error {
		created, err := tx.CreateJob(context.Background(), job)
		job = created
		return err
	})
	if err != nil {
		t.Fatalf("seed job: %v", err)
	}
	return job
}

func TestClaimDueJobUsesDurableStateTransition(t *testing.T) {
	store, _ := openTestStore(t)
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	seedJob(t, store, "later", now.Add(time.Hour), 3)
	due := seedJob(t, store, "due", now.Add(-time.Minute), 3)
	claimed, err := store.ClaimDueJob(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if claimed.ID != due.ID || claimed.State != domain.JobRunning || claimed.Attempts != 1 || claimed.LockedAt == nil {
		t.Fatalf("claimed = %+v", claimed)
	}
	if _, err := store.ClaimDueJob(context.Background(), now); !apperror.IsCode(err, apperror.CodeNotFound) {
		t.Fatalf("second claim error = %v, want not found", err)
	}
}

func TestCompleteJobRequiresRunningOwnership(t *testing.T) {
	store, _ := openTestStore(t)
	now := time.Now().UTC()
	job := seedJob(t, store, "complete", now, 3)
	if err := store.CompleteJob(context.Background(), job.ID, now); !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("unclaimed completion error = %v", err)
	}
	claimed, err := store.ClaimDueJob(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CompleteJob(context.Background(), claimed.ID, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := store.db.QueryRow(`SELECT state FROM jobs WHERE id=?`, claimed.ID).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "succeeded" {
		t.Fatalf("state = %s, want succeeded", state)
	}
}

func TestRetryJobSchedulesAndEventuallyFails(t *testing.T) {
	store, _ := openTestStore(t)
	now := time.Now().UTC()
	seedJob(t, store, "retry", now, 2)
	first, err := store.ClaimDueJob(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RetryJob(context.Background(), first.ID, "temporary", now.Add(time.Second), false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ClaimDueJob(context.Background(), now); !apperror.IsCode(err, apperror.CodeNotFound) {
		t.Fatalf("early retry claim error = %v", err)
	}
	second, err := store.ClaimDueJob(context.Background(), now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if second.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", second.Attempts)
	}
	if err := store.RetryJob(context.Background(), second.ID, "permanent", now.Add(time.Hour), true); err != nil {
		t.Fatal(err)
	}
	var state, lastError string
	if err := store.db.QueryRow(`SELECT state,last_error FROM jobs WHERE id=?`, second.ID).Scan(&state, &lastError); err != nil {
		t.Fatal(err)
	}
	if state != "failed" || lastError != "permanent" {
		t.Fatalf("terminal job = %s/%q", state, lastError)
	}
}

func TestRecoverRunningJobsSeparatesRetryAndTerminal(t *testing.T) {
	store, _ := openTestStore(t)
	now := time.Now().UTC()
	first := seedJob(t, store, "recover-retry", now, 3)
	second := seedJob(t, store, "recover-fail", now, 1)
	if _, err := store.db.Exec(`UPDATE jobs SET state='running',attempts=1,locked_at=? WHERE id IN (?,?)`, formatTime(now), first.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	count, err := store.RecoverJobs(context.Background(), now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("recovered = %d, want 2", count)
	}
	states := map[int64]string{}
	rows, err := store.db.Query(`SELECT id,state FROM jobs WHERE id IN (?,?)`, first.ID, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var state string
		if err := rows.Scan(&id, &state); err != nil {
			t.Fatal(err)
		}
		states[id] = state
	}
	if states[first.ID] != "retry" || states[second.ID] != "failed" {
		t.Fatalf("recovered states = %#v", states)
	}
}

func TestJobDedupeKeyPreventsDuplicateDurableWork(t *testing.T) {
	store, _ := openTestStore(t)
	now := time.Now().UTC()
	seedJob(t, store, "same-work", now, 3)
	job := domain.Job{Kind: "test", DedupeKey: "same-work", Payload: `{}`, State: domain.JobQueued, MaxAttempts: 3, RunAfter: now, CreatedAt: now, UpdatedAt: now}
	err := store.Transact(context.Background(), func(tx repository.Tx) error {
		_, err := tx.CreateJob(context.Background(), job)
		return err
	})
	if !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("duplicate job error = %v, want conflict", err)
	}
}
