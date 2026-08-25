package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/middleware"
)

type envelope struct {
	Data  any        `json:"data,omitempty"`
	Meta  any        `json:"meta,omitempty"`
	Error *errorBody `json:"error,omitempty"`
}
type errorBody struct {
	Code      apperror.Code `json:"code"`
	Message   string        `json:"message"`
	RequestID string        `json:"request_id"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeData(w http.ResponseWriter, status int, value any) {
	writeJSON(w, status, envelope{Data: value})
}
func writePage(w http.ResponseWriter, value any, total, limit, offset int) {
	writeJSON(w, http.StatusOK, envelope{Data: value, Meta: map[string]int{"total": total, "limit": limit, "offset": offset}})
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	code := apperror.CodeOf(err)
	status := http.StatusInternalServerError
	switch code {
	case apperror.CodeValidation:
		status = http.StatusBadRequest
	case apperror.CodeUnauthenticated, apperror.CodeExpired:
		status = http.StatusUnauthorized
	case apperror.CodeForbidden:
		status = http.StatusForbidden
	case apperror.CodeNotFound:
		status = http.StatusNotFound
	case apperror.CodeConflict:
		status = http.StatusConflict
	case apperror.CodeUnavailable:
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, envelope{Error: &errorBody{Code: code, Message: messageFor(code, err), RequestID: middleware.RequestID(r.Context())}})
}
func messageFor(code apperror.Code, err error) string {
	if code == apperror.CodeInternal {
		return "internal server error"
	}
	return apperror.MessageOf(err)
}

func decode(w http.ResponseWriter, r *http.Request, target any) error {
	reader := http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return apperror.Wrap(apperror.CodeValidation, "request body is invalid", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return apperror.Validation("request body must contain one JSON value")
	}
	return nil
}
