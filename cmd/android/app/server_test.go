package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/openhealthsuite/diary/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fakeDiaryServer(t *testing.T, logsHandler http.HandlerFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK"))
	})
	mux.HandleFunc("/logs", logsHandler)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func okLogs(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func redirectLogs(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
}

func Test_ProbeServer_Connected(t *testing.T) {
	srv := fakeDiaryServer(t, okLogs)
	outcome, err := probeServer(t.Context(), srv.URL, "", "")
	require.NoError(t, err)
	assert.Equal(t, ProbeConnected, outcome)
}

func Test_ProbeServer_NeedsLogin(t *testing.T) {
	srv := fakeDiaryServer(t, redirectLogs)
	outcome, err := probeServer(t.Context(), srv.URL, "", "")
	require.NoError(t, err)
	assert.Equal(t, ProbeNeedsLogin, outcome)
}

func Test_ProbeServer_KeyRejected(t *testing.T) {
	srv := fakeDiaryServer(t, redirectLogs)
	outcome, err := probeServer(t.Context(), srv.URL, "some-id", "some-secret")
	require.NoError(t, err)
	assert.Equal(t, ProbeKeyRejected, outcome)
}

func Test_ProbeServer_SendsKeyHeaders(t *testing.T) {
	sawId := false
	sawSecret := false
	srv := fakeDiaryServer(t, func(w http.ResponseWriter, r *http.Request) {
		sawId = r.Header.Get(apikeys.ApiKeyIdHeader) == "the-id"
		sawSecret = r.Header.Get(apikeys.ApiKeySecretHeader) == "the-secret"
		if sawId && sawSecret {
			okLogs(w, r)
			return
		}
		redirectLogs(w, r)
	})

	outcome, err := probeServer(t.Context(), srv.URL, "the-id", "the-secret")
	require.NoError(t, err)
	assert.Equal(t, ProbeConnected, outcome)
	assert.True(t, sawId)
	assert.True(t, sawSecret)
}

func Test_ProbeServer_Unreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	_, err := probeServer(t.Context(), url, "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "can't reach the server")
}

func Test_ProbeServer_NotDiaryServer(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("NOPE"))
	})
	mux.HandleFunc("/logs", okLogs)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	_, err := probeServer(t.Context(), srv.URL, "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a Diary server")
}

func Test_ProbeServer_URLValidation(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want string
	}{
		{"empty", "", "enter a server URL"},
		{"whitespace", "   ", "enter a server URL"},
		{"no scheme", "localhost:8080", "must start with http"},
		{"ftp scheme", "ftp://example.com", "must start with http"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := probeServer(t.Context(), c.url, "", "")
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func Test_normalizeServerURL(t *testing.T) {
	got, err := normalizeServerURL(" https://Example.COM:8080/base/ ")
	require.NoError(t, err)
	assert.Equal(t, "https://Example.COM:8080/base", got)
}

func Test_DefaultServerURLFor(t *testing.T) {
	assert.Equal(t, productionServerURL, DefaultServerURLFor("android"))
	assert.Equal(t, localServerURL, DefaultServerURLFor("linux"))
	assert.Equal(t, localServerURL, DefaultServerURLFor("darwin"))
	assert.Equal(t, localServerURL, DefaultServerURLFor("windows"))
}

func Test_ServerConfig_SaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server-config")

	missing, err := LoadServerConfig(path)
	require.NoError(t, err)
	assert.Equal(t, ServerConfig{}, missing)

	cfg := ServerConfig{URL: "https://diary.example.com", KeyID: "id-1", Secret: "secret-1"}
	require.NoError(t, SaveServerConfig(path, cfg))
	loaded, err := LoadServerConfig(path)
	require.NoError(t, err)
	assert.Equal(t, cfg, loaded)

	require.NoError(t, os.WriteFile(path, []byte("garbage"), 0o600))
	corrupt, err := LoadServerConfig(path)
	require.NoError(t, err)
	assert.Equal(t, ServerConfig{}, corrupt)
}

func newServerTestState(t *testing.T) (*State, string) {
	t.Helper()
	dir := t.TempDir()
	stg, err := storage.NewStorage(&config.ServerConfiguration{SqliteFile: filepath.Join(dir, "diary.sqlite")})
	require.NoError(t, err)
	lgs, err := foodlogs.NewFoodLogService(stg)
	require.NoError(t, err)
	mtr, err := metrics.NewMetricsProvider(stg)
	require.NoError(t, err)
	cfgPath := filepath.Join(dir, "server-config")
	st, err := New("test-user", lgs, mtr, cfgPath, ServerConfig{})
	require.NoError(t, err)
	return st, cfgPath
}

func awaitServerTest(t *testing.T, st *State) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for st.ServerTesting && time.Now().Before(deadline) {
		st.PollServerTest()
		time.Sleep(5 * time.Millisecond)
	}
	require.False(t, st.ServerTesting, "server test did not finish")
	st.PollServerTest()
}

func Test_State_ServerTest_ConnectedSaves(t *testing.T) {
	st, cfgPath := newServerTestState(t)
	srv := fakeDiaryServer(t, okLogs)

	st.TestServer(srv.URL+"/", "", "")
	require.True(t, st.ServerTesting)
	awaitServerTest(t, st)

	assert.Equal(t, "Connected to "+srv.URL, st.ServerStatus)
	saved, err := LoadServerConfig(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, ServerConfig{URL: srv.URL}, saved)
	assert.Equal(t, saved, st.ServerConfig)
}

func Test_State_ServerTest_NeedsLoginDoesNotSave(t *testing.T) {
	st, cfgPath := newServerTestState(t)
	srv := fakeDiaryServer(t, redirectLogs)

	st.TestServer(srv.URL, "", "")
	awaitServerTest(t, st)

	assert.Contains(t, st.ServerStatus, "needs login")
	_, err := os.Stat(cfgPath)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func Test_State_ServerTest_KeyRejected(t *testing.T) {
	st, _ := newServerTestState(t)
	srv := fakeDiaryServer(t, redirectLogs)

	st.TestServer(srv.URL, "some-id", "some-secret")
	awaitServerTest(t, st)

	assert.Equal(t, "The server rejected that API key", st.ServerStatus)
}

func Test_State_ServerTest_Unreachable(t *testing.T) {
	st, _ := newServerTestState(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	st.TestServer(url, "", "")
	awaitServerTest(t, st)

	assert.Contains(t, st.ServerStatus, "can't reach the server")
}

func Test_State_ServerTest_PartialKeyIsRejectedUpfront(t *testing.T) {
	st, _ := newServerTestState(t)

	st.TestServer("http://unused.invalid", "id-only", "")
	require.False(t, st.ServerTesting)
	assert.Contains(t, st.ServerStatus, "both the API key id and the secret")
}
