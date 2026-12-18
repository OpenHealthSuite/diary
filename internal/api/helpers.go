package api

import (
	"net/http"
	"time"

	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/rs/zerolog/log"
)

func (sts *ApiState) renderHTML(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if err := sts.tmpl.ExecuteTemplate(w, name, data); err != nil {
		log.Error().Err(err).Str("template", name).Msg("template rendering failed")
	}
}

func parseDateTimeParam(r *http.Request, param string, defaultVal time.Time) time.Time {
	dateStr := r.URL.Query().Get(param)
	if dateStr == "" {
		return defaultVal
	}
	parsed, err := time.Parse("2006-01-02T15:04:05", dateStr)
	if err != nil {
		return defaultVal
	}
	return parsed
}

func totalTopMetrics(topMetric *metrics.TopMetric, logs []foodlogs.UserFoodLog) float64 {
	var topMetricTotal float64 = 0
	if topMetric != nil {
		for _, log := range logs {
			if val, ok := log.Metrics[topMetric.Key]; ok {
				topMetricTotal += val
			}
		}
	}
	return topMetricTotal
}
