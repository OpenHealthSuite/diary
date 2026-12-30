package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/openhealthsuite/diary/internal/auth/shared"
	"github.com/openhealthsuite/diary/internal/auth/singleuser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_GetUserId_HappyPath(xt *testing.T) {
	testuserid := "some-user-id"
	r := httptest.NewRequest("GET", "/", nil)
	r = r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, testuserid))
	uid, err := GetUserId(r)
	require.NoError(xt, err)
	assert.Equal(xt, testuserid, *uid)
}

func Test_GetUserId_Missing(xt *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	uid, err := GetUserId(r)
	require.Error(xt, err)
	assert.Nil(xt, uid)
	assert.Equal(xt, shared.ErrNoUserIdentification, err)
}

func Test_GetUserId_NotString(xt *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r = r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, 123))
	uid, err := GetUserId(r)
	require.Error(xt, err)
	assert.Nil(xt, uid)
	assert.Equal(xt, shared.ErrNoUserIdentification, err)
}

// func Test_NewAuthenticator_PrefersSingleUser(xt *testing.T) {
// 	cfg := newTestConfig()
// 	cfg.UserId = "pinned-user"
// 	cfg.Oauth2Issuer = "http://dex.invalid"
// 	cfg.Oauth2ClientId = "client"
// 	cfg.SessionRedisUrl = "redis://localhost:6379"

// 	authr, err := NewAuthenticator(cfg)
// 	require.NoError(xt, err)
// 	assert.Equal(xt, "", authr.LogoutEndpoint())
// 	assert.Nil(xt, authr.SessionMiddleware())
// }

// func Test_NewAuthenticator_RequiresSomething(xt *testing.T) {
// 	authr, err := NewAuthenticator(newTestConfig())
// 	require.ErrorIs(xt, err, ErrNoAuthConfigured)
// 	assert.Nil(xt, authr)
// }

// func Test_NewAuthenticator_Oauth2NeedsRedis(xt *testing.T) {
// 	cfg := newTestConfig()
// 	cfg.Oauth2Issuer = "http://dex.invalid"
// 	cfg.Oauth2ClientId = "client"

// 	authr, err := NewAuthenticator(cfg)
// 	require.Error(xt, err)
// 	assert.Nil(xt, authr)
// }

// func Test_NewAuthenticator_Oauth2NeedsIssuerAndClientId(xt *testing.T) {
// 	cfg := newTestConfig()
// 	cfg.Oauth2ClientId = "client"
// 	cfg.SessionRedisUrl = "redis://localhost:6379"

// 	_, err := NewAuthenticator(cfg)
// 	require.ErrorIs(xt, err, ErrNoAuthConfigured)

// 	cfg = newTestConfig()
// 	cfg.Oauth2Issuer = "http://dex.invalid"
// 	cfg.SessionRedisUrl = "redis://localhost:6379"

// 	_, err = NewAuthenticator(cfg)
// 	require.ErrorIs(xt, err, ErrNoAuthConfigured)
// }

// func Test_NewAuthenticator_UnreachableIssuer(xt *testing.T) {
// 	cfg := newTestConfig()
// 	cfg.Oauth2Issuer = "http://127.0.0.1:1/dex"
// 	cfg.Oauth2ClientId = "client"
// 	cfg.SessionRedisUrl = "redis://localhost:6379"

// 	authr, err := NewAuthenticator(cfg)
// 	require.Error(xt, err)
// 	assert.Nil(xt, authr)
// }

func Test_SingleUserMiddleware_PinsUserId(xt *testing.T) {
	authr := singleuser.New("pinned-user")

	mux := http.NewServeMux()
	authr.RegisterRoutes(mux)
	mux.HandleFunc("/thing", func(w http.ResponseWriter, r *http.Request) {
		uid, err := GetUserId(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Write([]byte(*uid))
	})
	handler := authr.Middleware()(mux)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/thing", nil))

	assert.Equal(xt, 200, rec.Code)
	assert.Equal(xt, "pinned-user", rec.Body.String())
}

func Test_SingleUserMiddleware_IgnoresAnySuppliedIdentity(xt *testing.T) {
	authr := singleuser.New("pinned-user")

	mux := http.NewServeMux()
	authr.RegisterRoutes(mux)
	mux.HandleFunc("/thing", func(w http.ResponseWriter, r *http.Request) {
		uid, err := GetUserId(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Write([]byte(*uid))
	})
	handler := authr.Middleware()(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/thing", nil)
	req.Header.Set("x-openfooddiary-userid", "someone-else")
	handler.ServeHTTP(rec, req)

	assert.Equal(xt, 200, rec.Code)
	assert.Equal(xt, "pinned-user", rec.Body.String())
}
