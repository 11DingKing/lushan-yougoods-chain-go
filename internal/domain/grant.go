package domain

import (
	"strings"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
)

type GrantState string

const (
	GrantDraft   GrantState = "draft"
	GrantActive  GrantState = "active"
	GrantExpired GrantState = "expired"
	GrantRevoked GrantState = "revoked"
)

type CultureGrant struct {
	ID                 int64      `json:"id"`
	Reference          string     `json:"reference"`
	RightsHolderUserID int64      `json:"rights_holder_user_id"`
	GranteeProducerID  int64      `json:"grantee_producer_id"`
	Category           string     `json:"category"`
	Territory          string     `json:"territory"`
	ValidFrom          time.Time  `json:"valid_from"`
	ValidUntil         time.Time  `json:"valid_until"`
	Quota              int        `json:"quota"`
	Consumed           int        `json:"consumed"`
	State              GrantState `json:"state"`
	Version            int64      `json:"version"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func NewCultureGrant(reference string, holderID, producerID int64, category, territory string, from, until time.Time, quota int, at time.Time) (CultureGrant, error) {
	reference = strings.TrimSpace(reference)
	category = strings.TrimSpace(category)
	territory = strings.TrimSpace(territory)
	if reference == "" || holderID <= 0 || producerID <= 0 || category == "" || territory == "" {
		return CultureGrant{}, apperror.Validation("grant identity and scope are required")
	}
	if !until.After(from) || quota <= 0 {
		return CultureGrant{}, apperror.Validation("grant window and quota are invalid")
	}
	return CultureGrant{Reference: reference, RightsHolderUserID: holderID, GranteeProducerID: producerID, Category: category, Territory: territory, ValidFrom: from.UTC(), ValidUntil: until.UTC(), Quota: quota, State: GrantDraft, Version: 1, CreatedAt: at.UTC(), UpdatedAt: at.UTC()}, nil
}

func (g CultureGrant) Activate(at time.Time) (CultureGrant, error) {
	if g.State != GrantDraft {
		return CultureGrant{}, apperror.Conflict("only draft grants can be activated")
	}
	if !at.Before(g.ValidUntil) {
		return CultureGrant{}, apperror.Expired("grant validity has ended")
	}
	g.State = GrantActive
	g.Version++
	g.UpdatedAt = at.UTC()
	return g, nil
}

func (g CultureGrant) Authorize(producerID int64, category, territory string, quantity int, at time.Time) error {
	if g.State != GrantActive {
		return apperror.Conflict("grant is not active")
	}
	if at.Before(g.ValidFrom) || !at.Before(g.ValidUntil) {
		return apperror.Expired("grant is outside its validity window")
	}
	if g.GranteeProducerID != producerID || g.Category != category || !strings.EqualFold(g.Territory, territory) {
		return apperror.Forbidden("grant does not cover this producer, category and territory")
	}
	if quantity <= 0 || g.Consumed+quantity > g.Quota {
		return apperror.Conflict("grant quota is insufficient")
	}
	return nil
}

func (g CultureGrant) Expire(at time.Time) (CultureGrant, error) {
	if g.State == GrantExpired {
		return g, nil
	}
	if g.State != GrantActive || at.Before(g.ValidUntil) {
		return CultureGrant{}, apperror.Conflict("grant is not eligible for expiry")
	}
	g.State = GrantExpired
	g.Version++
	g.UpdatedAt = at.UTC()
	return g, nil
}

func (g CultureGrant) ExpiryEligibleAt(at time.Time) bool {
	return g.State == GrantActive && !at.Before(g.ValidUntil)
}
