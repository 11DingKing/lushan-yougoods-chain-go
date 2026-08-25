package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	deps       Dependencies
	sessionTTL time.Duration
}

func NewAuth(deps Dependencies, sessionTTL time.Duration) (*AuthService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	if sessionTTL <= 0 {
		return nil, apperror.Validation("session TTL must be positive")
	}
	return &AuthService{deps: deps, sessionTTL: sessionTTL}, nil
}

type RegisterUser struct {
	Email, DisplayName, Password string
	Role                         domain.Role
}

func (s *AuthService) Register(ctx context.Context, input RegisterUser) (domain.User, error) {
	if err := checkContext(ctx); err != nil {
		return domain.User{}, err
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	if !strings.Contains(input.Email, "@") || input.DisplayName == "" || len(input.Password) < 12 {
		return domain.User{}, apperror.Validation("valid email, display name and 12-character password are required")
	}
	if _, err := domain.ParseRole(string(input.Role)); err != nil {
		return domain.User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, err
	}
	now := s.deps.Clock.Now()
	user := domain.User{Email: input.Email, DisplayName: input.DisplayName, PasswordHash: string(hash), Role: input.Role, Active: true, CreatedAt: now, UpdatedAt: now}
	err = s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		created, createErr := tx.CreateUser(ctx, user)
		user = created
		return createErr
	})
	return user, err
}

type LoginResult struct {
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expires_at"`
	User      domain.User `json:"user"`
}

func (s *AuthService) Login(ctx context.Context, email, password, requestID string) (LoginResult, error) {
	if strings.TrimSpace(requestID) == "" {
		return LoginResult{}, apperror.Validation("request ID is required")
	}
	var user domain.User
	if err := s.deps.Store.View(ctx, func(tx repository.Tx) error { found, err := tx.UserByEmail(ctx, email); user = found; return err }); err != nil {
		return LoginResult{}, apperror.Unauthenticated("email or password is invalid")
	}
	if !user.Active || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return LoginResult{}, apperror.Unauthenticated("email or password is invalid")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return LoginResult{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.deps.Clock.Now()
	session := domain.Session{UserID: user.ID, TokenHash: hashToken(token), ExpiresAt: now.Add(s.sessionTTL), LastSeenAt: now, CreatedAt: now}
	err := s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		created, err := tx.CreateSession(ctx, session)
		if err != nil {
			return err
		}
		session = created
		return tx.AppendAudit(ctx, audit.Success(user.ID, requestID, "session", fmt.Sprint(session.ID), "login", "{}", now))
	})
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Token: token, ExpiresAt: session.ExpiresAt, User: user}, nil
}

func (s *AuthService) Authenticate(ctx context.Context, token string) (Principal, error) {
	if strings.TrimSpace(token) == "" {
		return Principal{}, apperror.Unauthenticated("bearer token is required")
	}
	now := s.deps.Clock.Now()
	var session domain.Session
	var user domain.User
	err := s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		found, owner, err := tx.SessionByHash(ctx, hashToken(token))
		if err != nil {
			return err
		}
		if err := found.Usable(now); err != nil {
			return err
		}
		if !owner.Active {
			return apperror.Unauthenticated("user is inactive")
		}
		if err := tx.TouchSession(ctx, found.ID, now); err != nil {
			return err
		}
		session, user = found, owner
		return nil
	})
	if err != nil {
		return Principal{}, err
	}
	return Principal{User: user, SessionID: session.ID, TokenHash: session.TokenHash}, nil
}

func (s *AuthService) Logout(ctx context.Context, meta RequestMeta) error {
	if err := meta.Require(domain.RoleProducer, domain.RoleInheritor, domain.RoleDesigner, domain.RoleStore, domain.RoleInspector, domain.RoleSettlement); err != nil {
		return err
	}
	now := s.deps.Clock.Now()
	return s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		if err := tx.RevokeSession(ctx, meta.Principal.TokenHash, now); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "session", "self", "logout", "{}", now))
	})
}

func (s *AuthService) PurgeExpired(ctx context.Context) (int64, error) {
	var count int64
	err := s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		value, err := tx.DeleteExpiredSessions(ctx, s.deps.Clock.Now())
		count = value
		return err
	})
	return count, err
}
