package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/auth"
)

// ListUserApiKeys implements [generated.ServerInterface].
func (srvst *ApiState) ListUserApiKeys(w http.ResponseWriter, r *http.Request) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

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

// CreateUserApiKey implements [generated.ServerInterface].
func (srvst *ApiState) CreateUserApiKey(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("content-type") == "application/x-www-form-urlencoded" {
		srvst.handleCreateApiKeyForm(w, r)
		return
	}

	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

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

// DeleteUserApiKey implements [generated.ServerInterface].
func (srvst *ApiState) DeleteUserApiKey(w http.ResponseWriter, r *http.Request, id string) {
	if r.Header.Get("HX-Request") != "" {
		srvst.handleDeleteApiKeyForm(w, r, id)
		return
	}

	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return
	}
	userId := *uidptr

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

func writeApiKeysError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, apikeys.ErrDisabled), errors.Is(err, apikeys.ErrInvalidLabel):
		writeJSON(w, http.StatusBadRequest, generated.Error{Code: 400, Message: apiKeysErrorText(err)})
	case errors.Is(err, apikeys.ErrNotAlphaTester):
		writeJSON(w, http.StatusPaymentRequired, generated.Error{Code: 402, Message: apiKeysErrorText(err)})
	case errors.Is(err, apikeys.ErrNotFound):
		writeJSON(w, http.StatusNotFound, generated.Error{Code: 404, Message: apiKeysErrorText(err)})
	default:
		writeJSON(w, http.StatusInternalServerError, generated.Error{Code: 500, Message: err.Error()})
	}
}

func apiKeysErrorText(err error) string {
	switch {
	case errors.Is(err, apikeys.ErrDisabled):
		return "API keys are not enabled"
	case errors.Is(err, apikeys.ErrInvalidLabel):
		return "API key label is required"
	case errors.Is(err, apikeys.ErrNotAlphaTester):
		return "API key creation is limited to alpha testers"
	case errors.Is(err, apikeys.ErrNotFound):
		return "API key not found"
	default:
		return err.Error()
	}
}
