package app

import (
	"context"
	"strconv"
	"time"

	"github.com/openhealthsuite/diary/cmd/android/app/service"
)

func (s *State) refresh(ctx context.Context) error {
	cfg, err := s.svc.GetUserMetrics(ctx, s.userID)
	if err != nil {
		return err
	}
	s.MetricConfig = *cfg
	s.TopMetric = s.svc.GetTopMetric(s.MetricConfig)

	logs, err := s.svc.GetLogsForDate(ctx, s.userID, s.CurrentDay)
	if err != nil {
		return err
	}
	s.Logs = logs

	total := 0.0
	if s.TopMetric != nil {
		for _, l := range logs {
			total += l.Metrics[s.TopMetric.Key]
		}
	}
	s.TopMetricTotal = total
	s.Version++
	return nil
}

func (s *State) commit(ctx context.Context, write func() error) error {
	if err := write(); err != nil {
		return err
	}
	return s.refresh(ctx)
}

func (s *State) ShiftDay(days int) error {
	s.CurrentDay = s.CurrentDay.AddDate(0, 0, days)
	return s.refresh(context.Background())
}

func (s *State) SetDay(day time.Time) error {
	s.CurrentDay = day
	return s.refresh(context.Background())
}

func (s *State) FindLog(id string) (*service.UserFoodLog, error) {
	return s.svc.GetLog(context.Background(), s.userID, id)
}

func (s *State) EditLogSeed(id string) (LogFormData, error) {
	entry, err := s.FindLog(id)
	if err != nil {
		return LogFormData{}, err
	}
	duration := int(entry.TimeEnd.Sub(entry.TimeStart).Minutes())
	if duration < 1 {
		duration = 1
	}
	seed := LogFormData{
		Date:     entry.TimeStart.Format("2006-01-02"),
		Time:     entry.TimeStart.Format("15:04"),
		Name:     entry.Name,
		Duration: strconv.Itoa(duration),
		Metrics:  map[string]string{},
	}
	for key := range s.MetricConfig {
		seed.Metrics[key] = strconv.FormatFloat(entry.Metrics[key], 'f', -1, 64)
	}
	return seed, nil
}

func (s *State) SubmitLogForm(ctx context.Context, data LogFormData) error {
	errs := ValidateLogForm(data, s.MetricKeys())
	if len(errs) > 0 {
		s.FormErrors = errs
		return nil
	}

	start, err := time.Parse("2006-01-02T15:04", data.Date+"T"+data.Time)
	if err != nil {
		s.FormErrors = map[string]string{"time": "Not a real time"}
		return nil
	}
	duration, _ := strconv.Atoi(data.Duration)
	end := start.Add(time.Duration(duration) * time.Minute)

	values := map[string]float64{}
	for key := range s.MetricConfig {
		if v := data.Metrics[key]; v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				continue
			}
			values[key] = f
		}
	}

	if s.Modal == ModalEditLog {
		empty := []string{}
		err = s.svc.UpdateLog(ctx, s.userID, s.EditLogID, service.UserFoodLogUpdate{
			Name:      &data.Name,
			Labels:    &empty,
			TimeStart: &start,
			TimeEnd:   &end,
			Metrics:   &values,
		})
	} else {
		_, err = s.svc.CreateLog(ctx, s.userID, service.UserFoodLog{
			Name:      data.Name,
			Labels:    []string{},
			TimeStart: start,
			TimeEnd:   end,
			Metrics:   values,
		})
	}
	if err != nil {
		return err
	}

	s.Modal = ModalNone
	s.EditLogID = ""
	s.FormErrors = map[string]string{}
	s.CurrentDay = start
	return s.refresh(ctx)
}

func (s *State) DeleteLog(ctx context.Context, id string) error {
	entry, err := s.FindLog(id)
	if err != nil {
		return err
	}
	if err := s.svc.DeleteLog(ctx, s.userID, id); err != nil {
		return err
	}
	s.Modal = ModalNone
	s.EditLogID = ""
	s.FormErrors = map[string]string{}
	s.CurrentDay = entry.TimeStart
	return s.refresh(ctx)
}

func (s *State) CreateMetric(ctx context.Context, label string) error {
	return s.commit(ctx, func() error {
		return s.svc.CreateMetric(ctx, s.userID, label)
	})
}

func (s *State) UpdateMetricLabel(ctx context.Context, key, label string) error {
	return s.commit(ctx, func() error {
		return s.svc.UpdateMetricLabel(ctx, s.userID, key, label)
	})
}

func (s *State) DeleteMetric(ctx context.Context, key string) error {
	return s.commit(ctx, func() error {
		return s.svc.DeleteMetric(ctx, s.userID, key)
	})
}
