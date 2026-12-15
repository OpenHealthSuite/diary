package api

import (
	"encoding/csv"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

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

// ExportFoodLogs implements generated.ServerInterface.
func (g *ApiState) ExportFoodLogs(w http.ResponseWriter, r *http.Request) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	// Get all entries
	entries, err := g.Storage.ExportFoodLogEntries(r.Context(), userId)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}

	// Write CSV response
	w.Header().Set("Content-Disposition", "attachment; filename=food_logs.csv")
	w.Header().Set("Content-Type", "text/csv")

	writer := csv.NewWriter(w)
	defer writer.Flush()

	// Write header
	writer.Write([]string{"id", "name", "timeStart", "timeEnd", "metrics", "labels"})

	// Write rows
	for _, e := range entries {
		metricsJSON, _ := json.Marshal(e.Metrics)
		labelsJSON, _ := json.Marshal(e.Labels)

		writer.Write([]string{
			e.ID.String(),
			e.Name,
			e.TimeStart.Format("2006-01-02T15:04:05Z"),
			e.TimeEnd.Format("2006-01-02T15:04:05Z"),
			string(metricsJSON),
			string(labelsJSON),
		})
	}
}

// GetFoodLog implements generated.ServerInterface.
func (g *ApiState) GetFoodLog(w http.ResponseWriter, r *http.Request, itemId string) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	// Parse UUID
	id, err := uuid.Parse(itemId)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid itemId"})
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

	resp := generated.FoodLogEntry{
		Id:     entry.ID.String(),
		Name:   entry.Name,
		Labels: entry.Labels,
		Time: generated.TimeRange{
			Start: entry.TimeStart,
			End:   entry.TimeEnd,
		},
		Metrics: entry.Metrics,
	}
	writeJSON(w, http.StatusOK, resp)
}

// PurgeFoodLogs implements generated.ServerInterface.
func (g *ApiState) PurgeFoodLogs(w http.ResponseWriter, r *http.Request) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	// Delete all entries
	err = g.Storage.PurgeFoodLogEntries(r.Context(), userId)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// UpdateFoodLog implements generated.ServerInterface.
func (g *ApiState) UpdateFoodLog(w http.ResponseWriter, r *http.Request, itemId string) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	var req generated.EditFoodLogEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid request body"})
		return
	}

	id, err := uuid.Parse(itemId)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid itemId"})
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

	resp := generated.FoodLogEntry{
		Id:     id.String(),
		Name:   name,
		Labels: labels,
		Time: generated.TimeRange{
			Start: tsStart,
			End:   tsEnd,
		},
		Metrics: metrics,
	}
	writeJSON(w, http.StatusOK, resp)
}
