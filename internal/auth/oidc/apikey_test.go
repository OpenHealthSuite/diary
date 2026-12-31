package oidc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/config"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_Oidc_ApiKeyAuthMiddleware(t *testing.T) {
	redisUrl := requireRedisUrl(t)
	provider := newFakeProvider(t)

	strg, err := sqlite.SetupSqlite(&config.ServerConfiguration{SqliteFile: ":memory:"})
	require.NoError(t, err)

	cfg := newOidcTestConfig(provider, redisUrl)
	cfg.ApiKeyEncryptionKey = "test-enc-key"
	cfg.AlphaTesterUserIds = []string{"api-key-user"}

	keySvc, err := apikeys.NewApiKeysService(cfg, strg)
	require.NoError(t, err)
	created, err := keySvc.CreateApiKey(context.Background(), "api-key-user", "script key")
	require.NoError(t, err)

	authr, err := New(cfg, strg)
	require.NoError(t, err)

	mux := http.NewServeMux()
	authr.RegisterRoutes(mux)
	mux.HandleFunc("/logs", func(w http.ResponseWriter, r *http.Request) {
		uid, err := GetUserId(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Write([]byte("logs-for:" + *uid))
	})
	handler := authr.SessionMiddleware()(authr.Middleware()(mux))

	server := httptest.NewServer(handler)
	defer server.Close()

	noRedirect := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	t.Run("a valid api key authenticates without a session", func(t *testing.T) {
		req, err := http.NewRequest("GET", server.URL+"/logs", nil)
		require.NoError(t, err)
		req.Header.Set(apikeys.ApiKeyIdHeader, created.Id.String())
		req.Header.Set(apikeys.ApiKeySecretHeader, created.Secret)

		resp, err := noRedirect.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, "logs-for:api-key-user", string(body))
	})

	t.Run("an invalid api key falls through to the login redirect", func(t *testing.T) {
		req, err := http.NewRequest("GET", server.URL+"/logs", nil)
		require.NoError(t, err)
		req.Header.Set(apikeys.ApiKeyIdHeader, created.Id.String())
		req.Header.Set(apikeys.ApiKeySecretHeader, created.Secret+"wrong")

		resp, err := noRedirect.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Location"), "/auth/login")
	})
}
