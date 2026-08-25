package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/clock"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

type Principal struct {
	User      domain.User
	SessionID int64
	TokenHash string
}

type RequestMeta struct {
	Principal Principal
	RequestID string
}

func (m RequestMeta) Require(roles ...domain.Role) error {
	if m.Principal.User.ID <= 0 {
		return apperror.Unauthenticated("authentication is required")
	}
	if strings.TrimSpace(m.RequestID) == "" {
		return apperror.Validation("request ID is required")
	}
	if !m.Principal.User.Can(roles...) {
		return apperror.Forbidden("role is not permitted for this operation")
	}
	return nil
}

type Dependencies struct {
	Store repository.Store
	Clock clock.Clock
}

func (d Dependencies) Validate() error {
	if d.Store == nil || d.Clock == nil {
		return fmt.Errorf("service dependencies are incomplete")
	}
	return nil
}

func newReference(prefix string, at time.Time) (string, error) {
	var entropy [8]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", fmt.Errorf("generate reference: %w", err)
	}
	return fmt.Sprintf("%s-%s-%s", prefix, at.UTC().Format("20060102T150405"), hex.EncodeToString(entropy[:])), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func requestHash(value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("marshal request fingerprint: %w", err)
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func encodeResult(value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode operation result: %w", err)
	}
	return string(payload), nil
}

func decodeResult(payload string, value any) error {
	if err := json.Unmarshal([]byte(payload), value); err != nil {
		return apperror.Wrap(apperror.CodeUnavailable, "stored idempotent result is unreadable", err)
	}
	return nil
}

func checkContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("operation context ended: %w", err)
	}
	return nil
}
