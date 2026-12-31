package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/rs/zerolog/log"
)

func (srvst *ApiState) ListUserApiKeys(w http.ResponseWriter, r *http.Request) {
	userId, ok := requireUserId(w, r)
	if !ok {
		return
	}

	keys, err := srvst.ApiKeys.ListApiKeys(r.Context(), userId)
	if err != nil {
		writeApiKeysError(w, err)
		return
	}
	resp := make([]generated.ApiKey, 0, len(keys))
	for _, k := range keys {
		resp = append(resp, generated.ApiKey{
			Id:        k.Id.String(),
			Label:     k.Label,
			CreatedAt: k.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}

func (srvst *ApiState) CreateUserApiKey(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("content-type") == "application/x-www-form-urlencoded" {
		srvst.handleCreateApiKeyForm(w, r)
		return
	}

	userId, ok := requireUserId(w, r)
	if !ok {
		return
	}

	var req generated.NewApiKey
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid request body"})
		return
	}

	created, err := srvst.ApiKeys.CreateApiKey(r.Context(), userId, req.Label)
	if err != nil {
		writeApiKeysError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, generated.CreatedApiKey{
		Id:     created.Id.String(),
		Label:  created.Label,
		Secret: created.Secret,
	})
}

func (srvst *ApiState) DeleteUserApiKey(w http.ResponseWriter, r *http.Request, id string) {
	if r.Header.Get("HX-Request") != "" {
		srvst.handleDeleteApiKeyForm(w, r, id)
		return
	}

	userId, ok := requireUserId(w, r)
	if !ok {
		return
	}

	keyId, err := uuid.Parse(id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: "Invalid id"})
		return
	}

	if err := srvst.ApiKeys.DeleteApiKey(r.Context(), userId, keyId); err != nil {
		writeApiKeysError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func requireUserId(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, err := auth.GetUserId(r)
	if err != nil {
		log.Error().Msg("protected apikeys handler reached without an authenticated user")
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: "internal server error"})
		return "", false
	}
	return *userID, true
}

func writeApiKeysError(w http.ResponseWriter, err error) {
	status, message := apiKeyError(err)
	writeJSON(w, status, generated.Error{Code: int32(status), Message: message})
}

func apiKeyError(err error) (int, string) {
	switch {
	case errors.Is(err, apikeys.ErrDisabled):
		return http.StatusBadRequest, "API keys are not enabled"
	case errors.Is(err, apikeys.ErrInvalidLabel):
		return http.StatusBadRequest, "API key label is required"
	case errors.Is(err, apikeys.ErrNotAlphaTester):
		return http.StatusPaymentRequired, "API key creation is limited to alpha testers"
	case errors.Is(err, apikeys.ErrNotFound):
		return http.StatusNotFound, "API key not found"
	default:
		log.Error().Err(err).Msg("unexpected api keys error")
		return http.StatusInternalServerError, "something went wrong"
	}
}
