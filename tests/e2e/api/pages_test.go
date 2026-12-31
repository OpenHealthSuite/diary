package e2e_test

import (
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var noRedirectClient = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func urlForm(fields map[string]string) io.Reader {
	vals := url.Values{}
	for k, v := range fields {
		vals.Set(k, v)
	}
	return strings.NewReader(vals.Encode())
}

func metricsValue(t *testing.T, host string) map[string]any {
	t.Helper()
	resp := doReq(noRedirectClient, t, "GET", host+"/config/metrics", nil, map[string]string{"accept": "application/json"})
	defer resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode)
	cfg := decode[map[string]any](t, resp.Body)
	assert.Equal(t, "metrics", cfg["id"])
	return cfg["value"].(map[string]any)
}

func queryDay(t *testing.T, host string, day string) []map[string]any {
	t.Helper()
	resp := doReq(noRedirectClient, t, "GET", host+"/logs?date="+day, nil, map[string]string{"accept": "application/json"})
	defer resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode)
	return decode[[]map[string]any](t, resp.Body)
}

func Test_Pages_E2E(t *testing.T) {
	// Mutates config and purges logs, so always its own server/DB, never OFD_E2E_TARGET.
	const port = 8939
	host := "http://localhost:8939"
	sharedDb := filepath.Join(t.TempDir(), "ofd-e2e-pages.sqlite")
	startServer(t, port, "e2e-pages-user", sharedDb)

	t.Run("Config page :: renders metrics and opens modals via ?modal=", func(t *testing.T) {
		resp := doReq(noRedirectClient, t, "GET", host+"/config", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Content-Type"), "text/html")
		body := toString(t, resp.Body)
		assert.Contains(t, body, "Calories")
		assert.NotContains(t, body, "apikeys-box")
		assert.Contains(t, body, "/static/apikeys.js")
		assert.NotContains(t, body, "modal__lightbox")

		resp = doReq(noRedirectClient, t, "GET", host+"/config?modal=purge", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		body = toString(t, resp.Body)
		assert.Contains(t, body, "modal__lightbox")
		assert.Contains(t, body, "irretrievably")
		assert.Contains(t, body, `hx-delete="/logs"`)

		resp = doReq(noRedirectClient, t, "GET", host+"/config?modal=upload", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		body = toString(t, resp.Body)
		assert.Contains(t, body, "modal__lightbox")
		assert.Contains(t, body, "upload-input")
	})

	t.Run("Config API :: raw items 404 until stored, unknown keys 404", func(t *testing.T) {
		resp := doReq(noRedirectClient, t, "GET", host+"/config/metrics", nil, map[string]string{"accept": "application/json"})
		defer resp.Body.Close()
		assert.Equal(t, 404, resp.StatusCode)
		errBody := decode[map[string]any](t, resp.Body)
		assert.Equal(t, float64(404), errBody["code"])
		assert.Equal(t, "Config not found", errBody["message"])

		resp = doReq(noRedirectClient, t, "GET", host+"/config/nothere", nil, map[string]string{"accept": "application/json"})
		defer resp.Body.Close()
		assert.Equal(t, 404, resp.StatusCode)
		errBody = decode[map[string]any](t, resp.Body)
		assert.Equal(t, float64(404), errBody["code"])
		assert.Equal(t, "Config not found", errBody["message"])
	})

	t.Run("Config API :: JSON store round trip on a spare key", func(t *testing.T) {
		resp := doReq(noRedirectClient, t, "PUT", host+"/config/e2e_store_config",
			toJsonBody(t, map[string]any{"hello": "world"}),
			map[string]string{"accept": "application/json", "content-type": "application/json"})
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)

		resp = doReq(noRedirectClient, t, "GET", host+"/config/e2e_store_config", nil, map[string]string{"accept": "application/json"})
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		cfg := decode[map[string]any](t, resp.Body)
		assert.Equal(t, "e2e_store_config", cfg["id"])
		assert.Equal(t, "world", cfg["value"].(map[string]any)["hello"])
	})

	t.Run("Metrics forms :: update, create and delete through the config routes", func(t *testing.T) {
		resp := doReq(noRedirectClient, t, "PUT", host+"/config/metrics",
			urlForm(map[string]string{"key": "calories", "label": "Calories V2"}),
			map[string]string{"content-type": "application/x-www-form-urlencoded"})
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Content-Type"), "text/html")
		assert.Equal(t, "/config", resp.Header.Get("HX-Redirect"))

		value := metricsValue(t, host)
		assert.Equal(t, "Calories V2", value["calories"].(map[string]any)["label"])

		resp = doReq(noRedirectClient, t, "POST", host+"/config/metrics",
			urlForm(map[string]string{"new_metric": "New Metric"}),
			map[string]string{"content-type": "application/x-www-form-urlencoded"})
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Equal(t, "/config", resp.Header.Get("HX-Redirect"))

		value = metricsValue(t, host)
		assert.Len(t, value, 2)
		created := value["new_metric"].(map[string]any)
		assert.Equal(t, "New Metric", created["label"])
		assert.Equal(t, float64(1), created["priority"])

		resp = doReq(noRedirectClient, t, "POST", host+"/config/metrics",
			toJsonBody(t, map[string]any{"x": 1}),
			map[string]string{"content-type": "application/json"})
		defer resp.Body.Close()
		assert.Equal(t, 404, resp.StatusCode)

		resp = doReq(noRedirectClient, t, "DELETE", host+"/config/metrics/new_metric", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Equal(t, "/config", resp.Header.Get("HX-Redirect"))

		value = metricsValue(t, host)
		assert.Len(t, value, 1)
		assert.Contains(t, value, "calories")
	})

	t.Run("Config mutations :: unknown keys get the JSON 404", func(t *testing.T) {
		cases := []struct{ method, path string }{
			{"PUT", "/config/nothere"},
			{"POST", "/config/nothere"},
			{"DELETE", "/config/nothere/anything"},
		}
		for _, c := range cases {
			resp := doReq(noRedirectClient, t, c.method, host+c.path,
				urlForm(map[string]string{"key": "x", "label": "y", "new_metric": "z"}),
				map[string]string{"content-type": "application/x-www-form-urlencoded"})
			assert.Equal(t, 404, resp.StatusCode, c.method+" "+c.path)
			errBody := decode[map[string]any](t, resp.Body)
			assert.Equal(t, "Config not found", errBody["message"], c.method+" "+c.path)
			resp.Body.Close()
		}
	})

	t.Run("New log form :: renders with ts override and safe fallback", func(t *testing.T) {
		today := time.Now().Format("2006-01-02")

		resp := doReq(noRedirectClient, t, "GET", host+"/logs/new", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Content-Type"), "text/html")
		body := toString(t, resp.Body)
		assert.Contains(t, body, `placeholder="Log Name"`)
		assert.Contains(t, body, today)

		resp = doReq(noRedirectClient, t, "GET", host+"/logs/new?ts=2026-01-15T10:30:00", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		body = toString(t, resp.Body)
		assert.Contains(t, body, "2026-01-15")

		resp = doReq(noRedirectClient, t, "GET", host+"/logs/new?ts=total-garbage", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		body = toString(t, resp.Body)
		assert.Contains(t, body, today)
	})

	t.Run("Tutorial log :: advances via POST /logs?tutorial=true", func(t *testing.T) {
		resp := doReq(noRedirectClient, t, "POST", host+"/logs?tutorial=true",
			urlForm(map[string]string{
				"name":            "Tutorial Log",
				"date":            "2026-01-15",
				"time":            "10:30",
				"duration":        "30",
				"metric_calories": "500",
			}),
			map[string]string{"content-type": "application/x-www-form-urlencoded"})
		defer resp.Body.Close()
		assert.Equal(t, 303, resp.StatusCode)
		assert.Equal(t, "/logs?tutorialStep=3", resp.Header.Get("Location"))

		entries := queryDay(t, host, "2026-01-15")
		require.Len(t, entries, 1)
		assert.Equal(t, "Tutorial Log", entries[0]["name"])

		resp = doReq(noRedirectClient, t, "POST", host+"/logs?tutorial=true",
			urlForm(map[string]string{"name": ""}),
			map[string]string{"content-type": "application/x-www-form-urlencoded"})
		defer resp.Body.Close()
		assert.Equal(t, 303, resp.StatusCode)
		assert.Equal(t, "/logs?tutorialStep=2", resp.Header.Get("Location"))
	})

	t.Run("Plain log form :: keeps the htmx flow", func(t *testing.T) {
		resp := doReq(noRedirectClient, t, "POST", host+"/logs",
			urlForm(map[string]string{
				"name":     "Plain Log",
				"date":     "2026-01-16",
				"time":     "08:00",
				"duration": "15",
			}),
			map[string]string{"content-type": "application/x-www-form-urlencoded"})
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Content-Type"), "text/html")
		assert.Equal(t, "/logs?date=2026-01-16", resp.Header.Get("HX-Redirect"))
	})

	t.Run("Edit log form :: PUT /logs/{id} answers HX-Redirect, not a 302", func(t *testing.T) {
		// Create a log to edit.
		resp := doReq(noRedirectClient, t, "POST", host+"/logs",
			urlForm(map[string]string{
				"name":            "Edit Me",
				"date":            "2026-01-17",
				"time":            "09:00",
				"duration":        "10",
				"metric_calories": "500",
			}),
			map[string]string{"content-type": "application/x-www-form-urlencoded"})
		defer resp.Body.Close()
		require.Equal(t, 200, resp.StatusCode)

		entries := queryDay(t, host, "2026-01-17")
		require.Len(t, entries, 1)
		logID := entries[0]["id"].(string)

		resp = doReq(noRedirectClient, t, "PUT", host+"/logs/"+logID,
			urlForm(map[string]string{
				"name":            "Edited",
				"date":            "2026-01-17",
				"time":            "09:30",
				"duration":        "20",
				"metric_calories": "500",
			}),
			map[string]string{"content-type": "application/x-www-form-urlencoded"})
		resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Empty(t, resp.Header.Get("Location"))
		assert.Equal(t, "/logs?date=2026-01-17", resp.Header.Get("HX-Redirect"))

		entries = queryDay(t, host, "2026-01-17")
		require.Len(t, entries, 1)
		assert.Equal(t, "Edited", entries[0]["name"])

		// The delete button uses the same contract.
		resp = doReq(noRedirectClient, t, "DELETE", host+"/logs/"+logID, nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 200, resp.StatusCode)
		assert.Empty(t, resp.Header.Get("Location"))
		assert.Equal(t, "/logs?date=2026-01-17", resp.Header.Get("HX-Redirect"))
		assert.Empty(t, queryDay(t, host, "2026-01-17"))
	})

	t.Run("Purge and fallback :: DELETE /logs empties the user, bare / redirects", func(t *testing.T) {
		resp := doReq(noRedirectClient, t, "DELETE", host+"/logs", nil, nil)
		assert.Equal(t, 204, resp.StatusCode)
		resp.Body.Close()

		assert.Empty(t, queryDay(t, host, "2026-01-15"))
		assert.Empty(t, queryDay(t, host, "2026-01-16"))

		resp = doReq(noRedirectClient, t, "GET", host+"/", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 303, resp.StatusCode)
		assert.Equal(t, "/logs", resp.Header.Get("Location"))

		resp = doReq(noRedirectClient, t, "GET", host+"/no-such-page", nil, nil)
		defer resp.Body.Close()
		assert.Equal(t, 404, resp.StatusCode)
		assert.Equal(t, "text/plain", resp.Header.Get("Content-Type"))
		assert.Equal(t, "404 page not found", toString(t, resp.Body))
	})
}
