package api

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/rs/zerolog/log"
)

// handleCreateApiKeyForm implements the browser form flow for [generated.ServerInterface] CreateUserApiKey.
func (srvst *ApiState) handleCreateApiKeyForm(w http.ResponseWriter, r *http.Request) {
	userId, ok := srvst.apiKeyFormUserId(w, r)
	if !ok {
		return
	}

	_ = r.ParseForm()
	created, err := srvst.ApiKeys.CreateApiKey(r.Context(), userId, r.PostForm.Get("label"))
	if err != nil {
		srvst.renderApiKeyBoxError(w, r, userId, err)
		return
	}
	srvst.renderApiKeyBox(w, r, userId, apiKeyBoxData{
		secretToExpose: created.Secret,
		newKeyId:       created.Id.String(),
	})
}

// handleDeleteApiKeyForm implements the browser form flow for [generated.ServerInterface] DeleteUserApiKey.
func (srvst *ApiState) handleDeleteApiKeyForm(w http.ResponseWriter, r *http.Request, id string) {
	userId, ok := srvst.apiKeyFormUserId(w, r)
	if !ok {
		return
	}

	keyId, err := uuid.Parse(id)
	if err != nil {
		srvst.renderApiKeyBoxError(w, r, userId, apikeys.ErrNotFound)
		return
	}

	if err := srvst.ApiKeys.DeleteApiKey(r.Context(), userId, keyId); err != nil {
		srvst.renderApiKeyBoxError(w, r, userId, err)
		return
	}
	srvst.renderApiKeyBox(w, r, userId, apiKeyBoxData{})
}

type apiKeyBoxData struct {
	secretToExpose string
	newKeyId       string
	apiKeysError   string
}

func (srvst *ApiState) renderApiKeyBox(w http.ResponseWriter, r *http.Request, userId string, expose apiKeyBoxData) {
	keys, err := srvst.ApiKeys.ListApiKeys(r.Context(), userId)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	srvst.writeApiKeyBox(w, keys, expose)
}

func (srvst *ApiState) renderApiKeyBoxError(w http.ResponseWriter, r *http.Request, userId string, err error) {
	if !srvst.ApiKeys.Enabled() {
		srvst.writeApiKeyBox(w, []apikeys.ApiKeySummary{}, apiKeyBoxData{apiKeysError: apiKeysErrorText(err)})
		return
	}
	srvst.renderApiKeyBox(w, r, userId, apiKeyBoxData{apiKeysError: apiKeysErrorText(err)})
}

func (srvst *ApiState) writeApiKeyBox(w http.ResponseWriter, keys []apikeys.ApiKeySummary, expose apiKeyBoxData) {
	data := map[string]any{
		"ApiKeys":        keys,
		"SecretToExpose": expose.secretToExpose,
		"NewKeyId":       expose.newKeyId,
		"ApiKeysError":   expose.apiKeysError,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if err := srvst.tmpl.ExecuteTemplate(w, "components/config/apikeys", data); err != nil {
		log.Error().Err(err).Str("template", "components/config/apikeys").Msg("template rendering failed")
	}
}

func (srvst *ApiState) apiKeyFormUserId(w http.ResponseWriter, r *http.Request) (string, bool) {
	uidptr, err := auth.GetUserId(r)
	if err != nil {
		writeJSON(w, http.StatusForbidden, generated.Error{Code: 403, Message: "Missing user identification"})
		return "", false
	}
	return *uidptr, true
}
