package pages

import (
	"net/http"
	"strings"

	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/metrics"
)

func (sts *PagesState) handleSaveMetrics(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	key := r.PostForm.Get("key")
	label := r.PostForm.Get("label")
	tutorialMode := r.URL.Query().Get("tutorial") == "1"

	if key == "" || label == "" {
		if !tutorialMode {
			w.Header().Set("HX-Redirect", "/config")
		}
		sts.handleConfig(w, r)
		return
	}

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

	if cfg, exists := metrics[key]; exists {
		cfg.Label = label
		metrics[key] = cfg
	}

	sts.Metrics.UpdateUserMetrics(r.Context(), *user_id, metrics)
	if !tutorialMode {
		w.Header().Set("HX-Redirect", "/config")
	}
	sts.handleConfig(w, r)
}

func (sts *PagesState) handleCreateMetric(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	newMetricLabel := r.PostForm.Get("new_metric")
	tutorialMode := r.URL.Query().Get("tutorial") == "1"

	if newMetricLabel == "" {
		if !tutorialMode {
			w.Header().Set("HX-Redirect", "/config")
		}
		sts.handleConfig(w, r)
		return
	}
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

	metri := *metricsPrt

	key := strings.ToLower(strings.ReplaceAll(newMetricLabel, " ", "_"))

	maxPriority := 0
	for _, m := range metri {
		if m.Priority > maxPriority {
			maxPriority = m.Priority
		}
	}

	metri[key] = metrics.MetricConfig{
		Label:    newMetricLabel,
		Priority: maxPriority + 1,
	}

	sts.Metrics.UpdateUserMetrics(r.Context(), *user_id, metri)
	if !tutorialMode {
		w.Header().Set("HX-Redirect", "/config")
	}
	sts.handleConfig(w, r)
}

func (sts *PagesState) handleDeleteMetric(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	tutorialMode := r.URL.Query().Get("tutorial") == "1"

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

	delete(metrics, key)

	sts.Metrics.UpdateUserMetrics(r.Context(), *user_id, metrics)
	if !tutorialMode {
		w.Header().Set("HX-Redirect", "/config")
	}
	sts.handleConfig(w, r)
}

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