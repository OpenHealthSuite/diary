package apikeys

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func requestWithHeaders(id, secret string) *http.Request {
	r := httptest.NewRequest("GET", "/api/foodlogs", nil)
	if id != "" {
		r.Header.Set(ApiKeyIdHeader, id)
	}
	if secret != "" {
		r.Header.Set(ApiKeySecretHeader, secret)
	}
	return r
}

func checkWith(t *testing.T, authr *ApiKeyAuthenticator, id, secret string) (*string, bool) {
	t.Helper()
	return authr.CheckForKeyId(httptest.NewRecorder(), requestWithHeaders(id, secret))
}

func Test_ApiKeyAuth_AcceptsKeyCreatedThroughService(t *testing.T) {
	cfg := alphaCfg()
	strg := newMemoryStorage(t)
	svc, err := NewApiKeysService(cfg, strg)
	require.NoError(t, err)
	authr := NewApiKeyAuth(cfg, strg)

	created, err := svc.CreateApiKey(context.Background(), "alpha-one", "my key")
	require.NoError(t, err)

	userId, ok := checkWith(t, authr, created.Id.String(), created.Secret)
	require.True(t, ok)
	assert.Equal(t, "alpha-one", *userId)
}

func Test_ApiKeyAuth_RejectsBadRequests(t *testing.T) {
	cfg := alphaCfg()
	strg := newMemoryStorage(t)
	svc, err := NewApiKeysService(cfg, strg)
	require.NoError(t, err)
	authr := NewApiKeyAuth(cfg, strg)

	created, err := svc.CreateApiKey(context.Background(), "alpha-one", "my key")
	require.NoError(t, err)

	cases := []struct {
		name   string
		id     string
		secret string
	}{
		{"missing both headers", "", ""},
		{"missing id header", "", created.Secret},
		{"missing secret header", created.Id.String(), ""},
		{"malformed id", "not-a-uuid", created.Secret},
		{"unknown id", uuid.New().String(), created.Secret},
		{"wrong secret", created.Id.String(), created.Secret + "x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			userId, ok := checkWith(t, authr, c.id, c.secret)
			assert.False(t, ok)
			assert.Nil(t, userId)
		})
	}
}

func Test_ApiKeyAuth_DisabledWhenNoEncryptionKey(t *testing.T) {
	cfg := alphaCfg()
	strg := newMemoryStorage(t)
	svc, err := NewApiKeysService(cfg, strg)
	require.NoError(t, err)
	authr := NewApiKeyAuth(&config.ServerConfiguration{}, strg)

	created, err := svc.CreateApiKey(context.Background(), "alpha-one", "my key")
	require.NoError(t, err)

	assert.False(t, authr.Enabled())
	userId, ok := checkWith(t, authr, created.Id.String(), created.Secret)
	assert.False(t, ok)
	assert.Nil(t, userId)
}
