package auth

import (
	"net/http"

	"github.com/openhealthsuite/diary/internal/auth/oidc"
	"github.com/openhealthsuite/diary/internal/auth/shared"
	"github.com/openhealthsuite/diary/internal/auth/singleuser"
	"github.com/openhealthsuite/diary/internal/config"
)

type Authenticator = shared.Authenticator

var ErrNoAuthConfigured = shared.ErrNoAuthConfigured
var ErrNoUserIdentification = shared.ErrNoUserIdentification

func NewAuthenticator(cfg *config.ServerConfiguration) (shared.Authenticator, error) {
	if cfg.UserId != "" {
		return singleuser.New(cfg.UserId), nil
	}
	return oidc.New(cfg)
}

func GetUserId(r *http.Request) (*string, error) {
	userId, ok := r.Context().Value(shared.UserIdKey).(string)
	if !ok {
		return nil, shared.ErrNoUserIdentification
	}
	return &userId, nil
}
