package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

// QueryFoodLogs implements generated.ServerInterface.
func (g *ApiState) QueryFoodLogs(w http.ResponseWriter, r *http.Request, params generated.QueryFoodLogsParams) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	entries := []foodlogs.UserFoodLog{}
	var date time.Time

	if params.Date != nil {
		entries, err = g.FoodLogs.GetLogsForDate(r.Context(), userId, *params.Date)
		date = *params.Date
	} else if params.EndDate != nil && params.StartDate != nil {
		entries, err = g.FoodLogs.GetLogsBetweenDateTimes(r.Context(), userId, *params.StartDate, *params.EndDate)
		date = *params.StartDate
	} else {
		entries, err = g.FoodLogs.GetLogsForDate(r.Context(), userId, time.Now())
		date = time.Now()
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}

	if r.Header.Get("accept") != "application/json" {
		g.handleLogsPage(w, r, userId, entries, date)
		return
	}

	resp := make([]generated.FoodLogEntry, 0, len(entries))
	for _, e := range entries {
		resp = append(resp, generated.FoodLogEntry{
			Id:     e.ID,
			Name:   e.Name,
			Labels: e.Labels,
			Time: generated.TimeRange{
				Start: e.TimeStart,
				End:   e.TimeEnd,
			},
			Metrics: e.Metrics,

			CreatedAt: e.CreatedAt,
			UpdatedAt: e.UpdatedAt,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

func (sts *ApiState) handleLogsPage(w http.ResponseWriter, r *http.Request, userId string, logs []foodlogs.UserFoodLog, date time.Time) {
	metrics, err := sts.Metrics.GetUserMetrics(r.Context(), userId)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	topMetric := sts.Metrics.GetTopMetric(*metrics)

	var topMetricTotal float64 = 0
	if topMetric != nil {
		for _, log := range logs {
			if val, ok := log.Metrics[topMetric.Key]; ok {
				topMetricTotal += val
			}
		}
	}

	var tutorialStep *int
	if stepStr := r.URL.Query().Get("tutorialStep"); stepStr != "" {
		step := 0
		fmt.Sscanf(stepStr, "%d", &step)
		tutorialStep = &step
	}

	data := map[string]any{
		"CurrentPath":    "/logs",
		"CurrentDay":     date.Format("2006-01-02"),
		"PrevDay":        date.AddDate(0, 0, -1).Format("2006-01-02"),
		"NextDay":        date.AddDate(0, 0, 1).Format("2006-01-02"),
		"Logs":           logs,
		"Metrics":        *metrics,
		"TopMetric":      topMetric,
		"TopMetricTotal": topMetricTotal,
		"TutorialStep":   tutorialStep,
	}

	sts.renderHTML(w, "pages/home", data)
}

// CreateFoodLog implements generated.ServerInterface.
func (g *ApiState) CreateFoodLog(w http.ResponseWriter, r *http.Request, params generated.CreateFoodLogParams) {

	// this isn't quite right as we need to untie html from input
	if r.Header.Get("content-type") == "application/x-www-form-urlencoded" {
		g.handleCreateLog(w, r)
		return
	}

	var req generated.CreateFoodLogEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid request body"})
		return
	}

	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	id, err := g.Storage.CreateFoodLogEntry(r.Context(), types.CreateFoodLogEntryParams{
		UserID:    userId,
		Name:      req.Name,
		Labels:    req.Labels,
		TimeStart: req.Time.Start,
		TimeEnd:   req.Time.End,
		Metrics:   req.Metrics,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}

	writeText(w, http.StatusOK, id.String())
}

func (sts *ApiState) handleCreateLog(w http.ResponseWriter, r *http.Request) {
	tutorialMode := r.URL.Query().Get("tutorial") == "true"

	userIdPtr, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	userId := *userIdPtr

	_ = r.ParseForm()
	name := r.PostForm.Get("name")
	dateStr := r.PostForm.Get("date")
	timeStr := r.PostForm.Get("time")
	durationStr := r.PostForm.Get("duration")

	if name == "" {
		if tutorialMode {
			http.Redirect(w, r, "/logs?tutorialStep=2", http.StatusSeeOther)
			return
		}
		writeText(w, http.StatusBadRequest, "Name is required")
		return
	}

	startTime, _ := time.Parse("2006-01-02T15:04", dateStr+"T"+timeStr)
	duration := 1
	if d, err := strconv.Atoi(durationStr); err == nil {
		duration = d
	}
	endTime := startTime.Add(time.Duration(duration) * time.Minute)

	// Parse metrics from form
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metricsConfig, err := sts.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metrics := make(map[string]float64)
	for key := range *metricsConfig {
		if val := r.PostForm.Get("metric_" + key); val != "" {
			var f float64
			if _, err := fmt.Sscanf(val, "%f", &f); err == nil {
				metrics[key] = float64(f)
			}
		}
	}

	_, err = sts.Storage.CreateFoodLogEntry(r.Context(), types.CreateFoodLogEntryParams{
		UserID:    userId,
		Name:      name,
		Labels:    []string{},
		TimeStart: startTime,
		TimeEnd:   endTime,
		Metrics:   metrics,
	})
	if err != nil {
		if tutorialMode {
			http.Redirect(w, r, "/logs?tutorialStep=2", http.StatusSeeOther)
			return
		}
		writeText(w, http.StatusInternalServerError, "Failed to create log")
		return
	}

	if tutorialMode {
		http.Redirect(w, r, "/logs?tutorialStep=3", http.StatusSeeOther)
		return
	}

	r.URL.RawQuery = "date=" + dateStr

	w.Header().Set("HX-Redirect", "/logs?date="+dateStr)
	sts.QueryFoodLogs(w, r, generated.QueryFoodLogsParams{
		Date: &startTime,
	})
}

// ViewNewLog implements generated.ServerInterface.
func (srvst *ApiState) ViewNewLog(w http.ResponseWriter, r *http.Request, params generated.ViewNewLogParams) {
	date := parseDateTimeParam(r, "ts", time.Now())
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	logs, err := srvst.FoodLogs.GetLogsForDate(r.Context(), *user_id, date)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metrics, err := srvst.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	date = time.Date(date.Year(), date.Month(), date.Day(), date.Hour(), date.Minute(), 0, 0, time.UTC)

	topMetric := srvst.Metrics.GetTopMetric(*metrics)
	data := map[string]any{
		"CurrentPath":    "/logs",
		"CurrentDay":     date.Format("2006-01-02"),
		"PrevDay":        date.AddDate(0, 0, -1).Format("2006-01-02"),
		"NextDay":        date.AddDate(0, 0, 1).Format("2006-01-02"),
		"Logs":           logs,
		"Metrics":        *metrics,
		"TopMetric":      topMetric,
		"TopMetricTotal": totalTopMetrics(topMetric, logs),
		"LogFormModal": map[string]any{
			"IsEdit":     false,
			"Log":        nil,
			"LogDate":    date.Format("2006-01-02"),
			"LogTime":    date.Format("15:04"),
			"Metrics":    metrics,
			"Duration":   1,
			"CurrentDay": r.URL.Query().Get("date"),
		},
	}

	srvst.renderHTML(w, "pages/home", data)
}
