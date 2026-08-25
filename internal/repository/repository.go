package repository

import (
	"context"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
)

type Page struct {
	Limit  int
	Offset int
}

func (p Page) Normalize() Page {
	if p.Limit <= 0 {
		p.Limit = 20
	}
	if p.Limit > 100 {
		p.Limit = 100
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}

type IdempotencyRecord struct {
	ActorUserID  int64
	Operation    string
	Key          string
	RequestHash  string
	ResultRef    string
	ResponseJSON string
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

type Tx interface {
	CreateUser(context.Context, domain.User) (domain.User, error)
	UserByEmail(context.Context, string) (domain.User, error)
	UserByID(context.Context, int64) (domain.User, error)
	CreateSession(context.Context, domain.Session) (domain.Session, error)
	SessionByHash(context.Context, string) (domain.Session, domain.User, error)
	TouchSession(context.Context, int64, time.Time) error
	RevokeSession(context.Context, string, time.Time) error
	DeleteExpiredSessions(context.Context, time.Time) (int64, error)

	CreateProducer(context.Context, domain.Producer) (domain.Producer, error)
	ProducerByID(context.Context, int64) (domain.Producer, error)
	UpdateProducer(context.Context, domain.Producer, int64) error
	ListProducers(context.Context, domain.ProducerState, Page) ([]domain.Producer, int, error)

	CreateGrant(context.Context, domain.CultureGrant) (domain.CultureGrant, error)
	GrantByID(context.Context, int64) (domain.CultureGrant, error)
	UpdateGrant(context.Context, domain.CultureGrant, int64) error
	ConsumeGrant(context.Context, int64, int64, int, time.Time) error
	DueGrantIDs(context.Context, time.Time, int) ([]int64, error)

	CreateBatch(context.Context, domain.ProductBatch) (domain.ProductBatch, error)
	BatchByID(context.Context, int64) (domain.ProductBatch, error)
	UpdateBatch(context.Context, domain.ProductBatch, int64) error
	ListBatches(context.Context, domain.BatchState, string, Page) ([]domain.ProductBatch, int, error)
	AppendBatchEvent(context.Context, int64, string, string, string, int, int64, string, string, time.Time) error

	CreateTransfer(context.Context, domain.Transfer) (domain.Transfer, error)
	TransferByID(context.Context, int64) (domain.Transfer, error)
	UpdateTransfer(context.Context, domain.Transfer, int64) error
	CreateConsignment(context.Context, domain.Consignment) (domain.Consignment, error)
	ConsignmentByID(context.Context, int64) (domain.Consignment, error)
	UpdateConsignment(context.Context, domain.Consignment, int64) error
	ActiveConsignmentsByGrant(context.Context, int64) ([]domain.Consignment, error)

	CreateSale(context.Context, domain.Sale) (domain.Sale, error)
	UnsettledSales(context.Context, time.Time, time.Time) ([]domain.Sale, error)
	AssignSalesToSettlement(context.Context, []int64, int64) error
	CreateSettlement(context.Context, domain.Settlement) (domain.Settlement, error)
	UpdateSettlement(context.Context, domain.Settlement, int64) error

	CreateDispute(context.Context, domain.QualityDispute) (domain.QualityDispute, error)
	DisputeByID(context.Context, int64) (domain.QualityDispute, error)
	UpdateDispute(context.Context, domain.QualityDispute, int64) error
	CreateRecall(context.Context, domain.Recall) (domain.Recall, error)
	RecallByID(context.Context, int64) (domain.Recall, error)
	StoreParticipatesInRecall(context.Context, int64, int64) (bool, error)
	UpdateRecall(context.Context, domain.Recall, int64) error
	CreateReturn(context.Context, string, *int64, *int64, int64, int64, int, string, time.Time) error

	IdempotencyByKey(context.Context, int64, string, string) (IdempotencyRecord, error)
	CreateIdempotency(context.Context, IdempotencyRecord) error
	AppendAudit(context.Context, audit.Event) error
	CreateJob(context.Context, domain.Job) (domain.Job, error)
}

type Store interface {
	Transact(context.Context, func(Tx) error) error
	View(context.Context, func(Tx) error) error
	Ping(context.Context) error
	ClaimDueJob(context.Context, time.Time) (domain.Job, error)
	CompleteJob(context.Context, int64, time.Time) error
	RetryJob(context.Context, int64, string, time.Time, bool) error
	RecoverJobs(context.Context, time.Time) (int64, error)
	Close() error
}
