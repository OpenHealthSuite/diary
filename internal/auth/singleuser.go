package auth

import (
	"context"
	"net/http"
)

type singleUserAuthenticator struct {
	userId string
}

func NewSingleUserAuthenticator(userId string) Authenticator {
	return &singleUserAuthenticator{userId: userId}
}

func (a *singleUserAuthenticator) SessionMiddleware() func(http.Handler) http.Handler {
	return nil
}

func (a *singleUserAuthenticator) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIdKey, a.userId)))
		})
	}
}

func (a *singleUserAuthenticator) RegisterRoutes(mux *http.ServeMux) {}

func (a *singleUserAuthenticator) LogoutEndpoint() string {
	return ""
}
