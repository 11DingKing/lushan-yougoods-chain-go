package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
)

func (s *Server) submitProducer(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name             string              `json:"name"`
		Kind             domain.ProducerKind `json:"kind"`
		QualificationRef string              `json:"qualification_ref"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Admission.Submit(r.Context(), meta(r), input.Name, input.Kind, input.QualificationRef)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
func (s *Server) reviewProducer(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input struct {
		Version  int64 `json:"version"`
		Approved bool  `json:"approved"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Admission.Review(r.Context(), meta(r), id, input.Version, input.Approved)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, value)
}
func (s *Server) listProducers(w http.ResponseWriter, r *http.Request) {
	requested := page(r)
	values, total, err := s.services.Admission.List(r.Context(), meta(r), domain.ProducerState(r.URL.Query().Get("state")), requested)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writePage(w, values, total, requested.Limit, requested.Offset)
}

func (s *Server) createGrant(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Reference  string    `json:"reference"`
		ProducerID int64     `json:"producer_id"`
		Category   string    `json:"category"`
		Territory  string    `json:"territory"`
		ValidFrom  time.Time `json:"valid_from"`
		ValidUntil time.Time `json:"valid_until"`
		Quota      int       `json:"quota"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Grants.Create(r.Context(), meta(r), service.GrantInput{Reference: input.Reference, ProducerID: input.ProducerID, Category: input.Category, Territory: input.Territory, ValidFrom: input.ValidFrom, ValidUntil: input.ValidUntil, Quota: input.Quota})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
func (s *Server) activateGrant(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Grants.Activate(r.Context(), meta(r), id, input.Version)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, value)
}

func (s *Server) submitBatch(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TraceCode  string              `json:"trace_code"`
		ProducerID int64               `json:"producer_id"`
		GrantID    *int64              `json:"grant_id"`
		Category   domain.ProducerKind `json:"category"`
		Title      string              `json:"title"`
		ProducedAt time.Time           `json:"produced_at"`
		ExpiresAt  time.Time           `json:"expires_at"`
		Quantity   int                 `json:"quantity"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Batches.Submit(r.Context(), meta(r), service.BatchInput{TraceCode: input.TraceCode, ProducerID: input.ProducerID, GrantID: input.GrantID, Category: input.Category, Title: input.Title, ProducedAt: input.ProducedAt, ExpiresAt: input.ExpiresAt, Quantity: input.Quantity})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
func (s *Server) acceptBatch(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input struct {
		Version   int64  `json:"version"`
		Quantity  int    `json:"quantity"`
		Territory string `json:"territory"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Batches.Accept(r.Context(), meta(r), id, input.Version, input.Quantity, input.Territory)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, value)
}

func (s *Server) bulkAcceptBatches(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Items []service.AcceptItem `json:"items"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	values, err := s.services.Batches.BulkAccept(r.Context(), meta(r), input.Items)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, values)
}
func (s *Server) listBatches(w http.ResponseWriter, r *http.Request) {
	requested := page(r)
	values, total, err := s.services.Batches.List(r.Context(), meta(r), domain.BatchState(r.URL.Query().Get("state")), r.URL.Query().Get("category"), requested)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writePage(w, values, total, requested.Limit, requested.Offset)
}

func parseInt(raw string) int64 { value, _ := strconv.ParseInt(raw, 10, 64); return value }
