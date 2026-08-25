package service

import (
	"context"
	"fmt"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

type AdmissionService struct{ deps Dependencies }

func NewAdmission(deps Dependencies) (*AdmissionService, error) {
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	return &AdmissionService{deps: deps}, nil
}

func (s *AdmissionService) Submit(ctx context.Context, meta RequestMeta, name string, kind domain.ProducerKind, qualification string) (domain.Producer, error) {
	if err := meta.Require(domain.RoleProducer, domain.RoleInheritor, domain.RoleDesigner); err != nil {
		return domain.Producer{}, err
	}
	producer, err := domain.NewProducer(meta.Principal.User.ID, name, kind, qualification, s.deps.Clock.Now())
	if err != nil {
		return domain.Producer{}, err
	}
	err = s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		created, err := tx.CreateProducer(ctx, producer)
		if err != nil {
			return err
		}
		producer = created
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "producer", fmt.Sprint(producer.ID), "submit_admission", "{}", s.deps.Clock.Now()))
	})
	return producer, err
}

func (s *AdmissionService) Review(ctx context.Context, meta RequestMeta, producerID, expectedVersion int64, approved bool) (domain.Producer, error) {
	if err := meta.Require(domain.RoleInspector); err != nil {
		return domain.Producer{}, err
	}
	if err := checkContext(ctx); err != nil {
		return domain.Producer{}, err
	}
	var reviewed domain.Producer
	now := s.deps.Clock.Now()
	err := s.deps.Store.Transact(ctx, func(tx repository.Tx) error {
		current, err := tx.ProducerByID(ctx, producerID)
		if err != nil {
			return err
		}
		if current.Version != expectedVersion {
			return apperror.Conflict("producer version changed")
		}
		reviewed, err = current.Review(approved, meta.Principal.User.ID, now)
		if err != nil {
			return err
		}
		if err := tx.UpdateProducer(ctx, reviewed, expectedVersion); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.Success(meta.Principal.User.ID, meta.RequestID, "producer", fmt.Sprint(producerID), "review_admission", fmt.Sprintf(`{"approved":%t}`, approved), now))
	})
	return reviewed, err
}

func (s *AdmissionService) List(ctx context.Context, meta RequestMeta, state domain.ProducerState, page repository.Page) ([]domain.Producer, int, error) {
	if err := meta.Require(domain.RoleInspector, domain.RoleSettlement); err != nil {
		return nil, 0, err
	}
	var values []domain.Producer
	var total int
	err := s.deps.Store.View(ctx, func(tx repository.Tx) error {
		var err error
		values, total, err = tx.ListProducers(ctx, state, page)
		return err
	})
	return values, total, err
}
