package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/clock"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/storage/sqlite"
)

type fakeHandler struct {
	mu             sync.Mutex
	executeErr     error
	executed       []domain.Job
	scheduleCalls  int
	executeStarted chan struct{}
	waitForContext bool
}

func (h *fakeHandler) ScheduleGrantExpiry(context.Context) error {
	h.mu.Lock()
	h.scheduleCalls++
	h.mu.Unlock()
	return nil
}

func (h *fakeHandler) Execute(ctx context.Context, job domain.Job) error {
	h.mu.Lock()
	h.executed = append(h.executed, job)
	started := h.executeStarted
	wait := h.waitForContext
	err := h.executeErr
	h.mu.Unlock()
	if started != nil {
		select {
		case <-started:
		default:
			close(started)
		}
	}
	if wait {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func workerFixture(t *testing.T, handler *fakeHandler, attemptTimeout time.Duration) (*Worker, *sqlite.Store, *clock.Fixed) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	fixed := clock.NewFixed(time.Date(2026, 8, 25, 13, 0, 0, 0, time.UTC))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	value, err := New(store, handler, fixed, logger, time.Millisecond, attemptTimeout)
	if err != nil {
		t.Fatal(err)
	}
	return value, store, fixed
}

func addJob(t *testing.T, store *sqlite.Store, now time.Time, key string, maxAttempts int) domain.Job {
	t.Helper()
	job := domain.Job{Kind: "test", DedupeKey: key, Payload: `{}`, State: domain.JobQueued, MaxAttempts: maxAttempts, RunAfter: now, CreatedAt: now, UpdatedAt: now}
	err := store.Transact(context.Background(), func(tx repository.Tx) error {
		created, err := tx.CreateJob(context.Background(), job)
		job = created
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func TestNewRejectsIncompleteDependenciesAndDurations(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	fixed := clock.NewFixed(time.Now())
	cases := []struct {
		name    string
		poll    time.Duration
		attempt time.Duration
	}{
		{"zero poll", 0, time.Second},
		{"zero attempt", time.Second, 0},
		{"negative poll", -time.Second, time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(nil, &fakeHandler{}, fixed, logger, tc.poll, tc.attempt); err == nil {
				t.Fatal("New unexpectedly succeeded")
			}
		})
	}
}

func TestRunOnceCompletesDurableJobAfterHandlerSuccess(t *testing.T) {
	handler := &fakeHandler{}
	worker, store, fixed := workerFixture(t, handler, time.Second)
	job := addJob(t, store, fixed.Now(), "success", 3)
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	handler.mu.Lock()
	if len(handler.executed) != 1 || handler.executed[0].ID != job.ID || handler.executed[0].Attempts != 1 {
		t.Fatalf("executed = %+v", handler.executed)
	}
	if handler.scheduleCalls != 1 {
		t.Fatalf("schedule calls = %d", handler.scheduleCalls)
	}
	handler.mu.Unlock()
	if _, err := store.ClaimDueJob(context.Background(), fixed.Now()); !apperror.IsCode(err, apperror.CodeNotFound) {
		t.Fatalf("completed job was claimable: %v", err)
	}
}

func TestRunOnceRetriesTransientFailureWithBackoff(t *testing.T) {
	temporary := errors.New("temporary dependency failure")
	handler := &fakeHandler{executeErr: temporary}
	worker, store, fixed := workerFixture(t, handler, time.Second)
	addJob(t, store, fixed.Now(), "retry", 3)
	if err := worker.RunOnce(context.Background()); !errors.Is(err, temporary) {
		t.Fatalf("RunOnce error = %v", err)
	}
	if _, err := store.ClaimDueJob(context.Background(), fixed.Now()); !apperror.IsCode(err, apperror.CodeNotFound) {
		t.Fatalf("retry was due without backoff: %v", err)
	}
	fixed.Advance(time.Second)
	claimed, err := store.ClaimDueJob(context.Background(), fixed.Now())
	if err != nil {
		t.Fatalf("claim after backoff: %v", err)
	}
	if claimed.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", claimed.Attempts)
	}
}

func TestRunOnceMarksTerminalFailureAtAttemptLimit(t *testing.T) {
	handler := &fakeHandler{executeErr: errors.New("permanent")}
	worker, store, fixed := workerFixture(t, handler, time.Second)
	addJob(t, store, fixed.Now(), "terminal", 1)
	if err := worker.RunOnce(context.Background()); err == nil {
		t.Fatal("RunOnce unexpectedly succeeded")
	}
	fixed.Advance(24 * time.Hour)
	if _, err := store.ClaimDueJob(context.Background(), fixed.Now()); !apperror.IsCode(err, apperror.CodeNotFound) {
		t.Fatalf("terminal job was claimable: %v", err)
	}
}

func TestAttemptTimeoutPropagatesCancellationToHandler(t *testing.T) {
	handler := &fakeHandler{waitForContext: true, executeStarted: make(chan struct{})}
	worker, store, fixed := workerFixture(t, handler, 20*time.Millisecond)
	addJob(t, store, fixed.Now(), "timeout", 2)
	started := time.Now()
	err := worker.RunOnce(context.Background())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("RunOnce error = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("attempt cancellation took %s", elapsed)
	}
	select {
	case <-handler.executeStarted:
	default:
		t.Fatal("handler was not started")
	}
}

func TestRunStopsPromptlyWhenParentContextIsCancelled(t *testing.T) {
	handler := &fakeHandler{}
	worker, _, _ := workerFixture(t, handler, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}
