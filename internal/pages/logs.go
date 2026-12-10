package pages

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

func (sts *PagesState) handleLogs(w http.ResponseWriter, r *http.Request) {
	date := parseDateParam(r, "date", time.Now())
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	logs, err := sts.FoodLogs.GetLogsForDate(r.Context(), *user_id, date)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metrics, err := sts.Metrics.GetUserMetrics(r.Context(), *user_id)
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

func (sts *PagesState) handleNewLogForm(w http.ResponseWriter, r *http.Request) {
	date := parseDateTimeParam(r, "ts", time.Now())
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	logs, err := sts.FoodLogs.GetLogsForDate(r.Context(), *user_id, date)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metrics, err := sts.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	date = time.Date(date.Year(), date.Month(), date.Day(), date.Hour(), date.Minute(), 0, 0, time.UTC)

	topMetric := sts.Metrics.GetTopMetric(*metrics)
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

	sts.renderHTML(w, "pages/home", data)
}

func (sts *PagesState) handleEditLogForm(w http.ResponseWriter, r *http.Request) {
	logId := r.PathValue("id")
	userIdPtr, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	userId := *userIdPtr

	logUuid, err := uuid.Parse(logId)
	if err != nil {
		writeText(w, http.StatusBadRequest, "Invalid log ID")
		return
	}

	entry, err := sts.Storage.GetFoodLogEntry(r.Context(), types.GetFoodLogEntryParams{
		UserID: userId,
		ID:     logUuid,
	})
	if err != nil {
		writeText(w, http.StatusNotFound, "Log not found")
		return
	}

	date := entry.TimeStart

	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	logs, err := sts.FoodLogs.GetLogsForDate(r.Context(), *user_id, date)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metrics, err := sts.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	topMetric := sts.Metrics.GetTopMetric(*metrics)

	duration := entry.TimeEnd.Sub(entry.TimeStart).Minutes()
	if duration < 1 {
		duration = 1
	}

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
			"IsEdit":     true,
			"LogID":      entry.ID.String(),
			"LogName":    entry.Name,
			"LogDate":    entry.TimeStart.Format("2006-01-02"),
			"LogTime":    entry.TimeStart.Format("15:04"),
			"LogMetrics": entry.Metrics,
			"Metrics":    metrics,
			"Duration":   int(duration),
			"CurrentDay": entry.TimeStart.Format("2006-01-02"),
		},
	}

	sts.renderHTML(w, "pages/home", data)
}

func (sts *PagesState) handleConfig(w http.ResponseWriter, r *http.Request) {
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metrics, err := sts.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	tutorialMode := r.URL.Query().Get("tutorial") == "1"

	data := map[string]any{
		"CurrentPath":    "/config",
		"Metrics":        *metrics,
		"LogoutEndpoint": sts.Config.SignoutEndpoint,
		"TutorialMode":   tutorialMode,
	}

	sts.renderHTML(w, "pages/config", data)
}

func (sts *PagesState) handleCreateLog(w http.ResponseWriter, r *http.Request) {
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
		writeText(w, http.StatusInternalServerError, "Failed to create log")
		return
	}

	r.URL.RawQuery = "date=" + dateStr

	w.Header().Set("HX-Redirect", "/logs?date="+dateStr)
	sts.handleLogs(w, r)
}

func (sts *PagesState) handleUpdateLog(w http.ResponseWriter, r *http.Request) {
	logId := r.PathValue("id")
	userIdPtr, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	userId := *userIdPtr

	logUuid, err := uuid.Parse(logId)
	if err != nil {
		writeText(w, http.StatusBadRequest, "Invalid log ID")
		return
	}

	_ = r.ParseForm()
	name := r.PostForm.Get("name")
	dateStr := r.PostForm.Get("date")
	timeStr := r.PostForm.Get("time")
	durationStr := r.PostForm.Get("duration")

	if name == "" {
		writeText(w, http.StatusBadRequest, "Name is required")
		return
	}

	startTime, _ := time.Parse("2006-01-02T15:04", dateStr+"T"+timeStr)
	duration := 1
	if d, err := strconv.Atoi(durationStr); err == nil {
		duration = d
	}
	endTime := startTime.Add(time.Duration(duration) * time.Minute)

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

	err = sts.Storage.UpdateFoodLogEntry(r.Context(), types.UpdateFoodLogEntryParams{
		UserID:    userId,
		ID:        logUuid,
		Name:      name,
		Labels:    []string{},
		TimeStart: startTime,
		TimeEnd:   endTime,
		Metrics:   metrics,
	})
	if err != nil {
		writeText(w, http.StatusInternalServerError, "Failed to update log")
		return
	}

	r.URL.RawQuery = "date=" + dateStr

	w.Header().Set("HX-Redirect", "/logs?date="+dateStr)
	sts.handleLogs(w, r)
}

func (sts *PagesState) handleDeleteLog(w http.ResponseWriter, r *http.Request) {
	logId := r.PathValue("id")
	userIdPtr, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	userId := *userIdPtr

	logUuid, err := uuid.Parse(logId)
	if err != nil {
		writeText(w, http.StatusBadRequest, "Invalid log ID")
		return
	}

	entry, _ := sts.Storage.GetFoodLogEntry(r.Context(), types.GetFoodLogEntryParams{
		UserID: userId,
		ID:     logUuid,
	})

	err = sts.Storage.DeleteFoodLogEntry(r.Context(), types.DeleteFoodLogEntryParams{
		UserID: userId,
		ID:     logUuid,
	})

	if entry.ID != uuid.Nil {
		r.URL.RawQuery = "date=" + entry.TimeStart.Format("2006-01-02")
	}

	w.Header().Set("HX-Redirect", "/logs?date="+entry.TimeStart.Format("2006-01-02"))
	sts.handleLogs(w, r)
}

func (sts *PagesState) handleTutorialLog(w http.ResponseWriter, r *http.Request) {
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
		http.Redirect(w, r, "/logs?tutorialStep=2", http.StatusSeeOther)
		return
	}

	startTime, _ := time.Parse("2006-01-02T15:04", dateStr+"T"+timeStr)
	duration := 1
	if d, err := strconv.Atoi(durationStr); err == nil {
		duration = d
	}
	endTime := startTime.Add(time.Duration(duration) * time.Minute)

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
		http.Redirect(w, r, "/logs?tutorialStep=2", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/logs?tutorialStep=3", http.StatusSeeOther)
}