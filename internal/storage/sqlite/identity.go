package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
)

func (q *queries) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO users(email,display_name,password_hash,role,active,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, strings.ToLower(user.Email), user.DisplayName, user.PasswordHash, user.Role, boolInt(user.Active), formatTime(user.CreatedAt), formatTime(user.UpdatedAt))
	if err != nil {
		return domain.User{}, mapError("create user", err)
	}
	user.ID, err = result.LastInsertId()
	return user, err
}

func scanUser(scanner interface{ Scan(...any) error }) (domain.User, error) {
	var user domain.User
	var active int
	var created, updated string
	err := scanner.Scan(&user.ID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.Role, &active, &created, &updated)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.User{}, apperror.NotFound("user not found")
		}
		return domain.User{}, mapError("read user", err)
	}
	user.Active = active == 1
	user.CreatedAt, err = parseTime(created)
	if err == nil {
		user.UpdatedAt, err = parseTime(updated)
	}
	return user, err
}

func (q *queries) UserByEmail(ctx context.Context, email string) (domain.User, error) {
	return scanUser(q.executor.QueryRowContext(ctx, `SELECT id,email,display_name,password_hash,role,active,created_at,updated_at FROM users WHERE email=?`, strings.ToLower(strings.TrimSpace(email))))
}

func (q *queries) UserByID(ctx context.Context, id int64) (domain.User, error) {
	return scanUser(q.executor.QueryRowContext(ctx, `SELECT id,email,display_name,password_hash,role,active,created_at,updated_at FROM users WHERE id=?`, id))
}

func (q *queries) CreateSession(ctx context.Context, session domain.Session) (domain.Session, error) {
	result, err := q.executor.ExecContext(ctx, `INSERT INTO sessions(user_id,token_hash,expires_at,revoked_at,last_seen_at,created_at) VALUES(?,?,?,?,?,?)`, session.UserID, session.TokenHash, formatTime(session.ExpiresAt), nil, formatTime(session.LastSeenAt), formatTime(session.CreatedAt))
	if err != nil {
		return domain.Session{}, mapError("create session", err)
	}
	session.ID, err = result.LastInsertId()
	return session, err
}

func (q *queries) SessionByHash(ctx context.Context, hash string) (domain.Session, domain.User, error) {
	row := q.executor.QueryRowContext(ctx, `SELECT s.id,s.user_id,s.token_hash,s.expires_at,s.revoked_at,s.last_seen_at,s.created_at,u.id,u.email,u.display_name,u.password_hash,u.role,u.active,u.created_at,u.updated_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, hash)
	var session domain.Session
	var user domain.User
	var expires, lastSeen, sessionCreated, userCreated, userUpdated string
	var revoked sql.NullString
	var active int
	if err := row.Scan(&session.ID, &session.UserID, &session.TokenHash, &expires, &revoked, &lastSeen, &sessionCreated, &user.ID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.Role, &active, &userCreated, &userUpdated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Session{}, domain.User{}, apperror.Unauthenticated("session is invalid")
		}
		return domain.Session{}, domain.User{}, mapError("read session", err)
	}
	var err error
	session.ExpiresAt, err = parseTime(expires)
	if err == nil {
		session.LastSeenAt, err = parseTime(lastSeen)
	}
	if err == nil {
		session.CreatedAt, err = parseTime(sessionCreated)
	}
	if revoked.Valid && err == nil {
		value, parseErr := parseTime(revoked.String)
		err = parseErr
		session.RevokedAt = &value
	}
	if err == nil {
		user.CreatedAt, err = parseTime(userCreated)
	}
	if err == nil {
		user.UpdatedAt, err = parseTime(userUpdated)
	}
	user.Active = active == 1
	return session, user, err
}

func (q *queries) TouchSession(ctx context.Context, id int64, at time.Time) error {
	_, err := q.executor.ExecContext(ctx, `UPDATE sessions SET last_seen_at=? WHERE id=? AND revoked_at IS NULL`, formatTime(at), id)
	return mapError("touch session", err)
}

func (q *queries) RevokeSession(ctx context.Context, hash string, at time.Time) error {
	result, err := q.executor.ExecContext(ctx, `UPDATE sessions SET revoked_at=? WHERE token_hash=? AND revoked_at IS NULL`, formatTime(at), hash)
	if err != nil {
		return mapError("revoke session", err)
	}
	changed, _ := result.RowsAffected()
	if changed == 0 {
		return apperror.Unauthenticated("session is invalid or already revoked")
	}
	return nil
}

func (q *queries) DeleteExpiredSessions(ctx context.Context, at time.Time) (int64, error) {
	result, err := q.executor.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at<=? OR revoked_at IS NOT NULL`, formatTime(at))
	if err != nil {
		return 0, mapError("delete expired sessions", err)
	}
	return result.RowsAffected()
}
