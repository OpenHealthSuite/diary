package shared

import "net/http"

type ContextKey string

const UserIdKey ContextKey = "userId"

type Authenticator interface {
	SessionMiddleware() func(http.Handler) http.Handler
	Middleware() func(http.Handler) http.Handler
	RegisterRoutes(mux *http.ServeMux)
	LogoutEndpoint() string
}
