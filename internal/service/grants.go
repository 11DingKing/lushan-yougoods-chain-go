package service

import (
	"context"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

type GrantService struct{ deps Dependencies }

func NewGrants(deps Dependencies) (*GrantService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	return &GrantService{deps: deps}, nil
}

type GrantInput struct {
	Reference             string
	ProducerID            int64
	Category, Territory   string
	ValidFrom, ValidUntil time.Time
	Quota                 int
}

func (s *GrantService) Create(ctx context.Context, meta RequestMeta, input GrantInput) (domain.CultureGrant, error) {
	if err := meta.Require(domain.RoleInheritor, domain.RoleDesigner); err != nil {
		return domain.CultureGrant{}, err
	}
	grant, err := domain.NewCultureGrant(input.Reference, meta.Principal.User.ID, input.ProducerID, input.Category, input.Territory, input.ValidFrom, input.ValidUntil, input.Quota, s.deps.Clock.Now())
	if err != nil {
		return domain.CultureGrant{}, err
	}
	err = s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		producer, err := tx.ProducerByID(ctx, input.ProducerID)
		if err != nil {
			return err
		}
		if err := producer.EnsureApproved(); err != nil {
			return err
		}
		grant, err = tx.CreateGrant(ctx, grant)
		if err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "grant", grant.Reference, "create_grant", "{}", s.deps.Clock.Now()))
	})
	return grant, err
}
func (s *GrantService) Activate(ctx context.Context, meta RequestMeta, id, expected int64) (domain.CultureGrant, error) {
	if err := meta.Require(domain.RoleInheritor, domain.RoleDesigner); err != nil {
		return domain.CultureGrant{}, err
	}
	var value domain.CultureGrant
	now := s.deps.Clock.Now()
	err := s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		current, err := tx.GrantByID(ctx, id)
		if err != nil {
			return err
		}
		if current.RightsHolderUserID != meta.Principal.User.ID {
			return apperror.Forbidden("grant is owned by another rights holder")
		}
		if current.Version != expected {
			return apperror.Conflict("grant version changed")
		}
		value, err = current.Activate(now)
		if err != nil {
			return err
		}
		if err := tx.UpdateGrant(ctx, value, expected); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "grant", value.Reference, "activate_grant", "{}", now))
	})
	return value, err
}
