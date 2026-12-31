package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/auth/shared"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const foodLogTestUser = "food-log-test-user"

func newFoodLogTestApi(t *testing.T) (*ApiState, foodlogs.FoodLogService) {
	t.Helper()
	strg, err := sqlite.SetupSqlite(&config.ServerConfiguration{SqliteFile: ":memory:"})
	require.NoError(t, err)
	svc, err := foodlogs.NewFoodLogService(strg)
	require.NoError(t, err)
	return &ApiState{FoodLogs: svc}, svc
}

func newFoodLogHandler(t *testing.T, api *ApiState) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	generated.HandlerWithOptions(api, generated.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: apiErrorHandler,
		Middlewares: []generated.MiddlewareFunc{func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, foodLogTestUser)))
			})
		}},
	})
	return mux
}

func newFoodLogRequest(method, target, contentType, body string) *http.Request {
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = http.NoBody
	}
	req := httptest.NewRequest(method, target, rdr)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return req
}

func withJSONAccept(req *http.Request) *http.Request {
	req.Header.Set("Accept", "application/json")
	return req
}

func createLogBody(t *testing.T, id, name string, start time.Time, metrics map[string]float64) string {
	t.Helper()
	body := map[string]any{
		"name":    name,
		"labels":  []string{},
		"metrics": metrics,
		"time": map[string]any{
			"start": start,
			"end":   start.Add(time.Hour),
		},
	}
	if id != "" {
		body["id"] = id
	}
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	return string(raw)
}

func Test_FoodLogs_Create_WithClientID(t *testing.T) {
	api, _ := newFoodLogTestApi(t)
	h := newFoodLogHandler(t, api)

	id := uuid.NewString()
	start := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, newFoodLogRequest("POST", "/logs", "application/json",
		createLogBody(t, id, "Breakfast", start, map[string]float64{"calories": 10})))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, id, rec.Body.String())

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, withJSONAccept(newFoodLogRequest("GET", "/logs/"+id, "", "")))
	require.Equal(t, http.StatusOK, rec.Code)
	var entry generated.FoodLogEntry
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &entry))
	assert.Equal(t, id, entry.Id)
	assert.Equal(t, "Breakfast", entry.Name)
	assert.Equal(t, 10.0, entry.Metrics["calories"])
}

func Test_FoodLogs_Create_WithoutID_Generates(t *testing.T) {
	api, _ := newFoodLogTestApi(t)
	h := newFoodLogHandler(t, api)

	start := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, withJSONAccept(newFoodLogRequest("POST", "/logs", "application/json",
		createLogBody(t, "", "Snack", start, map[string]float64{}))))
	require.Equal(t, http.StatusOK, rec.Code)

	generatedID, err := uuid.Parse(rec.Body.String())
	require.NoError(t, err, "server should generate a uuid")
	assert.NotEmpty(t, generatedID.String())
}

func Test_FoodLogs_QueryByDate_IncludesMetricless(t *testing.T) {
	api, svc := newFoodLogTestApi(t)
	h := newFoodLogHandler(t, api)

	day := time.Date(2026, time.July, 4, 8, 0, 0, 0, time.UTC)
	_, err := svc.CreateLog(context.Background(), foodLogTestUser, foodlogs.UserFoodLog{
		Name: "No metrics", Labels: []string{}, TimeStart: day, TimeEnd: day.Add(time.Hour),
		Metrics: map[string]float64{},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, withJSONAccept(newFoodLogRequest("GET", "/logs?date="+day.Format(time.RFC3339), "", "")))
	require.Equal(t, http.StatusOK, rec.Code)

	var entries []generated.FoodLogEntry
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &entries))
	require.Len(t, entries, 1, "entries without metric rows must appear in date queries")
	assert.Equal(t, "No metrics", entries[0].Name)
}

func Test_FoodLogs_QueryDefaultsToToday(t *testing.T) {
	api, svc := newFoodLogTestApi(t)
	h := newFoodLogHandler(t, api)

	yesterday := time.Date(2026, time.June, 1, 8, 0, 0, 0, time.UTC)
	_, err := svc.CreateLog(context.Background(), foodLogTestUser, foodlogs.UserFoodLog{
		Name: "Old", Labels: []string{}, TimeStart: yesterday, TimeEnd: yesterday.Add(time.Hour),
		Metrics: map[string]float64{"calories": 1},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, withJSONAccept(newFoodLogRequest("GET", "/logs", "", "")))
	require.Equal(t, http.StatusOK, rec.Code)

	var entries []generated.FoodLogEntry
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &entries))
	assert.Empty(t, entries, "no params should still mean today only")
}
