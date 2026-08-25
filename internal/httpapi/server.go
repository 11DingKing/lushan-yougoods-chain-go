package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/middleware"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
)

type Services struct {
	Auth        *service.AuthService
	Admission   *service.AdmissionService
	Grants      *service.GrantService
	Batches     *service.BatchService
	Custody     *service.CustodyService
	Sales       *service.SaleService
	Quality     *service.QualityService
	Settlements *service.SettlementService
}
type Server struct {
	services Services
	store    repository.Store
	logger   *slog.Logger
}

func New(services Services, store repository.Store, logger *slog.Logger) http.Handler {
	s := &Server{services: services, store: store, logger: logger}
	public := http.NewServeMux()
	public.HandleFunc("GET /health/live", s.live)
	public.HandleFunc("GET /health/ready", s.ready)
	public.HandleFunc("POST /v1/login", s.login)
	private := http.NewServeMux()
	private.HandleFunc("POST /v1/logout", s.logout)
	private.HandleFunc("POST /v1/producers", s.submitProducer)
	private.HandleFunc("GET /v1/producers", s.listProducers)
	private.HandleFunc("POST /v1/producers/{id}/review", s.reviewProducer)
	private.HandleFunc("POST /v1/grants", s.createGrant)
	private.HandleFunc("POST /v1/grants/{id}/activate", s.activateGrant)
	private.HandleFunc("POST /v1/batches", s.submitBatch)
	private.HandleFunc("GET /v1/batches", s.listBatches)
	private.HandleFunc("POST /v1/batches/{id}/accept", s.acceptBatch)
	private.HandleFunc("POST /v1/batches/bulk-accept", s.bulkAcceptBatches)
	private.HandleFunc("POST /v1/transfers", s.prepareTransfer)
	private.HandleFunc("POST /v1/transfers/{id}/dispatch", s.dispatchTransfer)
	private.HandleFunc("POST /v1/transfers/{id}/receive", s.receiveTransfer)
	private.HandleFunc("POST /v1/sales/redeem", s.redeemSale)
	private.HandleFunc("POST /v1/disputes", s.openDispute)
	private.HandleFunc("POST /v1/disputes/{id}/recall", s.resolveRecall)
	private.HandleFunc("POST /v1/recalls/{id}/returns", s.receiveReturn)
	private.HandleFunc("POST /v1/settlements/close", s.closeSettlement)
	public.Handle("/v1/", middleware.RequireAuth(services.Auth, WriteError, private))
	return middleware.RequestIDs(middleware.Recover(logger, middleware.Log(logger, public)))
}

func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, map[string]string{"status": "alive"})
}
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), sensibleReadyTimeout)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]string{"status": "ready"})
}

const sensibleReadyTimeout = 2_000_000_000

func meta(r *http.Request) service.RequestMeta {
	principal, _ := middleware.Principal(r.Context())
	return service.RequestMeta{Principal: principal, RequestID: middleware.RequestID(r.Context())}
}
func pathID(r *http.Request) (int64, error) {
	value, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || value <= 0 {
		return 0, apperror.Validation("path ID must be a positive integer")
	}
	return value, nil
}
func page(r *http.Request) repository.Page {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	return repository.Page{Limit: limit, Offset: offset}.Normalize()
}
func bearer(r *http.Request) string {
	parts := strings.SplitN(r.Header.Get("Authorization"), " ", 2)
	if len(parts) == 2 {
		return parts[1]
	}
	return ""
}
