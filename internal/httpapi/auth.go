package httpapi

import (
	"net/http"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/middleware"
)

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &input); err != nil {
		WriteError(w, r, err)
		return
	}
	result, err := s.services.Auth.Login(r.Context(), input.Email, input.Password, middlewareRequestID(r))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, result)
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	requestMeta := meta(r)
	requestMeta.Principal.TokenHash = serviceTokenHash(bearer(r))
	if err := s.services.Auth.Logout(r.Context(), requestMeta); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func middlewareRequestID(r *http.Request) string { return middleware.RequestID(r.Context()) }
func serviceTokenHash(token string) string       { return hashForHTTP(token) }
