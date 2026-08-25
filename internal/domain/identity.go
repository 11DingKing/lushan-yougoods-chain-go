package domain

import (
	"context"
	"strings"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

func SessionContextError(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

type Role string

const (
	RoleProducer   Role = "producer"
	RoleInheritor  Role = "inheritor"
	RoleDesigner   Role = "designer"
	RoleStore      Role = "store"
	RoleInspector  Role = "inspector"
	RoleSettlement Role = "settlement"
)

func ParseRole(raw string) (Role, error) {
	role := Role(strings.ToLower(strings.TrimSpace(raw)))
	switch role {
	case RoleProducer, RoleInheritor, RoleDesigner, RoleStore, RoleInspector, RoleSettlement:
		return role, nil
	default:
		return "", apperror.Validation("unsupported role")
	}
}

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	Role         Role      `json:"role"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (u User) Can(allowed ...Role) bool {
	if !u.Active {
		return false
	}
	for _, role := range allowed {
		if u.Role == role {
			return true
		}
	}
	return false
}

type Session struct {
	ID         int64      `json:"id"`
	UserID     int64      `json:"user_id"`
	TokenHash  string     `json:"-"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	LastSeenAt time.Time  `json:"last_seen_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (s Session) Usable(at time.Time) error {
	if s.RevokedAt != nil {
		return apperror.Unauthenticated("session has been revoked")
	}
	if !at.Before(s.ExpiresAt) {
		return apperror.Expired("session has expired")
	}
	return nil
}
