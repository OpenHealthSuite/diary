package api

import (
	"net/http"
	"time"

	"github.com/openhealthsuite/diary/internal/auth"
)

// ViewReports implements [generated.ServerInterface].
func (srvst *ApiState) ViewReports(w http.ResponseWriter, r *http.Request) {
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
	topMetric := srvst.Metrics.GetTopMetric(*metrics)

	data := map[string]any{
		"CurrentPath":   "/reports",
		"Metrics":       *metrics,
		"TopMetric":     topMetric,
		"ThirtyDaysAgo": time.Now().Add((time.Hour * 24 * 29) * -1).Format("2006-01-02"),
	}

	srvst.renderHTML(w, "pages/reports", data)
}
