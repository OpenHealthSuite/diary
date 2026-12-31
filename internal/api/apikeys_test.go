package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/auth/shared"
	"github.com/openhealthsuite/diary/internal/config"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const apiKeyTestUser = "api-test-user"

func newApiKeyServiceFor(t *testing.T, alphaUsers ...string) apikeys.ApiKeysService {
	t.Helper()
	strg, err := sqlite.SetupSqlite(&config.ServerConfiguration{SqliteFile: ":memory:"})
	require.NoError(t, err)
	svc, err := apikeys.NewApiKeysService(&config.ServerConfiguration{
		ApiKeyEncryptionKey: "enc-key",
		AlphaTesterUserIds:  alphaUsers,
	}, strg)
	require.NoError(t, err)
	return svc
}

func newApiKeyHandler(t *testing.T, svc apikeys.ApiKeysService, userId string) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	generated.HandlerWithOptions(&ApiState{ApiKeys: svc}, generated.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: apiErrorHandler,
		Middlewares: []generated.MiddlewareFunc{func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, userId)))
			})
		}},
	})
	return mux
}

func doRequest(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, rdr))
	return rec
}

func Test_ApiKeys_Handlers_Crud(t *testing.T) {
	svc := newApiKeyServiceFor(t, apiKeyTestUser)
	h := newApiKeyHandler(t, svc, apiKeyTestUser)

	rec := doRequest(t, h, "POST", "/api/apikeys", `{"label":"phone"}`)
	require.Equal(t, http.StatusCreated, rec.Code)
	var created generated.CreatedApiKey
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	assert.NotEmpty(t, created.Id)
	assert.Equal(t, "phone", created.Label)
	assert.NotEmpty(t, created.Secret)

	rec = doRequest(t, h, "GET", "/api/apikeys", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var listed []generated.ApiKey
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &listed))
	require.Len(t, listed, 1)
	assert.Equal(t, created.Id, listed[0].Id)
	assert.Equal(t, "phone", listed[0].Label)
	assert.False(t, listed[0].CreatedAt.IsZero())
	assert.NotContains(t, rec.Body.String(), "secret")
	assert.NotContains(t, rec.Body.String(), "salt")

	rec = doRequest(t, h, "DELETE", "/api/apikeys/"+created.Id, "")
	assert.Equal(t, http.StatusNoContent, rec.Code)

	rec = doRequest(t, h, "GET", "/api/apikeys", "")
	require.Equal(t, http.StatusOK, rec.Code)
	listed = nil
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &listed))
	assert.Len(t, listed, 0)
}

func Test_ApiKeys_Handlers_Disabled(t *testing.T) {
	strg, err := sqlite.SetupSqlite(&config.ServerConfiguration{SqliteFile: ":memory:"})
	require.NoError(t, err)
	svc, err := apikeys.NewApiKeysService(&config.ServerConfiguration{
		UserId:              "solo",
		ApiKeyEncryptionKey: "enc-key",
		AlphaTesterUserIds:  []string{"solo"},
	}, strg)
	require.NoError(t, err)
	h := newApiKeyHandler(t, svc, "solo")

	rec := doRequest(t, h, "GET", "/api/apikeys", "")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	var e generated.Error
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	assert.Equal(t, int32(400), e.Code)

	rec = doRequest(t, h, "POST", "/api/apikeys", `{"label":"phone"}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = doRequest(t, h, "DELETE", "/api/apikeys/"+uuid.New().String(), "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func Test_ApiKeys_Handlers_CreateRejectsNonAlphaUsers(t *testing.T) {
	svc := newApiKeyServiceFor(t, "someone-else")
	h := newApiKeyHandler(t, svc, apiKeyTestUser)

	rec := doRequest(t, h, "POST", "/api/apikeys", `{"label":"phone"}`)
	require.Equal(t, http.StatusPaymentRequired, rec.Code)
	var e generated.Error
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	assert.Equal(t, int32(402), e.Code)
}

func Test_ApiKeys_Handlers_CreateValidatesLabelAndBody(t *testing.T) {
	svc := newApiKeyServiceFor(t, apiKeyTestUser)
	h := newApiKeyHandler(t, svc, apiKeyTestUser)

	for _, body := range []string{`{}`, `{"label":"   "}`, `not json`} {
		rec := doRequest(t, h, "POST", "/api/apikeys", body)
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body %q", body)
	}
}

func Test_ApiKeys_Handlers_DeleteOutcomes(t *testing.T) {
	svc := newApiKeyServiceFor(t, apiKeyTestUser)
	h := newApiKeyHandler(t, svc, apiKeyTestUser)

	rec := doRequest(t, h, "DELETE", "/api/apikeys/not-a-uuid", "")
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = doRequest(t, h, "DELETE", "/api/apikeys/"+uuid.New().String(), "")
	require.Equal(t, http.StatusNotFound, rec.Code)
	var e generated.Error
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
	assert.Equal(t, int32(404), e.Code)
}

func Test_ApiKeys_Handlers_CannotDeleteAnotherUsersKey(t *testing.T) {
	svc := newApiKeyServiceFor(t, "key-owner")
	created, err := svc.CreateApiKey(context.Background(), "key-owner", "theirs")
	require.NoError(t, err)

	h := newApiKeyHandler(t, svc, apiKeyTestUser)
	rec := doRequest(t, h, "DELETE", "/api/apikeys/"+created.Id.String(), "")
	require.Equal(t, http.StatusNotFound, rec.Code)

	rec = doRequest(t, h, "GET", "/api/apikeys", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var listed []generated.ApiKey
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &listed))
	assert.Len(t, listed, 0)
}

func Test_ApiKeys_Handlers_MissingUserIdentification(t *testing.T) {
	svc := newApiKeyServiceFor(t, apiKeyTestUser)
	mux := http.NewServeMux()
	generated.HandlerWithOptions(&ApiState{ApiKeys: svc}, generated.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: apiErrorHandler,
	})

	rec := doRequest(t, mux, "GET", "/api/apikeys", "")
	require.Equal(t, http.StatusInternalServerError, rec.Code)
}
