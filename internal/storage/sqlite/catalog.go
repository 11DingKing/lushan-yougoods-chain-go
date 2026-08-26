package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

func (q *queries) CreateProducer(ctx context.Context, producer domain.Producer) (domain.Producer, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO producers(owner_user_id,name,kind,qualification_ref,state,reviewed_by,reviewed_at,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, producer.OwnerUserID, producer.Name, producer.Kind, producer.QualificationRef, producer.State, producer.ReviewedBy, nullTime(producer.ReviewedAt), producer.Version, formatTime(producer.CreatedAt), formatTime(producer.UpdatedAt))
	if err != nil {
		return domain.Producer{}, mapError("create producer", err)
	}
	producer.ID, err = result.LastInsertId()
	return producer, err
}

func scanProducer(scanner interface{ Scan(...any) error }) (domain.Producer, error) {
	var value domain.Producer
	var reviewedBy sql.NullInt64
	var reviewedAt sql.NullString
	var created, updated string
	err := scanner.Scan(&value.ID, &value.OwnerUserID, &value.Name, &value.Kind, &value.QualificationRef, &value.State, &reviewedBy, &reviewedAt, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Producer{}, apperror.NotFound("producer not found")
	}
	if err != nil {
		return domain.Producer{}, mapError("read producer", err)
	}
	if reviewedBy.Valid {
		value.ReviewedBy = &reviewedBy.Int64
	}
	if reviewedAt.Valid {
		parsed, parseErr := parseTime(reviewedAt.String)
		if parseErr != nil {
			return domain.Producer{}, parseErr
		}
		value.ReviewedAt = &parsed
	}
	value.CreatedAt, err = parseTime(created)
	if err == nil {
		value.UpdatedAt, err = parseTime(updated)
	}
	return value, err
}

func producerColumns() string {
	return `id,owner_user_id,name,kind,qualification_ref,state,reviewed_by,reviewed_at,version,created_at,updated_at`
}

func (q *queries) ProducerByID(ctx context.Context, id int64) (domain.Producer, error) {
	return scanProducer(q.executor.QueryRowContext(ctx, `SELECT `+producerColumns()+` FROM producers WHERE id=?`, id))
}

func (q *queries) UpdateProducer(ctx context.Context, producer domain.Producer, expected int64) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE producers SET name=?,qualification_ref=?,state=?,reviewed_by=?,reviewed_at=?,version=?,updated_at=? WHERE id=? AND version=?`, producer.Name, producer.QualificationRef, producer.State, producer.ReviewedBy, nullTime(producer.ReviewedAt), producer.Version, formatTime(producer.UpdatedAt), producer.ID, expected)
	return affected("update producer", result, err)
}

func (q *queries) ListProducers(ctx context.Context, state domain.ProducerState, page repository.Page) ([]domain.Producer, int, error) {
	page = page.Normalize()
	where, args := "", []any{}
	if state != "" {
		where, args = " WHERE state=?", append(args, state)
	}
	var total int
	if err := q.executor.QueryRowContext(ctx, `SELECT COUNT(*) FROM producers`+where, args...).Scan(&total); err != nil {
		return nil, 0, mapError("count producers", err)
	}
	args = append(args, page.Limit, page.Offset)
	rows, err := q.executor.QueryContext(ctx, `SELECT `+producerColumns()+` FROM producers`+where+` ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, mapError("list producers", err)
	}
	defer rows.Close()
	values := make([]domain.Producer, 0)
	for rows.Next() {
		value, scanErr := scanProducer(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		values = append(values, value)
	}
	return values, total, rows.Err()
}

func (q *queries) CreateGrant(ctx context.Context, grant domain.CultureGrant) (domain.CultureGrant, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO culture_grants(reference,rights_holder_user_id,grantee_producer_id,category,territory,valid_from,valid_until,quota,consumed,state,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, grant.Reference, grant.RightsHolderUserID, grant.GranteeProducerID, grant.Category, grant.Territory, formatTime(grant.ValidFrom), formatTime(grant.ValidUntil), grant.Quota, grant.Consumed, grant.State, grant.Version, formatTime(grant.CreatedAt), formatTime(grant.UpdatedAt))
	if err != nil {
		return domain.CultureGrant{}, mapError("create grant", err)
	}
	grant.ID, err = result.LastInsertId()
	return grant, err
}

func grantColumns() string {
	return `id,reference,rights_holder_user_id,grantee_producer_id,category,territory,valid_from,valid_until,quota,consumed,state,version,created_at,updated_at`
}

func scanGrant(scanner interface{ Scan(...any) error }) (domain.CultureGrant, error) {
	var value domain.CultureGrant
	var from, until, created, updated string
	err := scanner.Scan(&value.ID, &value.Reference, &value.RightsHolderUserID, &value.GranteeProducerID, &value.Category, &value.Territory, &from, &until, &value.Quota, &value.Consumed, &value.State, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CultureGrant{}, apperror.NotFound("grant not found")
	}
	if err != nil {
		return domain.CultureGrant{}, mapError("read grant", err)
	}
	value.ValidFrom, err = parseTime(from)
	if err == nil {
		value.ValidUntil, err = parseTime(until)
	}
	if err == nil {
		value.CreatedAt, err = parseTime(created)
	}
	if err == nil {
		value.UpdatedAt, err = parseTime(updated)
	}
	return value, err
}

func (q *queries) GrantByID(ctx context.Context, id int64) (domain.CultureGrant, error) {
	return scanGrant(q.executor.QueryRowContext(ctx, `SELECT `+grantColumns()+` FROM culture_grants WHERE id=?`, id))
}

func (q *queries) UpdateGrant(ctx context.Context, grant domain.CultureGrant, expected int64) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE culture_grants SET state=?,consumed=?,version=?,updated_at=? WHERE id=? AND version=?`, grant.State, grant.Consumed, grant.Version, formatTime(grant.UpdatedAt), grant.ID, expected)
	return affected("update grant", result, err)
}

func (q *queries) ConsumeGrant(ctx context.Context, id, expected int64, quantity int, at time.Time) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE culture_grants SET consumed=consumed+?,version=version+1,updated_at=? WHERE id=? AND version=? AND state='active' AND consumed+?<=quota`, quantity, formatTime(at), id, expected, quantity)
	return affected("consume grant quota", result, err)
}

func (q *queries) DueGrantIDs(ctx context.Context, at time.Time, limit int) ([]int64, error) {
	rows, err := q.executor.QueryContext(ctx, `SELECT id FROM culture_grants WHERE state='active' AND valid_until<=? ORDER BY valid_until,id LIMIT ?`, formatTime(at), limit)
	if err != nil {
		return nil, mapError("list due grants", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (q *queries) CreateBatch(ctx context.Context, batch domain.ProductBatch) (domain.ProductBatch, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO product_batches(trace_code,producer_id,grant_id,category,title,produced_at,expires_at,submitted_quantity,accepted_quantity,available_quantity,isolated_quantity,state,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, batch.TraceCode, batch.ProducerID, batch.GrantID, batch.Category, batch.Title, formatTime(batch.ProducedAt), formatTime(batch.ExpiresAt), batch.SubmittedQuantity, batch.AcceptedQuantity, batch.AvailableQuantity, batch.IsolatedQuantity, batch.State, batch.Version, formatTime(batch.CreatedAt), formatTime(batch.UpdatedAt))
	if err != nil {
		return domain.ProductBatch{}, mapError("create batch", err)
	}
	batch.ID, err = result.LastInsertId()
	return batch, err
}

func batchColumns() string {
	return `id,trace_code,producer_id,grant_id,category,title,produced_at,expires_at,submitted_quantity,accepted_quantity,available_quantity,isolated_quantity,state,version,created_at,updated_at`
}

func scanBatch(scanner interface{ Scan(...any) error }) (domain.ProductBatch, error) {
	var value domain.ProductBatch
	var grant sql.NullInt64
	var produced, expires, created, updated string
	err := scanner.Scan(&value.ID, &value.TraceCode, &value.ProducerID, &grant, &value.Category, &value.Title, &produced, &expires, &value.SubmittedQuantity, &value.AcceptedQuantity, &value.AvailableQuantity, &value.IsolatedQuantity, &value.State, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ProductBatch{}, apperror.NotFound("batch not found")
	}
	if err != nil {
		return domain.ProductBatch{}, mapError("read batch", err)
	}
	if grant.Valid {
		value.GrantID = &grant.Int64
	}
	value.ProducedAt, err = parseTime(produced)
	if err == nil {
		value.ExpiresAt, err = parseTime(expires)
	}
	if err == nil {
		value.CreatedAt, err = parseTime(created)
	}
	if err == nil {
		value.UpdatedAt, err = parseTime(updated)
	}
	return value, err
}

func (q *queries) BatchByID(ctx context.Context, id int64) (domain.ProductBatch, error) {
	return scanBatch(q.executor.QueryRowContext(ctx, `SELECT `+batchColumns()+` FROM product_batches WHERE id=?`, id))
}

func (q *queries) UpdateBatch(ctx context.Context, batch domain.ProductBatch, expected int64) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE product_batches SET accepted_quantity=?,available_quantity=?,isolated_quantity=?,state=?,version=?,updated_at=? WHERE id=? AND version=?`, batch.AcceptedQuantity, batch.AvailableQuantity, batch.IsolatedQuantity, batch.State, batch.Version, formatTime(batch.UpdatedAt), batch.ID, expected)
	return affected("update batch", result, err)
}

func (q *queries) ListBatches(ctx context.Context, state domain.BatchState, category string, page repository.Page) ([]domain.ProductBatch, int, error) {
	page = page.Normalize()
	clauses, args := []string{}, []any{}
	if state != "" {
		clauses, args = append(clauses, "state=?"), append(args, state)
	}
	if category != "" {
		clauses, args = append(clauses, "category=?"), append(args, category)
	}
	where := ""
	if len(clauses) > 0 {
		where = " WHERE " + strings.Join(clauses, " AND ")
	}
	var total int
	if err := q.executor.QueryRowContext(ctx, `SELECT COUNT(*) FROM product_batches`+where, args...).Scan(&total); err != nil {
		return nil, 0, mapError("count batches", err)
	}
	args = append(args, page.Limit, page.Offset)
	rows, err := q.executor.QueryContext(ctx, `SELECT `+batchColumns()+` FROM product_batches`+where+` ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, mapError("list batches", err)
	}
	defer rows.Close()
	values := []domain.ProductBatch{}
	for rows.Next() {
		value, scanErr := scanBatch(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		values = append(values, value)
	}
	return values, total, rows.Err()
}

func (q *queries) AppendBatchEvent(ctx context.Context, batchID int64, eventType, fromParty, toParty string, quantity int, actorID int64, requestID, details string, at time.Time) error {
	_, err := q.executor.ExecContext(ctx, `INSERT INTO batch_events(batch_id,event_type,from_party,to_party,quantity,actor_user_id,request_id,details,occurred_at) VALUES(?,?,?,?,?,?,?,?,?)`, batchID, eventType, fromParty, toParty, quantity, actorID, requestID, details, formatTime(at))
	return mapError("append batch event", err)
}

func affected(action string, result sql.Result, err error) error {
	if err != nil {
		return mapError(action, err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return mapError(action, err)
	}
	if count != 1 {
		return apperror.Conflict(fmt.Sprintf("%s lost a concurrent update", action))
	}
	return nil
}
