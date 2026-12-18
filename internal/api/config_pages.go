package api

import (
	"net/http"

	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/auth"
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

	srvst.renderHTML(w, "pages/config", data)
}