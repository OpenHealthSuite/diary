package pages

import (
	"net/http"

	"github.com/openhealthsuite/diary/internal/auth"
)

func (sts *PagesState) handlePurgePage(w http.ResponseWriter, r *http.Request) {
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metricsPrt, err := sts.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	metrics := *metricsPrt

	data := map[string]any{
		"CurrentPath":    "/config",
		"Metrics":        metrics,
		"LogoutEndpoint": sts.Config.SignoutEndpoint,
		"PurgeModal":     true,
	}

	sts.renderHTML(w, "pages/config", data)
}

func (sts *PagesState) handlePurgeLogs(w http.ResponseWriter, r *http.Request) {
	userIdPtr, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	userId := *userIdPtr

	err = sts.Storage.PurgeFoodLogEntries(r.Context(), userId)
	if err != nil {
		writeText(w, http.StatusInternalServerError, "Failed to purge logs")
		return
	}

	w.Header().Set("HX-Redirect", "/config")
	sts.handleConfig(w, r)
}

func (sts *PagesState) handleUploadPage(w http.ResponseWriter, r *http.Request) {
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metricsPrt, err := sts.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	metrics := *metricsPrt

	data := map[string]any{
		"CurrentPath":    "/config",
		"Metrics":        metrics,
		"LogoutEndpoint": sts.Config.SignoutEndpoint,
		"UploadModal":    true,
	}

	sts.renderHTML(w, "pages/config", data)
}