package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/openhealthsuite/diary/internal/auth/shared"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func enabledPageCfg() *config.ServerConfiguration {
	return &config.ServerConfiguration{
		ApiKeyEncryptionKey: "enc-key",
		AlphaTesterUserIds:  []string{"page-user"},
	}
}

func postApiKeyForm(t *testing.T, st *ApiState, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/apikeys", strings.NewReader(form.Encode()))
	r.Header.Set("content-type", "application/x-www-form-urlencoded")
	r = r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, "page-user"))
	w := httptest.NewRecorder()
	st.CreateUserApiKey(w, r)
	return w
}

func deleteApiKeyFormAs(t *testing.T, st *ApiState, userId, id string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("DELETE", "/api/apikeys/"+id, nil)
	r.Header.Set("HX-Request", "true")
	r = r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, userId))
	w := httptest.NewRecorder()
	st.DeleteUserApiKey(w, r, id)
	return w
}

func Test_CreateUserApiKeyForm_ShowsSecretOnce(t *testing.T) {
	st := newConfigPageState(t, enabledPageCfg())

	w := postApiKeyForm(t, st, url.Values{"label": {"phone"}})
	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, "Copy your new API key secret now")
	assert.Contains(t, body, "Key id:")
	assert.Regexp(t, `[A-Za-z0-9_-]{43}`, body)
	assert.Contains(t, body, "phone")
	assert.Contains(t, body, `hx-delete="/api/apikeys/`)

	html := renderConfigPage(t, st)
	assert.NotContains(t, html, "apikeys-secret")
	assert.Contains(t, html, "phone")
}

func Test_CreateUserApiKeyForm_NonAlpha(t *testing.T) {
	st := newConfigPageState(t, &config.ServerConfiguration{
		ApiKeyEncryptionKey: "enc-key",
		AlphaTesterUserIds:  []string{"someone-else"},
	})

	w := postApiKeyForm(t, st, url.Values{"label": {"phone"}})
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "limited to alpha testers")
}

func Test_CreateUserApiKeyForm_EmptyLabel(t *testing.T) {
	st := newConfigPageState(t, enabledPageCfg())

	w := postApiKeyForm(t, st, url.Values{"label": {"   "}})
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "label is required")
}

func Test_CreateUserApiKeyForm_Disabled(t *testing.T) {
	st := newConfigPageState(t, &config.ServerConfiguration{UserId: "page-user"})

	w := postApiKeyForm(t, st, url.Values{"label": {"phone"}})
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "not enabled")
}

func Test_DeleteUserApiKeyForm(t *testing.T) {
	st := newConfigPageState(t, enabledPageCfg())
	created, err := st.ApiKeys.CreateApiKey(context.Background(), "page-user", "phone")
	require.NoError(t, err)

	w := deleteApiKeyFormAs(t, st, "page-user", created.Id.String())
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "No API keys yet.")

	w = deleteApiKeyFormAs(t, st, "page-user", created.Id.String())
	assert.Contains(t, w.Body.String(), "not found")
}

func Test_DeleteUserApiKeyForm_ForeignAndInvalidIds(t *testing.T) {
	st := newConfigPageState(t, enabledPageCfg())
	created, err := st.ApiKeys.CreateApiKey(context.Background(), "page-user", "phone")
	require.NoError(t, err)

	w := deleteApiKeyFormAs(t, st, "other-user", created.Id.String())
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "not found")

	l, err := st.ApiKeys.ListApiKeys(context.Background(), "page-user")
	require.NoError(t, err)
	require.Len(t, l, 1)

	w = deleteApiKeyFormAs(t, st, "page-user", "not-a-uuid")
	assert.Contains(t, w.Body.String(), "not found")
}
