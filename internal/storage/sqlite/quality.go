package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
)

func (q *queries) CreateDispute(ctx context.Context, value domain.QualityDispute) (domain.QualityDispute, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO quality_disputes(reference,batch_id,consignment_id,opened_by,quantity,reason,state,resolution_note,version,created_at,resolved_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, value.Reference, value.BatchID, value.ConsignmentID, value.OpenedBy, value.Quantity, value.Reason, value.State, value.ResolutionNote, value.Version, formatTime(value.CreatedAt), nullTime(value.ResolvedAt))
	if err != nil {
		return domain.QualityDispute{}, mapError("create dispute", err)
	}
	value.ID, err = result.LastInsertId()
	return value, err
}

func scanDispute(scanner interface{ Scan(...any) error }) (domain.QualityDispute, error) {
	var value domain.QualityDispute
	var consignment sql.NullInt64
	var note, resolved sql.NullString
	var created string
	err := scanner.Scan(&value.ID, &value.Reference, &value.BatchID, &consignment, &value.OpenedBy, &value.Quantity, &value.Reason, &value.State, &note, &value.Version, &created, &resolved)
	if errors.Is(err, sql.ErrNoRows) {
		return value, apperror.NotFound("dispute not found")
	}
	if err != nil {
		return value, mapError("read dispute", err)
	}
	if consignment.Valid {
		value.ConsignmentID = &consignment.Int64
	}
	if note.Valid {
		value.ResolutionNote = &note.String
	}
	value.CreatedAt, err = parseTime(created)
	if resolved.Valid && err == nil {
		parsed, parseErr := parseTime(resolved.String)
		err = parseErr
		value.ResolvedAt = &parsed
	}
	return value, err
}

func (q *queries) DisputeByID(ctx context.Context, id int64) (domain.QualityDispute, error) {
	return scanDispute(q.executor.QueryRowContext(ctx, `SELECT id,reference,batch_id,consignment_id,opened_by,quantity,reason,state,resolution_note,version,created_at,resolved_at FROM quality_disputes WHERE id=?`, id))
}

func (q *queries) UpdateDispute(ctx context.Context, value domain.QualityDispute, expected int64) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE quality_disputes SET state=?,resolution_note=?,version=?,resolved_at=? WHERE id=? AND version=?`, value.State, value.ResolutionNote, value.Version, nullTime(value.ResolvedAt), value.ID, expected)
	return affected("update dispute", result, err)
}

func (q *queries) CreateRecall(ctx context.Context, value domain.Recall) (domain.Recall, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO recalls(reference,batch_id,dispute_id,initiated_by,target_quantity,recovered_quantity,state,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, value.Reference, value.BatchID, value.DisputeID, value.InitiatedBy, value.TargetQuantity, value.RecoveredQuantity, value.State, value.Version, formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return domain.Recall{}, mapError("create recall", err)
	}
	value.ID, err = result.LastInsertId()
	return value, err
}

func scanRecall(scanner interface{ Scan(...any) error }) (domain.Recall, error) {
	var value domain.Recall
	var dispute sql.NullInt64
	var created, updated string
	err := scanner.Scan(&value.ID, &value.Reference, &value.BatchID, &dispute, &value.InitiatedBy, &value.TargetQuantity, &value.RecoveredQuantity, &value.State, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return value, apperror.NotFound("recall not found")
	}
	if err != nil {
		return value, mapError("read recall", err)
	}
	if dispute.Valid {
		value.DisputeID = &dispute.Int64
	}
	value.CreatedAt, err = parseTime(created)
	if err == nil {
		value.UpdatedAt, err = parseTime(updated)
	}
	return value, err
}

func (q *queries) RecallByID(ctx context.Context, id int64) (domain.Recall, error) {
	return scanRecall(q.executor.QueryRowContext(ctx, `SELECT id,reference,batch_id,dispute_id,initiated_by,target_quantity,recovered_quantity,state,version,created_at,updated_at FROM recalls WHERE id=?`, id))
}

func (q *queries) StoreParticipatesInRecall(ctx context.Context, recallID, storeID int64) (bool, error) {
	var count int
	err := q.executor.QueryRowContext(ctx, `SELECT COUNT(*) FROM recalls r JOIN quality_disputes d ON d.id=r.dispute_id JOIN consignments c ON c.id=d.consignment_id WHERE r.id=? AND c.store_user_id=?`, recallID, storeID).Scan(&count)
	if err != nil {
		return false, mapError("verify recall store", err)
	}
	return count == 1, nil
}

func (q *queries) UpdateRecall(ctx context.Context, value domain.Recall, expected int64) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE recalls SET recovered_quantity=?,state=?,version=?,updated_at=? WHERE id=? AND version=?`, value.RecoveredQuantity, value.State, value.Version, formatTime(value.UpdatedAt), value.ID, expected)
	return affected("update recall", result, err)
}

func (q *queries) CreateReturn(ctx context.Context, reference string, recallID, disputeID *int64, batchID, storeID int64, quantity int, destination string, at time.Time) error {
	_, err := q.executor.ExecContext(ctx, `INSERT INTO returns(reference,recall_id,dispute_id,batch_id,store_user_id,quantity,destination,received_at,created_at) VALUES(?,?,?,?,?,?,?,?,?)`, reference, recallID, disputeID, batchID, storeID, quantity, destination, formatTime(at), formatTime(at))
	return mapError("create return", err)
}
