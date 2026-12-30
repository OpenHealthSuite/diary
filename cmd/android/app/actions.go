package app

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/openhealthsuite/diary/internal/foodlogs"
)

var (
	datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	timePattern = regexp.MustCompile(`^\d{2}:\d{2}$`)
)

type LogFormData struct {
	Date     string
	Time     string
	Name     string
	Metrics  map[string]string
	Duration string
}

func (s *State) OpenAddLog() {
	s.Modal = ModalAddLog
	s.EditLogID = ""
	s.FormErrors = map[string]string{}
}

func (s *State) OpenEditLog(id string) {
	s.Modal = ModalEditLog
	s.EditLogID = id
	s.FormErrors = map[string]string{}
}

func (s *State) CloseModal() {
	s.Modal = ModalNone
	s.EditLogID = ""
	s.FormErrors = map[string]string{}
}

func (s *State) FindLog(id string) (*foodlogs.UserFoodLog, error) {
	return s.logs.GetLog(context.Background(), s.userID, id)
}

func (s *State) AddLogSeed() LogFormData {
	seed := LogFormData{
		Date:     s.CurrentDay.Format("2006-01-02"),
		Time:     time.Now().Format("15:04"),
		Duration: "1",
		Metrics:  map[string]string{},
	}
	for key := range s.MetricConfig {
		seed.Metrics[key] = "0"
	}
	return seed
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
		err = s.logs.UpdateLog(ctx, s.userID, s.EditLogID, foodlogs.UserFoodLogUpdate{
			Name:      &data.Name,
			Labels:    &empty,
			TimeStart: &start,
			TimeEnd:   &end,
			Metrics:   &values,
		})
	} else {
		_, err = s.logs.CreateLog(ctx, s.userID, foodlogs.UserFoodLog{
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
	if err := s.logs.DeleteLog(ctx, s.userID, id); err != nil {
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
		return s.metrics.CreateMetric(ctx, s.userID, label)
	})
}

func (s *State) UpdateMetricLabel(ctx context.Context, key, label string) error {
	return s.commit(ctx, func() error {
		return s.metrics.UpdateMetricLabel(ctx, s.userID, key, label)
	})
}

func (s *State) DeleteMetric(ctx context.Context, key string) error {
	return s.commit(ctx, func() error {
		return s.metrics.DeleteMetric(ctx, s.userID, key)
	})
}

func ValidateLogForm(data LogFormData, metricKeys []string) map[string]string {
	errs := map[string]string{}

	if strings.TrimSpace(data.Name) == "" {
		errs["name"] = "Name is required"
	}
	if !datePattern.MatchString(data.Date) {
		errs["date"] = "Use the format YYYY-MM-DD"
	} else if _, err := time.Parse("2006-01-02", data.Date); err != nil {
		errs["date"] = "Not a real date"
	}
	if !timePattern.MatchString(data.Time) {
		errs["time"] = "Use the format HH:MM"
	} else if _, err := time.Parse("15:04", data.Time); err != nil {
		errs["time"] = "Not a real time"
	}

	for _, key := range metricKeys {
		v := data.Metrics[key]
		if v == "" {
			continue
		}
		f, err := strconv.ParseFloat(v, 64)
		switch {
		case err != nil:
			errs["metric_"+key] = "Enter a number"
		case f < 0 || f > 999999:
			errs["metric_"+key] = "Enter a value from 0 to 999999"
		}
	}

	if data.Duration == "" {
		errs["duration"] = "Duration is required"
	} else if n, err := strconv.Atoi(data.Duration); err != nil || n < 1 {
		errs["duration"] = "Enter whole minutes of 1 or more"
	}

	return errs
}
