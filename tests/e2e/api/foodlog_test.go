package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/server"
	"github.com/openhealthsuite/diary/pkg/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func startServer(t *testing.T, port int, userId string, sqliteFile string) {
	t.Helper()
	cfg := config.ServerConfiguration{
		Port:              port,
		SqliteFile:        sqliteFile,
		UserId:            userId,
		TemplateDirectory: "../../../web/template",
		StaticDirectory:   "../../../web/static",
	}
	srv, err := server.NewServer(&cfg)
	require.NoError(t, err)
	quit, err := srv.RunServer()
	require.NoError(t, err)
	t.Cleanup(func() {
		(*quit) <- os.Interrupt
	})
}

func hdr_addr(hdrs map[string]string) func(ctx context.Context, req *http.Request) error {
	return func(ctx context.Context, req *http.Request) error {
		for k, v := range hdrs {
			req.Header.Set(k, v)
		}
		return nil
	}
}

func Test_CRUD_Logs(xt *testing.T) {
	target_host := "http://localhost:8937"
	other_user_host := "http://localhost:8938"

	if os.Getenv("OFD_E2E_TARGET") != "" {
		target_host = os.Getenv("OFD_E2E_TARGET")
	} else {
		sharedDb := filepath.Join(xt.TempDir(), "ofd-e2e.sqlite")

		startServer(xt, 8937, "e2e-primary-user", sharedDb)
		startServer(xt, 8938, "e2e-other-user", sharedDb)
	}

	xt.Run("Auth :: User one can't get User 2", func(t *testing.T) {
		hc := http.Client{}

		clnt, err := client.NewClientWithResponses(target_host, client.WithHTTPClient(&hc))
		require.NoError(t, err)

		other_clnt, err := client.NewClientWithResponses(other_user_host, client.WithHTTPClient(&hc))
		require.NoError(t, err)

		hdrs := map[string]string{"accept": "application/json", "content-type": "application/json"}

		date := time.Now()
		endDate := date.Add(5 * time.Minute)

		created_item := client.CreateFoodLogEntry{
			Name:   "My Food Log",
			Labels: []string{"some label", "other label"},
			Time: client.TimeRange{
				Start: date,
				End:   endDate,
			},
			Metrics: map[string]float64{
				"calories": 500,
			},
		}
		clog, err := clnt.CreateFoodLogWithBodyWithResponse(t.Context(), &client.CreateFoodLogParams{}, "application/json", toJsonBody(t, created_item), hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, clog.StatusCode())
		testItemId := string(clog.Body)
		fmt.Println(testItemId)
		assert.Greater(t, len(testItemId), 0)

		log, err := clnt.GetFoodLogWithResponse(t.Context(), testItemId, hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, log.StatusCode())

		other_log, err := other_clnt.GetFoodLogWithResponse(t.Context(), testItemId, hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 404, other_log.StatusCode())
	})

	xt.Run("Happy Path :: Bad Retreives, Creates, Retreives, Edits, Reretrieves, Deletes, Fails Retreive, Redelete succeeds false", func(t *testing.T) {

		random_id := uuid.NewString()

		hc := http.Client{}

		clnt, err := client.NewClientWithResponses(target_host, client.WithHTTPClient(&hc))
		require.NoError(t, err)

		hdrs := map[string]string{"accept": "application/json", "content-type": "application/json"}

		log, err := clnt.GetFoodLogWithResponse(t.Context(), random_id, hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 404, log.StatusCode())

		date := time.Now()
		endDate := date.Add(5 * time.Minute)

		created_item := client.CreateFoodLogEntry{
			Name:   "My Food Log",
			Labels: []string{"some label", "other label"},
			Time: client.TimeRange{
				Start: date,
				End:   endDate,
			},
			Metrics: map[string]float64{
				"calories": 500,
			},
		}

		clog, err := clnt.CreateFoodLogWithBodyWithResponse(t.Context(), &client.CreateFoodLogParams{}, "application/json", toJsonBody(t, created_item), hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, clog.StatusCode())
		testItemId := string(clog.Body)
		fmt.Println(testItemId)
		assert.Greater(t, len(testItemId), 0)

		stored, err := clnt.GetFoodLogWithResponse(t.Context(), testItemId, hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, stored.StatusCode())

		updated_name := "My Updated Food Log"
		updated_labels := []string{"some other label", "other some label"}
		updated_start := date.Add(-2 * time.Hour)
		updated_end := endDate.Add(-1 * time.Hour)
		updated_metrics := map[string]float64{
			"calories": 765,
		}

		modified_item := client.EditFoodLogEntry{
			Id:      testItemId,
			Name:    &updated_name,
			Labels:  &updated_labels,
			Time:    &client.TimeRange{Start: updated_start, End: updated_end},
			Metrics: &updated_metrics,
		}

		updated, err := clnt.UpdateFoodLogWithBodyWithResponse(t.Context(), testItemId, "application/json", toJsonBody(t, modified_item), hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, updated.StatusCode())

		stored, err = clnt.GetFoodLogWithResponse(t.Context(), testItemId, hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, stored.StatusCode())
		require.NotNil(t, stored.JSON200)
		assert.Equal(t, updated_name, stored.JSON200.Name)
		assert.Equal(t, updated_labels, stored.JSON200.Labels)
		assert.True(t, updated_start.Equal(stored.JSON200.Time.Start), "start: got %s, want %s", stored.JSON200.Time.Start, updated_start)
		assert.True(t, updated_end.Equal(stored.JSON200.Time.End), "end: got %s, want %s", stored.JSON200.Time.End, updated_end)
		assert.Equal(t, float64(765), stored.JSON200.Metrics["calories"])

		deleted, err := clnt.DeleteFoodLogWithResponse(t.Context(), testItemId, hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 204, deleted.StatusCode())

		stored, err = clnt.GetFoodLogWithResponse(t.Context(), testItemId, hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 410, stored.StatusCode())

		deleted, err = clnt.DeleteFoodLogWithResponse(t.Context(), testItemId, hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 204, deleted.StatusCode())

	})

	xt.Run("Queries :: can add some logs, and get expected query results", func(t *testing.T) {

		hc := http.Client{}

		clnt, err := client.NewClientWithResponses(target_host, client.WithHTTPClient(&hc))
		require.NoError(t, err)

		hdrs := map[string]string{"accept": "application/json", "content-type": "application/json"}

		past_log := client.CreateFoodLogEntry{
			Name:   "Past Log",
			Labels: []string{},
			Time: client.TimeRange{
				Start: time.Date(1999, time.October, 10, 0, 0, 0, 0, time.UTC),
				End:   time.Date(1999, time.October, 11, 0, 0, 0, 0, time.UTC),
			},
			Metrics: map[string]float64{
				"calories": 500,
			},
		}

		center_log := client.CreateFoodLogEntry{
			Name:   "Center Log",
			Labels: []string{},
			Time: client.TimeRange{
				Start: time.Date(1999, time.October, 15, 0, 0, 0, 0, time.UTC),
				End:   time.Date(1999, time.October, 16, 0, 0, 0, 0, time.UTC),
			},
			Metrics: map[string]float64{
				"calories": 500,
			},
		}

		future_log := client.CreateFoodLogEntry{
			Name:   "Future Log",
			Labels: []string{},
			Time: client.TimeRange{
				Start: time.Date(1999, time.October, 20, 0, 0, 0, 0, time.UTC),
				End:   time.Date(1999, time.October, 21, 0, 0, 0, 0, time.UTC),
			},
			Metrics: map[string]float64{
				"calories": 500,
			},
		}

		clog, err := clnt.CreateFoodLogWithBodyWithResponse(t.Context(), &client.CreateFoodLogParams{}, "application/json", toJsonBody(t, past_log), hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, clog.StatusCode())
		past_log_id := string(clog.Body)

		clog, err = clnt.CreateFoodLogWithBodyWithResponse(t.Context(), &client.CreateFoodLogParams{}, "application/json", toJsonBody(t, center_log), hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, clog.StatusCode())
		center_log_id := string(clog.Body)

		clog, err = clnt.CreateFoodLogWithBodyWithResponse(t.Context(), &client.CreateFoodLogParams{}, "application/json", toJsonBody(t, future_log), hdr_addr(hdrs))
		require.NoError(t, err)

		assert.Equal(t, 200, clog.StatusCode())
		future_log_id := string(clog.Body)

		queryLogs := func(start_date, end_date time.Time) []client.FoodLogEntry {
			lgs, err := clnt.QueryFoodLogsWithResponse(t.Context(), &client.QueryFoodLogsParams{
				StartDate: &start_date,
				EndDate:   &end_date,
			}, hdr_addr(hdrs))
			require.NoError(t, err)

			assert.Equal(t, 200, lgs.StatusCode())
			require.NotNil(t, lgs.JSON200)
			return *lgs.JSON200
		}

		lgs := queryLogs(time.Date(1999, time.October, 14, 0, 0, 0, 0, time.UTC), time.Date(1999, time.October, 16, 0, 0, 0, 0, time.UTC))

		assert.Len(t, lgs, 1)
		assert.Equal(t, center_log_id, lgs[0].Id)

		lgs = queryLogs(time.Date(1999, time.October, 9, 0, 0, 0, 0, time.UTC), time.Date(1999, time.October, 16, 0, 0, 0, 0, time.UTC))

		assert.Len(t, lgs, 2)
		assert.Equal(t, past_log_id, lgs[0].Id)
		assert.Equal(t, center_log_id, lgs[1].Id)

		lgs = queryLogs(time.Date(1999, time.October, 15, 0, 0, 0, 0, time.UTC), time.Date(1999, time.October, 30, 0, 0, 0, 0, time.UTC))

		assert.Len(t, lgs, 2)
		assert.Equal(t, center_log_id, lgs[0].Id)
		assert.Equal(t, future_log_id, lgs[1].Id)

		lgs = queryLogs(time.Date(2011, time.October, 15, 0, 0, 0, 0, time.UTC), time.Date(2012, time.October, 30, 0, 0, 0, 0, time.UTC))

		assert.Len(t, lgs, 0)
	})

}

func doReq(hc *http.Client, t *testing.T, method string, url string, body io.Reader, headers map[string]string) *http.Response {
	req, err := http.NewRequest(method, url, body)
	for k, v := range headers {

		req.Header.Set(k, v)
	}
	require.NoError(t, err)
	resp, err := hc.Do(req)
	require.NoError(t, err)
	return resp
}

func toJsonBody(t *testing.T, obj interface{}) io.Reader {
	rs, err := json.Marshal(obj)
	require.NoError(t, err)
	return bytes.NewReader(rs)
}

func toString(t *testing.T, bdy io.Reader) string {
	buf := new(bytes.Buffer)
	_, err := buf.ReadFrom(bdy)
	require.NoError(t, err)
	return buf.String()

}

func decode[E any](t *testing.T, bdy io.Reader) E {
	rs := new(E)
	buf := new(bytes.Buffer)
	_, err := buf.ReadFrom(bdy)
	require.NoError(t, err)
	err = json.Unmarshal(buf.Bytes(), &rs)
	require.NoError(t, err)
	return *rs
}
