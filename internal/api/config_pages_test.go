package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/auth/shared"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/openhealthsuite/diary/internal/storage"
	"github.com/openhealthsuite/diary/internal/templates"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newConfigPageState(t *testing.T, cfg *config.ServerConfiguration) *ApiState {
	t.Helper()
	tmpl, err := templates.LoadTemplates()
	require.NoError(t, err)
	stg, err := storage.NewStorage(&config.ServerConfiguration{SqliteFile: filepath.Join(t.TempDir(), "diary.sqlite")})
	require.NoError(t, err)
	mtr, err := metrics.NewMetricsProvider(stg)
	require.NoError(t, err)
	svc, err := apikeys.NewApiKeysService(cfg, stg)
	require.NoError(t, err)
	return &ApiState{Config: cfg, Metrics: mtr, ApiKeys: svc, tmpl: tmpl}
}

func renderConfigPage(t *testing.T, st *ApiState) string {
	t.Helper()
	r := httptest.NewRequest("GET", "/config", nil)
	r = r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, "page-user"))
	w := httptest.NewRecorder()
	st.ViewConfig(w, r, generated.ViewConfigParams{})
	require.Equal(t, http.StatusOK, w.Code)
	return w.Body.String()
}

func Test_ViewConfig_RendersApiKeysBoxWhenEnabled(t *testing.T) {
	st := newConfigPageState(t, &config.ServerConfiguration{
		ApiKeyEncryptionKey: "enc-key",
		AlphaTesterUserIds:  []string{"page-user"},
	})
	html := renderConfigPage(t, st)
	assert.Contains(t, html, `id="apikeys-box"`)
	assert.Contains(t, html, `hx-post="/api/apikeys"`)
	assert.Contains(t, html, "No API keys yet.")
	assert.NotContains(t, html, "apikeys-secret")
}

func Test_ViewConfig_RendersExistingApiKeys(t *testing.T) {
	st := newConfigPageState(t, &config.ServerConfiguration{
		ApiKeyEncryptionKey: "enc-key",
		AlphaTesterUserIds:  []string{"page-user"},
	})
	created, err := st.ApiKeys.CreateApiKey(context.Background(), "page-user", "phone")
	require.NoError(t, err)

	html := renderConfigPage(t, st)
	assert.Contains(t, html, "phone")
	assert.Contains(t, html, `hx-delete="/api/apikeys/`+created.Id.String()+`"`)
	assert.NotContains(t, html, "No API keys yet.")
}

func Test_ViewConfig_OmitsApiKeysBoxWhenDisabled(t *testing.T) {
	st := newConfigPageState(t, &config.ServerConfiguration{UserId: "page-user"})
	html := renderConfigPage(t, st)
	assert.NotContains(t, html, `id="apikeys-box"`)
	assert.NotContains(t, html, "apikeys-config")
}
