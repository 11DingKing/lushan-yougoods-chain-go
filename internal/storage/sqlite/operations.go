package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

func (q *queries) IdempotencyByKey(ctx context.Context, actorID int64, operation, key string) (repository.IdempotencyRecord, error) {
	var value repository.IdempotencyRecord
	var created, expires string
	err := q.executor.QueryRowContext(ctx, `SELECT actor_user_id,operation,idempotency_key,request_hash,result_ref,response_json,created_at,expires_at FROM idempotency_records WHERE actor_user_id=? AND operation=? AND idempotency_key=?`, actorID, operation, key).Scan(&value.ActorUserID, &value.Operation, &value.Key, &value.RequestHash, &value.ResultRef, &value.ResponseJSON, &created, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return value, apperror.NotFound("idempotency record not found")
	}
	if err != nil {
		return value, mapError("read idempotency record", err)
	}
	value.CreatedAt, err = parseTime(created)
	if err == nil {
		value.ExpiresAt, err = parseTime(expires)
	}
	return value, err
}

func (q *queries) CreateIdempotency(ctx context.Context, value repository.IdempotencyRecord) error {
	_, err := q.executor.ExecContext(ctx, `INSERT INTO idempotency_records(actor_user_id,operation,idempotency_key,request_hash,result_ref,response_json,created_at,expires_at) VALUES(?,?,?,?,?,?,?,?)`, value.ActorUserID, value.Operation, value.Key, value.RequestHash, value.ResultRef, value.ResponseJSON, formatTime(value.CreatedAt), formatTime(value.ExpiresAt))
	return mapError("create idempotency record", err)
}

func (q *queries) AppendAudit(ctx context.Context, event audit.Event) error {
	_, err := q.executor.ExecContext(ctx, `INSERT INTO audit_events(actor_user_id,request_id,object_type,object_ref,action,outcome,details,occurred_at) VALUES(?,?,?,?,?,?,?,?)`, event.ActorID, event.RequestID, event.ObjectType, event.ObjectRef, event.Action, event.Outcome, event.Details, formatTime(event.OccurredAt))
	return mapError("append audit event", err)
}

func (q *queries) CreateJob(ctx context.Context, value domain.Job) (domain.Job, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO jobs(kind,dedupe_key,payload,state,attempts,max_attempts,run_after,locked_at,last_error,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, value.Kind, value.DedupeKey, value.Payload, value.State, value.Attempts, value.MaxAttempts, formatTime(value.RunAfter), nullTime(value.LockedAt), value.LastError, formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return domain.Job{}, mapError("create job", err)
	}
	value.ID, err = result.LastInsertId()
	return value, err
}

func scanJob(scanner interface{ Scan(...any) error }) (domain.Job, error) {
	var value domain.Job
	var runAfter, created, updated string
	var locked, lastErr sql.NullString
	err := scanner.Scan(&value.ID, &value.Kind, &value.DedupeKey, &value.Payload, &value.State, &value.Attempts, &value.MaxAttempts, &runAfter, &locked, &lastErr, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return value, apperror.NotFound("job not found")
	}
	if err != nil {
		return value, mapError("read job", err)
	}
	value.RunAfter, err = parseTime(runAfter)
	if locked.Valid && err == nil {
		parsed, parseErr := parseTime(locked.String)
		err = parseErr
		value.LockedAt = &parsed
	}
	if lastErr.Valid {
		value.LastError = &lastErr.String
	}
	if err == nil {
		value.CreatedAt, err = parseTime(created)
	}
	if err == nil {
		value.UpdatedAt, err = parseTime(updated)
	}
	return value, err
}

func (s *Store) ClaimDueJob(ctx context.Context, at time.Time) (domain.Job, error) {
	var claimed domain.Job
	err := s.Transact(ctx, func(tx repository.Tx) error {
		q := tx.(*queries)
		job, err := scanJob(q.executor.QueryRowContext(ctx, `SELECT id,kind,dedupe_key,payload,state,attempts,max_attempts,run_after,locked_at,last_error,created_at,updated_at FROM jobs WHERE state IN ('queued','retry') AND run_after<=? ORDER BY run_after,id LIMIT 1`, formatTime(at)))
		if err != nil {
			return err
		}
		result, err := q.executor.ExecContext(ctx, `UPDATE jobs SET state='running',attempts=attempts+1,locked_at=?,updated_at=? WHERE id=? AND state IN ('queued','retry')`, formatTime(at), formatTime(at), job.ID)
		if err := affected("claim job", result, err); err != nil {
			return err
		}
		job.State = domain.JobRunning
		job.Attempts++
		locked := at.UTC()
		job.LockedAt = &locked
		job.UpdatedAt = locked
		claimed = job
		return nil
	})
	return claimed, err
}

func (s *Store) CompleteJob(ctx context.Context, id int64, at time.Time) error {
	result, err := s.db.ExecContext(ctx, `UPDATE jobs SET state='succeeded',locked_at=NULL,last_error=NULL,updated_at=? WHERE id=? AND state='running'`, formatTime(at), id)
	return affected("complete job", result, err)
}

func (s *Store) RetryJob(ctx context.Context, id int64, message string, runAfter time.Time, terminal bool) error {
	state := "retry"
	if terminal {
		state = "failed"
	}
	result, err := s.db.ExecContext(ctx, `UPDATE jobs SET state=?,locked_at=NULL,last_error=?,run_after=?,updated_at=? WHERE id=? AND state='running'`, state, message, formatTime(runAfter), formatTime(time.Now()), id)
	return affected("retry job", result, err)
}

func (s *Store) RecoverJobs(ctx context.Context, at time.Time) (int64, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE jobs SET state=CASE WHEN attempts>=max_attempts THEN 'failed' ELSE 'retry' END,locked_at=NULL,last_error='worker interrupted before completion',run_after=?,updated_at=? WHERE state='running'`, formatTime(at), formatTime(at))
	if err != nil {
		return 0, mapError("recover jobs", err)
	}
	return result.RowsAffected()
}
