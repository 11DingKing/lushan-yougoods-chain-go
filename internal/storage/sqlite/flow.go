package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
)

func (q *queries) CreateTransfer(ctx context.Context, value domain.Transfer) (domain.Transfer, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO transfers(reference,batch_id,from_party,store_user_id,quantity,state,version,dispatched_at,received_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, value.Reference, value.BatchID, value.FromParty, value.StoreUserID, value.Quantity, value.State, value.Version, nullTime(value.DispatchedAt), nullTime(value.ReceivedAt), formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return domain.Transfer{}, mapError("create transfer", err)
	}
	value.ID, err = result.LastInsertId()
	return value, err
}

func transferColumns() string {
	return `id,reference,batch_id,from_party,store_user_id,quantity,state,version,dispatched_at,received_at,created_at,updated_at`
}

func scanTransfer(scanner interface{ Scan(...any) error }) (domain.Transfer, error) {
	var value domain.Transfer
	var dispatched, received sql.NullString
	var created, updated string
	err := scanner.Scan(&value.ID, &value.Reference, &value.BatchID, &value.FromParty, &value.StoreUserID, &value.Quantity, &value.State, &value.Version, &dispatched, &received, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Transfer{}, apperror.NotFound("transfer not found")
	}
	if err != nil {
		return domain.Transfer{}, mapError("read transfer", err)
	}
	if dispatched.Valid {
		parsed, parseErr := parseTime(dispatched.String)
		if parseErr != nil {
			return value, parseErr
		}
		value.DispatchedAt = &parsed
	}
	if received.Valid {
		parsed, parseErr := parseTime(received.String)
		if parseErr != nil {
			return value, parseErr
		}
		value.ReceivedAt = &parsed
	}
	value.CreatedAt, err = parseTime(created)
	if err == nil {
		value.UpdatedAt, err = parseTime(updated)
	}
	return value, err
}

func (q *queries) TransferByID(ctx context.Context, id int64) (domain.Transfer, error) {
	return scanTransfer(q.executor.QueryRowContext(ctx, `SELECT `+transferColumns()+` FROM transfers WHERE id=?`, id))
}

func (q *queries) UpdateTransfer(ctx context.Context, value domain.Transfer, expected int64) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE transfers SET state=?,version=?,dispatched_at=?,received_at=?,updated_at=? WHERE id=? AND version=?`, value.State, value.Version, nullTime(value.DispatchedAt), nullTime(value.ReceivedAt), formatTime(value.UpdatedAt), value.ID, expected)
	return affected("update transfer", result, err)
}

func (q *queries) CreateConsignment(ctx context.Context, value domain.Consignment) (domain.Consignment, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO consignments(reference,transfer_id,batch_id,store_user_id,quantity,sold_quantity,isolated_quantity,unit_price_cents,state,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, value.Reference, value.TransferID, value.BatchID, value.StoreUserID, value.Quantity, value.SoldQuantity, value.IsolatedQuantity, value.UnitPriceCents, value.State, value.Version, formatTime(value.CreatedAt), formatTime(value.UpdatedAt))
	if err != nil {
		return domain.Consignment{}, mapError("create consignment", err)
	}
	value.ID, err = result.LastInsertId()
	return value, err
}

func consignmentColumns() string {
	return `id,reference,transfer_id,batch_id,store_user_id,quantity,sold_quantity,isolated_quantity,unit_price_cents,state,version,created_at,updated_at`
}

func scanConsignment(scanner interface{ Scan(...any) error }) (domain.Consignment, error) {
	var value domain.Consignment
	var created, updated string
	err := scanner.Scan(&value.ID, &value.Reference, &value.TransferID, &value.BatchID, &value.StoreUserID, &value.Quantity, &value.SoldQuantity, &value.IsolatedQuantity, &value.UnitPriceCents, &value.State, &value.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Consignment{}, apperror.NotFound("consignment not found")
	}
	if err != nil {
		return domain.Consignment{}, mapError("read consignment", err)
	}
	value.CreatedAt, err = parseTime(created)
	if err == nil {
		value.UpdatedAt, err = parseTime(updated)
	}
	return value, err
}

func (q *queries) ConsignmentByID(ctx context.Context, id int64) (domain.Consignment, error) {
	return scanConsignment(q.executor.QueryRowContext(ctx, `SELECT `+consignmentColumns()+` FROM consignments WHERE id=?`, id))
}

func (q *queries) UpdateConsignment(ctx context.Context, value domain.Consignment, expected int64) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE consignments SET sold_quantity=?,isolated_quantity=?,state=?,version=?,updated_at=? WHERE id=? AND version=?`, value.SoldQuantity, value.IsolatedQuantity, value.State, value.Version, formatTime(value.UpdatedAt), value.ID, expected)
	return affected("update consignment", result, err)
}

func (q *queries) ActiveConsignmentsByGrant(ctx context.Context, grantID int64) ([]domain.Consignment, error) {
	rows, err := q.executor.QueryContext(ctx, `SELECT c.id,c.reference,c.transfer_id,c.batch_id,c.store_user_id,c.quantity,c.sold_quantity,c.isolated_quantity,c.unit_price_cents,c.state,c.version,c.created_at,c.updated_at FROM consignments c JOIN product_batches b ON b.id=c.batch_id WHERE b.grant_id=? AND c.state IN ('draft','active') ORDER BY c.id`, grantID)
	if err != nil {
		return nil, mapError("list consignments by grant", err)
	}
	defer rows.Close()
	var values []domain.Consignment
	for rows.Next() {
		value, scanErr := scanConsignment(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (q *queries) CreateSale(ctx context.Context, value domain.Sale) (domain.Sale, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO sales(reference,consignment_id,batch_id,store_user_id,quantity,gross_cents,occurred_at,settlement_id,created_at) VALUES(?,?,?,?,?,?,?,?,?)`, value.Reference, value.ConsignmentID, value.BatchID, value.StoreUserID, value.Quantity, value.GrossCents, formatTime(value.OccurredAt), value.SettlementID, formatTime(value.CreatedAt))
	if err != nil {
		return domain.Sale{}, mapError("create sale", err)
	}
	value.ID, err = result.LastInsertId()
	return value, err
}

func (q *queries) UnsettledSales(ctx context.Context, from, until time.Time) ([]domain.Sale, error) {
	rows, err := q.executor.QueryContext(ctx, `SELECT id,reference,consignment_id,batch_id,store_user_id,quantity,gross_cents,occurred_at,settlement_id,created_at FROM sales WHERE settlement_id IS NULL AND occurred_at>=? AND occurred_at<? ORDER BY occurred_at,id`, formatTime(from), formatTime(until))
	if err != nil {
		return nil, mapError("list unsettled sales", err)
	}
	defer rows.Close()
	var values []domain.Sale
	for rows.Next() {
		var value domain.Sale
		var occurred, created string
		var settlement sql.NullInt64
		if err := rows.Scan(&value.ID, &value.Reference, &value.ConsignmentID, &value.BatchID, &value.StoreUserID, &value.Quantity, &value.GrossCents, &occurred, &settlement, &created); err != nil {
			return nil, err
		}
		if settlement.Valid {
			value.SettlementID = &settlement.Int64
		}
		value.OccurredAt, err = parseTime(occurred)
		if err != nil {
			return nil, err
		}
		value.CreatedAt, err = parseTime(created)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (q *queries) AssignSalesToSettlement(ctx context.Context, saleIDs []int64, settlementID int64) error {
	for _, saleID := range saleIDs {
		result, err := q.executor.ExecContext(ctx, `UPDATE sales SET settlement_id=? WHERE id=? AND settlement_id IS NULL`, settlementID, saleID)
		if err := affected("assign sale to settlement", result, err); err != nil {
			return err
		}
	}
	return nil
}

func (q *queries) CreateSettlement(ctx context.Context, value domain.Settlement) (domain.Settlement, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO settlements(reference,period_start,period_end,producer_cents,store_cents,rights_cents,gross_cents,state,version,posted_by,posted_at,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, value.Reference, formatTime(value.PeriodStart), formatTime(value.PeriodEnd), value.Split.ProducerCents, value.Split.StoreCents, value.Split.RightsCents, value.GrossCents, value.State, value.Version, value.PostedBy, nullTime(value.PostedAt), formatTime(value.CreatedAt))
	if err != nil {
		return domain.Settlement{}, mapError("create settlement", err)
	}
	value.ID, err = result.LastInsertId()
	return value, err
}

func (q *queries) UpdateSettlement(ctx context.Context, value domain.Settlement, expected int64) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE settlements SET state=?,version=?,posted_by=?,posted_at=? WHERE id=? AND version=?`, value.State, value.Version, value.PostedBy, nullTime(value.PostedAt), value.ID, expected)
	return affected("update settlement", result, err)
}
