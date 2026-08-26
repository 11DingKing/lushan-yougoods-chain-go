package httpapi

import (
	"net/http"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
)

func (s *Server) prepareTransfer(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BatchID      int64 `json:"batch_id"`
		BatchVersion int64 `json:"batch_version"`
		StoreUserID  int64 `json:"store_user_id"`
		Quantity     int   `json:"quantity"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Custody.Prepare(r.Context(), meta(r), input.BatchID, input.BatchVersion, input.StoreUserID, input.Quantity)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
func (s *Server) dispatchTransfer(w http.ResponseWriter, r *http.Request) {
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
	value, err := s.services.Custody.Dispatch(r.Context(), meta(r), id, input.Version)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, value)
}
func (s *Server) receiveTransfer(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input struct {
		Version        int64 `json:"version"`
		UnitPriceCents int64 `json:"unit_price_cents"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Custody.Receive(r.Context(), meta(r), id, input.Version, input.UnitPriceCents)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
func (s *Server) redeemSale(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ConsignmentID int64 `json:"consignment_id"`
		Version       int64 `json:"version"`
		Quantity      int   `json:"quantity"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Sales.Redeem(r.Context(), meta(r), service.RedeemInput{ConsignmentID: input.ConsignmentID, ExpectedVersion: input.Version, Quantity: input.Quantity, IdempotencyKey: r.Header.Get("Idempotency-Key")})
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
func (s *Server) openDispute(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BatchID            int64  `json:"batch_id"`
		ConsignmentID      int64  `json:"consignment_id"`
		ConsignmentVersion int64  `json:"consignment_version"`
		Quantity           int    `json:"quantity"`
		Reason             string `json:"reason"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Quality.OpenDispute(r.Context(), meta(r), input.BatchID, input.ConsignmentID, input.ConsignmentVersion, input.Quantity, input.Reason)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
func (s *Server) resolveRecall(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input struct {
		Version int64  `json:"version"`
		Note    string `json:"note"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Quality.ResolveRecall(r.Context(), meta(r), id, input.Version, input.Note)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}

func (s *Server) receiveReturn(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var input struct {
		Version     int64  `json:"version"`
		Quantity    int    `json:"quantity"`
		Destination string `json:"destination"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Quality.ReceiveReturn(r.Context(), meta(r), id, input.Version, input.Quantity, input.Destination)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
func (s *Server) closeSettlement(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PeriodStart time.Time `json:"period_start"`
		PeriodEnd   time.Time `json:"period_end"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	value, err := s.services.Settlements.ClosePeriod(r.Context(), meta(r), input.PeriodStart, input.PeriodEnd)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, value)
}
