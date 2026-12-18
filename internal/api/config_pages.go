package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

// ViewConfig implements [generated.ServerInterface].
func (srvst *ApiState) ViewConfig(w http.ResponseWriter, r *http.Request, params generated.ViewConfigParams) {
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metrics, err := srvst.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	tutorialMode := r.URL.Query().Get("tutorial") == "1"

	data := map[string]any{
		"CurrentPath":    "/config",
		"Metrics":        *metrics,
		"LogoutEndpoint": srvst.Config.SignoutEndpoint,
		"TutorialMode":   tutorialMode,
	}

	if params.Modal != nil {
		switch *params.Modal {
		case generated.Purge:
			data["PurgeModal"] = true
		case generated.Upload:
			data["UploadModal"] = true
		}
	}

	srvst.renderHTML(w, "pages/config", data)
}

// GetUserConfig implements [generated.ServerInterface].
func (srvst *ApiState) GetUserConfig(w http.ResponseWriter, r *http.Request, configId string) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	// "metrics" is a known config key: browsers get the config page,
	// JSON clients get the raw item.
	if configId == "metrics" && r.Header.Get("accept") != "application/json" {
		srvst.ViewConfig(w, r, generated.ViewConfigParams{})
		return
	}

	cfg, err := srvst.Storage.GetUserConfig(r.Context(), types.GetUserConfigParams{
		UserID: userId,
		ID:     configId,
	})
	if err != nil {
		writeJSON(w, http.StatusNotFound, generated.Error{Code: 404, Message: "Config not found"})
		return
	}

	// Unmarshal config_value (JSONB) to ConfigurationValue
	var val generated.ConfigurationValue
	_ = val.UnmarshalJSON(cfg.ConfigValue)
	resp := generated.Configuration{
		Id:    cfg.ID,
		Value: val,
	}
	writeJSON(w, http.StatusOK, resp)
}

// StoreUserConfig implements [generated.ServerInterface].
func (srvst *ApiState) StoreUserConfig(w http.ResponseWriter, r *http.Request, configId string, params generated.StoreUserConfigParams) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	// Form posts from the config UI carry the known "metrics" key's form
	// handling instead of storing raw JSON; unknown keys get the JSON 404.
	if r.Header.Get("content-type") == "application/x-www-form-urlencoded" {
		if configId == "metrics" {
			srvst.handleSaveMetrics(w, r)
			return
		}
		writeJSON(w, http.StatusNotFound, generated.Error{Code: 404, Message: "Config not found"})
		return
	}

	var val generated.ConfigurationValue
	if err := json.NewDecoder(r.Body).Decode(&val); err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid request body"})
		return
	}
	raw, _ := val.MarshalJSON()
	err = srvst.Storage.StoreUserConfig(r.Context(), types.StoreUserConfigParams{
		UserID:      userId,
		ID:          configId,
		ConfigValue: raw,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (srvst *ApiState) handleSaveMetrics(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	key := r.PostForm.Get("key")
	label := r.PostForm.Get("label")
	tutorialMode := r.URL.Query().Get("tutorial") == "1"

	if key == "" || label == "" {
		if !tutorialMode {
			w.Header().Set("HX-Redirect", "/config")
		}
		srvst.ViewConfig(w, r, generated.ViewConfigParams{})
		return
	}

	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metricsPrt, err := srvst.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	metrics := *metricsPrt

	if cfg, exists := metrics[key]; exists {
		cfg.Label = label
		metrics[key] = cfg
	}

	srvst.Metrics.UpdateUserMetrics(r.Context(), *user_id, metrics)
	if !tutorialMode {
		w.Header().Set("HX-Redirect", "/config")
	}
	srvst.ViewConfig(w, r, generated.ViewConfigParams{})
}

// CreateConfigItem implements [generated.ServerInterface].
func (srvst *ApiState) CreateConfigItem(w http.ResponseWriter, r *http.Request, configId string, params generated.CreateConfigItemParams) {
	// Only the known "metrics" key handles form creation; anything else
	// gets the JSON 404 the config API returns for unknown keys.
	if configId != "metrics" || r.Header.Get("content-type") != "application/x-www-form-urlencoded" {
		writeJSON(w, http.StatusNotFound, generated.Error{Code: 404, Message: "Config not found"})
		return
	}

	srvst.handleCreateMetric(w, r)
}

func (srvst *ApiState) handleCreateMetric(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	newMetricLabel := r.PostForm.Get("new_metric")
	tutorialMode := r.URL.Query().Get("tutorial") == "1"

	if newMetricLabel == "" {
		if !tutorialMode {
			w.Header().Set("HX-Redirect", "/config")
		}
		srvst.ViewConfig(w, r, generated.ViewConfigParams{})
		return
	}
	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metricsPrt, err := srvst.Metrics.GetUserMetrics(r.Context(), *user_id)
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

	srvst.Metrics.UpdateUserMetrics(r.Context(), *user_id, metri)
	if !tutorialMode {
		w.Header().Set("HX-Redirect", "/config")
	}
	srvst.ViewConfig(w, r, generated.ViewConfigParams{})
}

// DeleteConfigItem implements [generated.ServerInterface].
func (srvst *ApiState) DeleteConfigItem(w http.ResponseWriter, r *http.Request, configId string, key string, params generated.DeleteConfigItemParams) {
	// Only the known "metrics" key handles form deletion; anything else
	// gets the JSON 404 the config API returns for unknown keys.
	if configId != "metrics" {
		writeJSON(w, http.StatusNotFound, generated.Error{Code: 404, Message: "Config not found"})
		return
	}

	srvst.handleDeleteMetric(w, r)
}

func (srvst *ApiState) handleDeleteMetric(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	tutorialMode := r.URL.Query().Get("tutorial") == "1"

	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metricsPrt, err := srvst.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	metrics := *metricsPrt

	delete(metrics, key)

	srvst.Metrics.UpdateUserMetrics(r.Context(), *user_id, metrics)
	if !tutorialMode {
		w.Header().Set("HX-Redirect", "/config")
	}
	srvst.ViewConfig(w, r, generated.ViewConfigParams{})
}
