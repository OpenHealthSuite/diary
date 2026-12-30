package singleuser

import (
	"context"
	"net/http"

	"github.com/openhealthsuite/diary/internal/auth/shared"
)

type singleUserAuthenticator struct {
	userId string
}

func New(userId string) shared.Authenticator {
	return &singleUserAuthenticator{userId: userId}
}

func (a *singleUserAuthenticator) SessionMiddleware() func(http.Handler) http.Handler {
	return nil
}

func (a *singleUserAuthenticator) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, a.userId)))
		})
	}
}

func (a *singleUserAuthenticator) RegisterRoutes(mux *http.ServeMux) {}

func (a *singleUserAuthenticator) LogoutEndpoint() string {
	return ""
}
