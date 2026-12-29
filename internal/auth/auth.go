package auth

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/config"
)

type contextKey string

const userIdKey contextKey = "userId"

type Authenticator interface {
	SessionMiddleware() func(http.Handler) http.Handler
	Middleware() func(http.Handler) http.Handler
	RegisterRoutes(mux *http.ServeMux)
	LogoutEndpoint() string
}

func NewAuthenticator(cfg *config.ServerConfiguration) (Authenticator, error) {
	if cfg.UserId != "" {
		return NewSingleUserAuthenticator(cfg.UserId), nil
	}
	return NewOidcAuthenticator(cfg)
}

var (
	ErrNoUserIdentification = errors.New("missing user identification")
	ErrNoAuthConfigured     = errors.New("no authentication configured: set either OPENFOODDIARY_USERID or the OPENFOODDIARY_OAUTH2_* variables")
)

func GetUserId(r *http.Request) (*string, error) {
	userId, ok := r.Context().Value(userIdKey).(string)
	if !ok {
		return nil, ErrNoUserIdentification
	}
	return &userId, nil
}

func reject(w http.ResponseWriter, status int32, err error) {
	body, _ := json.Marshal(generated.Error{Code: status, Message: err.Error()})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(int(status))
	w.Write(body)
}
