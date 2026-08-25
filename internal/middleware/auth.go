package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
)

type principalKey struct{}
type Authenticator interface {
	Authenticate(context.Context, string) (service.Principal, error)
}
type ErrorWriter func(http.ResponseWriter, *http.Request, error)

func Principal(ctx context.Context) (service.Principal, bool) {
	value, ok := ctx.Value(principalKey{}).(service.Principal)
	return value, ok
}

func RequireAuth(auth Authenticator, writeError ErrorWriter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			writeError(w, r, apperror.Unauthenticated("bearer token is required"))
			return
		}
		principal, err := auth.Authenticate(r.Context(), parts[1])
		if err != nil {
			writeError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, principal)))
	})
}
