package app

import (
	"regexp"
	"strconv"
	"strings"
	"time"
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
