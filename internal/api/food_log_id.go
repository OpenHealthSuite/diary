package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

// GetFoodLog implements generated.ServerInterface.
func (g *ApiState) GetFoodLog(w http.ResponseWriter, r *http.Request, itemId string) {

	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	id, err := uuid.Parse(itemId)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid itemId"})
		return
	}

	if r.Header.Get("accept") != "application/json" {
		g.handleEditLogForm(w, r, userId, id)
		return
	}

	entry, err := g.Storage.GetFoodLogEntry(r.Context(), struct {
		UserID string
		ID     uuid.UUID
	}{UserID: userId, ID: id})
	if err != nil {
		writeJSON(w, http.StatusNotFound, generated.Error{Code: 404, Message: "Food log entry not found"})
		return
	}

	if entry.DeletedAt != nil {
		writeJSON(w, http.StatusGone, generated.Error{Code: 410, Message: "Food log entry deleted"})
		return
	}

	resp := generated.FoodLogEntry{
		Id:     entry.ID.String(),
		Name:   entry.Name,
		Labels: entry.Labels,
		Time: generated.TimeRange{
			Start: entry.TimeStart,
			End:   entry.TimeEnd,
		},
		Metrics: entry.Metrics,

		CreatedAt: entry.CreatedAt,
		UpdatedAt: entry.UpdatedAt,
	}
	writeJSON(w, http.StatusOK, resp)
}

// UpdateFoodLog implements generated.ServerInterface.
func (g *ApiState) UpdateFoodLog(w http.ResponseWriter, r *http.Request, itemId string) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	id, err := uuid.Parse(itemId)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid itemId"})
		return
	}

	if r.Header.Get("accept") != "application/json" {
		g.handleUpdateLog(w, r, userId, id)
		return
	}

	var req generated.EditFoodLogEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid request body"})
		return
	}

	// Fetch existing entry
	entry, err := g.Storage.GetFoodLogEntry(r.Context(), struct {
		UserID string
		ID     uuid.UUID
	}{UserID: userId, ID: id})
	if err != nil {
		writeJSON(w, http.StatusNotFound, generated.Error{Code: 404, Message: "Food log entry not found"})
		return
	}

	if entry.DeletedAt != nil {
		writeJSON(w, http.StatusGone, generated.Error{Code: 410, Message: "Food log entry deleted"})
		return
	}

	// Prepare updated fields
	name := entry.Name
	if req.Name != nil {
		name = *req.Name
	}
	labels := entry.Labels
	if req.Labels != nil {
		labels = *req.Labels
	}
	tsStart := entry.TimeStart
	tsEnd := entry.TimeEnd
	if req.Time != nil {
		tsStart = req.Time.Start
		tsEnd = req.Time.End
	}

	metrics := entry.Metrics
	if req.Metrics != nil {
		metrics = *req.Metrics
	}

	// Update entry
	err = g.Storage.UpdateFoodLogEntry(r.Context(), types.UpdateFoodLogEntryParams{
		UserID:    userId,
		ID:        id,
		Name:      name,
		Labels:    labels,
		TimeStart: tsStart,
		TimeEnd:   tsEnd,
		Metrics:   metrics,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}

	stored, err := g.Storage.GetFoodLogEntry(r.Context(), struct {
		UserID string
		ID     uuid.UUID
	}{UserID: userId, ID: id})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}

	resp := generated.FoodLogEntry{
		Id:     stored.ID.String(),
		Name:   stored.Name,
		Labels: stored.Labels,
		Time: generated.TimeRange{
			Start: stored.TimeStart,
			End:   stored.TimeEnd,
		},
		Metrics: stored.Metrics,

		CreatedAt: stored.CreatedAt,
		UpdatedAt: stored.UpdatedAt,
	}
	writeJSON(w, http.StatusOK, resp)
}

// DeleteFoodLog implements generated.ServerInterface.
func (g *ApiState) DeleteFoodLog(w http.ResponseWriter, r *http.Request, itemId string) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	id, err := uuid.Parse(itemId)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid itemId"})
		return
	}

	if r.Header.Get("accept") != "application/json" {
		g.handleDeleteLog(w, r, userId, id)
		return
	}

	// Delete entry
	err = g.Storage.DeleteFoodLogEntry(r.Context(), struct {
		UserID string
		ID     uuid.UUID
	}{UserID: userId, ID: id})
	if err != nil {
		writeJSON(w, http.StatusNotFound, generated.Error{Code: 404, Message: "Food log entry not found"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (sts *ApiState) handleEditLogForm(w http.ResponseWriter, r *http.Request, userId string, id uuid.UUID) {
	entry, err := sts.Storage.GetFoodLogEntry(r.Context(), types.GetFoodLogEntryParams{
		UserID: userId,
		ID:     id,
	})
	if err != nil {
		writeText(w, http.StatusNotFound, "Log not found")
		return
	}

	if entry.DeletedAt != nil {
		writeText(w, http.StatusGone, "Log deleted")
		return
	}

	date := entry.TimeStart

	logs, err := sts.FoodLogs.GetLogsForDate(r.Context(), userId, date)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metrics, err := sts.Metrics.GetUserMetrics(r.Context(), userId)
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

func (sts *ApiState) handleUpdateLog(w http.ResponseWriter, r *http.Request, userId string, id uuid.UUID) {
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
		ID:        id,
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

	w.Header().Set("HX-Redirect", "/logs?date="+dateStr)
	w.WriteHeader(http.StatusOK)
}

func (sts *ApiState) handleDeleteLog(w http.ResponseWriter, r *http.Request, userId string, id uuid.UUID) {

	entry, err := sts.Storage.GetFoodLogEntry(r.Context(), types.GetFoodLogEntryParams{
		UserID: userId,
		ID:     id,
	})
	if err != nil {
		writeText(w, http.StatusNotFound, "Log not found")
		return
	}

	err = sts.Storage.DeleteFoodLogEntry(r.Context(), types.DeleteFoodLogEntryParams{
		UserID: userId,
		ID:     id,
	})
	if err != nil {
		writeText(w, http.StatusInternalServerError, "Failed to delete log")
		return
	}

	w.Header().Set("HX-Redirect", "/logs?date="+entry.TimeStart.Format("2006-01-02"))
	w.WriteHeader(http.StatusOK)
}
