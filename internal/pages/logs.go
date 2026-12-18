package pages

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

func (sts *PagesState) handleTutorialLog(w http.ResponseWriter, r *http.Request) {
	userIdPtr, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	userId := *userIdPtr

	_ = r.ParseForm()
	name := r.PostForm.Get("name")
	dateStr := r.PostForm.Get("date")
	timeStr := r.PostForm.Get("time")
	durationStr := r.PostForm.Get("duration")

	if name == "" {
		http.Redirect(w, r, "/logs?tutorialStep=2", http.StatusSeeOther)
		return
	}

	startTime, _ := time.Parse("2006-01-02T15:04", dateStr+"T"+timeStr)
	duration := 1
	if d, err := strconv.Atoi(durationStr); err == nil {
		duration = d
	}
	endTime := startTime.Add(time.Duration(duration) * time.Minute)

	user_id, err := auth.GetUserId(r)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	metricsConfig, err := sts.Metrics.GetUserMetrics(r.Context(), *user_id)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	metrics := make(map[string]float64)
	for key := range *metricsConfig {
		if val := r.PostForm.Get("metric_" + key); val != "" {
			var f float64
			if _, err := fmt.Sscanf(val, "%f", &f); err == nil {
				metrics[key] = float64(f)
			}
		}
	}

	_, err = sts.Storage.CreateFoodLogEntry(r.Context(), types.CreateFoodLogEntryParams{
		UserID:    userId,
		Name:      name,
		Labels:    []string{},
		TimeStart: startTime,
		TimeEnd:   endTime,
		Metrics:   metrics,
	})
	if err != nil {
		http.Redirect(w, r, "/logs?tutorialStep=2", http.StatusSeeOther)
		return
	}

	http.Redirect(w, r, "/logs?tutorialStep=3", http.StatusSeeOther)
}
