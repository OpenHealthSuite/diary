package api

import (
	"encoding/csv"
	"encoding/json"
	"net/http"

	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/auth"
)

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
