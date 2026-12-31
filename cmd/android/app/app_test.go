package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/openhealthsuite/diary/internal/storage"
)

func newTestState(t *testing.T) *State {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "diary.sqlite")
	stg, err := storage.NewStorage(&config.ServerConfiguration{SqliteFile: dbPath})
	if err != nil {
		t.Fatal(err)
	}
	lgs, err := foodlogs.NewFoodLogService(stg)
	if err != nil {
		t.Fatal(err)
	}
	mtr, err := metrics.NewMetricsProvider(stg)
	if err != nil {
		t.Fatal(err)
	}
	st, err := New("test-user", lgs, mtr, filepath.Join(t.TempDir(), "server-config"), ServerConfig{})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func utcDay(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestLoadOrCreateIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity")

	id, err := LoadOrCreateIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(id); err != nil {
		t.Fatalf("identity is not a uuid: %v", err)
	}

	again, err := LoadOrCreateIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if again != id {
		t.Fatalf("identity changed across launches: %s != %s", again, id)
	}

	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	repaired, err := LoadOrCreateIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if repaired == id {
		t.Fatal("corrupt identity was not replaced")
	}
	if _, err := uuid.Parse(repaired); err != nil {
		t.Fatalf("repaired identity is not a uuid: %v", err)
	}
}

func TestDayNavigationAndCreate(t *testing.T) {
	st := newTestState(t)
	ctx := context.Background()

	jan15 := utcDay(2026, time.January, 15)
	if err := st.SetDay(jan15); err != nil {
		t.Fatal(err)
	}

	st.OpenAddLog()
	seed := st.AddLogSeed()
	if seed.Date != "2026-01-15" {
		t.Fatalf("add seed date = %q, want 2026-01-15", seed.Date)
	}
	if _, ok := seed.Metrics["calories"]; !ok {
		t.Fatal("add seed should include default metric calories")
	}
	seed.Name = "Breakfast"
	if err := st.SubmitLogForm(ctx, seed); err != nil {
		t.Fatal(err)
	}
	if st.Modal != ModalNone {
		t.Fatal("modal should close after successful submit")
	}
	if len(st.Logs) != 1 || st.Logs[0].Name != "Breakfast" {
		t.Fatalf("logs after create = %+v", st.Logs)
	}

	if err := st.ShiftDay(5); err != nil {
		t.Fatal(err)
	}
	if len(st.Logs) != 0 {
		t.Fatalf("jan 20 should be empty, got %+v", st.Logs)
	}

	st.OpenAddLog()
	seed = st.AddLogSeed()
	seed.Date = "2026-01-15"
	seed.Name = "Snack"
	if err := st.SubmitLogForm(ctx, seed); err != nil {
		t.Fatal(err)
	}
	if got := st.CurrentDay.Format("2006-01-02"); got != "2026-01-15" {
		t.Fatalf("current day should follow the form date, got %v", got)
	}
	if len(st.Logs) != 2 {
		t.Fatalf("logs on jan 15 = %+v, want 2", st.Logs)
	}

	if err := st.ShiftDay(-6); err != nil {
		t.Fatal(err)
	}
	if len(st.Logs) != 0 {
		t.Fatalf("jan 9 should be empty, got %+v", st.Logs)
	}
	if err := st.ShiftDay(6); err != nil {
		t.Fatal(err)
	}
	if len(st.Logs) != 2 {
		t.Fatalf("logs after navigating back = %+v, want 2", st.Logs)
	}
}

func TestLogFormValidation(t *testing.T) {
	st := newTestState(t)
	ctx := context.Background()

	if err := st.SetDay(utcDay(2026, time.March, 1)); err != nil {
		t.Fatal(err)
	}

	st.OpenAddLog()
	bad := st.AddLogSeed()
	bad.Name = ""
	bad.Date = "2026-3-1"
	bad.Time = "25:00"
	bad.Duration = "0"
	bad.Metrics["calories"] = "1000000"
	if err := st.SubmitLogForm(ctx, bad); err != nil {
		t.Fatal(err)
	}
	if st.Modal != ModalAddLog {
		t.Fatal("invalid submit should keep the modal open")
	}
	for _, key := range []string{"name", "date", "time", "duration", "metric_calories"} {
		if st.FormErrors[key] == "" {
			t.Fatalf("missing validation error for %q (errors: %v)", key, st.FormErrors)
		}
	}
	if len(st.Logs) != 0 {
		t.Fatal("invalid submit should not create a log")
	}

	good := st.AddLogSeed()
	good.Name = "Lunch"
	if err := st.SubmitLogForm(ctx, good); err != nil {
		t.Fatal(err)
	}
	if st.Modal != ModalNone {
		t.Fatal("valid submit should close the modal")
	}
	if len(st.FormErrors) != 0 {
		t.Fatalf("form errors should clear on success: %v", st.FormErrors)
	}
}

func TestEditUpdateAndDelete(t *testing.T) {
	st := newTestState(t)
	ctx := context.Background()

	d := utcDay(2026, time.April, 10)
	if err := st.SetDay(d); err != nil {
		t.Fatal(err)
	}

	start := time.Date(2026, time.April, 10, 8, 0, 0, 0, time.UTC)
	id, err := st.logs.CreateLog(ctx, "test-user", foodlogs.UserFoodLog{
		Name:      "Old name",
		Labels:    []string{"tag1"},
		TimeStart: start,
		TimeEnd:   start.Add(45 * time.Minute),
		Metrics:   map[string]float64{"calories": 120},
	})
	if err != nil {
		t.Fatal(err)
	}

	st.OpenEditLog(id)
	seed, err := st.EditLogSeed(id)
	if err != nil {
		t.Fatal(err)
	}
	if seed.Name != "Old name" {
		t.Fatalf("edit seed name = %q", seed.Name)
	}
	if seed.Duration != "45" {
		t.Fatalf("edit seed duration = %q, want 45", seed.Duration)
	}
	if seed.Metrics["calories"] != "120" {
		t.Fatalf("edit seed calories = %q, want 120", seed.Metrics["calories"])
	}

	seed.Name = "New name"
	seed.Metrics["calories"] = "200"
	if err := st.SubmitLogForm(ctx, seed); err != nil {
		t.Fatal(err)
	}

	entry, err := st.FindLog(id)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Name != "New name" {
		t.Fatalf("name after update = %q", entry.Name)
	}
	if entry.Metrics["calories"] != 200 {
		t.Fatalf("calories after update = %v", entry.Metrics["calories"])
	}
	if len(entry.Labels) != 0 {
		t.Fatalf("update should reset labels, got %v", entry.Labels)
	}
	if !entry.TimeEnd.Equal(start.Add(45 * time.Minute)) {
		t.Fatalf("time end after update = %v", entry.TimeEnd)
	}

	if err := st.DeleteLog(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FindLog(id); !errors.Is(err, foodlogs.ErrDeleted) {
		t.Fatalf("want ErrDeleted after delete, got %v", err)
	}
	if len(st.Logs) != 0 {
		t.Fatalf("deleted log should disappear from the day, got %+v", st.Logs)
	}
}

func TestEditSeedClampsShortDuration(t *testing.T) {
	st := newTestState(t)
	ctx := context.Background()

	start := time.Date(2026, time.May, 1, 8, 0, 0, 0, time.UTC)
	id, err := st.logs.CreateLog(ctx, "test-user", foodlogs.UserFoodLog{
		Name:      "Quick",
		Labels:    []string{},
		TimeStart: start,
		TimeEnd:   start.Add(30 * time.Second),
		Metrics:   map[string]float64{},
	})
	if err != nil {
		t.Fatal(err)
	}

	seed, err := st.EditLogSeed(id)
	if err != nil {
		t.Fatal(err)
	}
	if seed.Duration != "1" {
		t.Fatalf("edit seed duration = %q, want 1", seed.Duration)
	}
}

func TestMetricsConfigAndTopMetric(t *testing.T) {
	st := newTestState(t)
	ctx := context.Background()

	if st.TopMetric == nil || st.TopMetric.Key != "calories" {
		t.Fatalf("default top metric = %+v, want calories", st.TopMetric)
	}
	if _, ok := st.MetricConfig["calories"]; !ok {
		t.Fatal("default metrics should include calories")
	}

	if err := st.CreateMetric(ctx, "Dark Meat"); err != nil {
		t.Fatal(err)
	}
	cfg, ok := st.MetricConfig["dark_meat"]
	if !ok {
		t.Fatalf("metric key derivation failed: %+v", st.MetricConfig)
	}
	if cfg.Label != "Dark Meat" {
		t.Fatalf("metric label = %q", cfg.Label)
	}
	if st.TopMetric.Key != "calories" {
		t.Fatal("top metric should stay the lowest priority metric")
	}

	if err := st.UpdateMetricLabel(ctx, "dark_meat", "Dark-meat"); err != nil {
		t.Fatal(err)
	}
	if st.MetricConfig["dark_meat"].Label != "Dark-meat" {
		t.Fatalf("label after update = %q", st.MetricConfig["dark_meat"].Label)
	}

	if err := st.DeleteMetric(ctx, "dark_meat"); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.MetricConfig["dark_meat"]; ok {
		t.Fatal("deleted metric should be gone")
	}
}

func TestTopMetricTotal(t *testing.T) {
	st := newTestState(t)
	ctx := context.Background()

	if err := st.SetDay(utcDay(2026, time.June, 1)); err != nil {
		t.Fatal(err)
	}

	st.OpenAddLog()
	first := st.AddLogSeed()
	first.Name = "A"
	first.Metrics["calories"] = "5"
	if err := st.SubmitLogForm(ctx, first); err != nil {
		t.Fatal(err)
	}

	st.OpenAddLog()
	second := st.AddLogSeed()
	second.Name = "B"
	second.Metrics["calories"] = "7.5"
	if err := st.SubmitLogForm(ctx, second); err != nil {
		t.Fatal(err)
	}

	if st.TopMetricTotal != 12.5 {
		t.Fatalf("top metric total = %v, want 12.5", st.TopMetricTotal)
	}
}

func TestUpdateOmitsEmptyMetricFields(t *testing.T) {
	st := newTestState(t)
	ctx := context.Background()

	if err := st.CreateMetric(ctx, "Sugar"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDay(utcDay(2026, time.July, 1)); err != nil {
		t.Fatal(err)
	}

	st.OpenAddLog()
	seed := st.AddLogSeed()
	seed.Name = "Cake"
	seed.Metrics["calories"] = "10"
	seed.Metrics["sugar"] = "3"
	if err := st.SubmitLogForm(ctx, seed); err != nil {
		t.Fatal(err)
	}
	if len(st.Logs) != 1 {
		t.Fatalf("logs = %+v, want 1", st.Logs)
	}
	id := st.Logs[0].ID

	st.OpenEditLog(id)
	seed, err := st.EditLogSeed(id)
	if err != nil {
		t.Fatal(err)
	}
	if seed.Metrics["sugar"] != "3" {
		t.Fatalf("edit seed sugar = %q, want 3", seed.Metrics["sugar"])
	}
	seed.Metrics["sugar"] = ""
	if err := st.SubmitLogForm(ctx, seed); err != nil {
		t.Fatal(err)
	}

	entry, err := st.FindLog(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := entry.Metrics["sugar"]; ok {
		t.Fatal("cleared metric field should be omitted on update")
	}
	if entry.Metrics["calories"] != 10 {
		t.Fatalf("calories after update = %v, want 10", entry.Metrics["calories"])
	}
}
