package api

import (
	"encoding/json"
	"net/http"

	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

// GetUserConfig implements generated.ServerInterface.
func (g *ApiState) GetUserConfig(w http.ResponseWriter, r *http.Request, configId string) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	cfg, err := g.Storage.GetUserConfig(r.Context(), types.GetUserConfigParams{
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

// StoreUserConfig implements generated.ServerInterface.
func (g *ApiState) StoreUserConfig(w http.ResponseWriter, r *http.Request, configId string) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

	var val generated.ConfigurationValue
	if err := json.NewDecoder(r.Body).Decode(&val); err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid request body"})
		return
	}
	raw, _ := val.MarshalJSON()
	err = g.Storage.StoreUserConfig(r.Context(), types.StoreUserConfigParams{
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