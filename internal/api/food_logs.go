package api

import (
	"io"
	"net/http"
	"os"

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

	export, err := g.FoodLogs.ExportLogs(r.Context(), userId)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}
	defer export.Close()
	defer os.Remove(export.Name())

	w.Header().Set("Content-Disposition", "attachment; filename=food_logs.csv")
	w.Header().Set("Content-Type", "text/csv")

	io.Copy(w, export)
}

// PurgeFoodLogs implements generated.ServerInterface.
func (g *ApiState) PurgeFoodLogs(w http.ResponseWriter, r *http.Request) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	err = g.FoodLogs.PurgeLogs(r.Context(), userId)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
