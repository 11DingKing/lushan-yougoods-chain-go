package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/clock"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

type Handler interface {
	Execute(context.Context, domain.Job) error
	ScheduleGrantExpiry(context.Context) error
}

type Worker struct {
	store                repository.Store
	handler              Handler
	clock                clock.Clock
	logger               *slog.Logger
	poll, attemptTimeout time.Duration
}

func New(store repository.Store, handler Handler, clock clock.Clock, logger *slog.Logger, poll, attemptTimeout time.Duration) (*Worker, error) {
	if store == nil || handler == nil || clock == nil || logger == nil {
		return nil, errors.New("worker dependencies are required")
	}
	if poll <= 0 || attemptTimeout <= 0 {
		return nil, errors.New("worker durations must be positive")
	}
	return &Worker{store: store, handler: handler, clock: clock, logger: logger, poll: poll, attemptTimeout: attemptTimeout}, nil
}

func (w *Worker) Run(ctx context.Context) error {
	if _, err := w.store.RecoverJobs(ctx, w.clock.Now()); err != nil {
		return err
	}
	ticker := time.NewTicker(w.poll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := w.step(ctx); err != nil && !apperror.IsCode(err, apperror.CodeNotFound) {
				w.logger.ErrorContext(ctx, "worker step failed", "error", err)
			}
		}
	}
}

func (w *Worker) step(ctx context.Context) error {
	if err := w.handler.ScheduleGrantExpiry(ctx); err != nil {
		w.logger.WarnContext(ctx, "schedule expiry jobs failed", "error", err)
	}
	job, err := w.store.ClaimDueJob(ctx, w.clock.Now())
	if err != nil {
		return err
	}
	attemptCtx, cancel := context.WithTimeout(ctx, w.attemptTimeout)
	defer cancel()
	err = w.handler.Execute(attemptCtx, job)
	if err == nil {
		return w.store.CompleteJob(ctx, job.ID, w.clock.Now())
	}
	terminal := job.Attempts >= job.MaxAttempts
	runAfter := w.clock.Now().Add(job.RetryDelay())
	if retryErr := w.store.RetryJob(ctx, job.ID, err.Error(), runAfter, terminal); retryErr != nil {
		return errors.Join(err, retryErr)
	}
	return err
}

func (w *Worker) RunOnce(ctx context.Context) error { return w.step(ctx) }
