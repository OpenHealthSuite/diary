package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/storage"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

var (
	ErrNotFound = errors.New("food log entry not found")
	ErrDeleted  = errors.New("food log entry deleted")
)

type UserFoodLog struct {
	ID        string
	UserID    string
	Name      string
	Metrics   map[string]float64
	Labels    []string
	TimeStart time.Time
	TimeEnd   time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
}

type UserFoodLogUpdate struct {
	Name      *string
	Metrics   *map[string]float64
	Labels    *[]string
	TimeStart *time.Time
	TimeEnd   *time.Time
}

type MetricConfig struct {
	Label    string `json:"label"`
	Priority int    `json:"priority"`
}

type MetricsConfig map[string]MetricConfig

type TopMetric struct {
	Key   string
	Label string
}

var DefaultMetrics = MetricsConfig{
	"calories": {Label: "Calories", Priority: 0},
}

type Service interface {
	GetLogsForDate(ctx context.Context, userID string, date time.Time) ([]UserFoodLog, error)
	GetLog(ctx context.Context, userID string, id string) (*UserFoodLog, error)
	CreateLog(ctx context.Context, userID string, entry UserFoodLog) (string, error)
	UpdateLog(ctx context.Context, userID string, id string, update UserFoodLogUpdate) error
	DeleteLog(ctx context.Context, userID string, id string) error

	GetUserMetrics(ctx context.Context, userID string) (*MetricsConfig, error)
	CreateMetric(ctx context.Context, userID string, label string) error
	UpdateMetricLabel(ctx context.Context, userID string, key string, label string) error
	DeleteMetric(ctx context.Context, userID string, key string) error
	GetTopMetric(cfg MetricsConfig) *TopMetric
}

type localService struct {
	stg types.Storage
}

func New(dbPath string) (Service, error) {
	stg, err := storage.NewStorage(&config.ServerConfiguration{SqliteFile: dbPath})
	if err != nil {
		return nil, err
	}
	return NewWithStorage(stg)
}

func NewWithStorage(stg types.Storage) (Service, error) {
	return &localService{stg: stg}, nil
}

func (s *localService) GetLogsForDate(ctx context.Context, userID string, date time.Time) ([]UserFoodLog, error) {
	startDate := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	endDate := startDate.AddDate(0, 0, 1)

	entries, err := s.stg.QueryFoodLogEntries(ctx, types.QueryFoodLogEntriesParams{
		UserID:    userID,
		TimeStart: startDate,
		TimeEnd:   endDate,
	})
	if err != nil {
		return nil, err
	}

	var result []UserFoodLog
	for _, entry := range entries {
		result = append(result, fromStorage(entry))
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].TimeStart.Before(result[j].TimeStart)
	})
	return result, nil
}

func (s *localService) GetLog(ctx context.Context, userID string, id string) (*UserFoodLog, error) {
	entryID, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	entry, err := s.stg.GetFoodLogEntry(ctx, types.GetFoodLogEntryParams{
		UserID: userID,
		ID:     entryID,
	})
	if err != nil {
		return nil, mapStorageError(err)
	}
	if entry.DeletedAt != nil {
		return nil, ErrDeleted
	}
	converted := fromStorage(*entry)
	return &converted, nil
}

func (s *localService) CreateLog(ctx context.Context, userID string, entry UserFoodLog) (string, error) {
	id, err := s.stg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
		UserID:    userID,
		Name:      entry.Name,
		Labels:    entry.Labels,
		TimeStart: entry.TimeStart,
		TimeEnd:   entry.TimeEnd,
		Metrics:   entry.Metrics,
	})
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

func (s *localService) UpdateLog(ctx context.Context, userID string, id string, update UserFoodLogUpdate) error {
	entryID, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	entry, err := s.stg.GetFoodLogEntry(ctx, types.GetFoodLogEntryParams{
		UserID: userID,
		ID:     entryID,
	})
	if err != nil {
		return mapStorageError(err)
	}
	if entry.DeletedAt != nil {
		return ErrDeleted
	}

	name := entry.Name
	if update.Name != nil {
		name = *update.Name
	}
	labels := entry.Labels
	if update.Labels != nil {
		labels = *update.Labels
	}
	tsStart := entry.TimeStart
	if update.TimeStart != nil {
		tsStart = *update.TimeStart
	}
	tsEnd := entry.TimeEnd
	if update.TimeEnd != nil {
		tsEnd = *update.TimeEnd
	}
	metricValues := entry.Metrics
	if update.Metrics != nil {
		metricValues = *update.Metrics
	}

	if err := s.stg.UpdateFoodLogEntry(ctx, types.UpdateFoodLogEntryParams{
		UserID:    userID,
		ID:        entryID,
		Name:      name,
		Labels:    labels,
		TimeStart: tsStart,
		TimeEnd:   tsEnd,
		Metrics:   metricValues,
	}); err != nil {
		return mapStorageError(err)
	}
	return nil
}

func (s *localService) DeleteLog(ctx context.Context, userID string, id string) error {
	entryID, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	return s.stg.DeleteFoodLogEntry(ctx, types.DeleteFoodLogEntryParams{
		UserID: userID,
		ID:     entryID,
	})
}

func (s *localService) GetUserMetrics(ctx context.Context, userID string) (*MetricsConfig, error) {
	cfg, err := s.stg.GetUserConfig(ctx, types.GetUserConfigParams{
		UserID: userID,
		ID:     "metrics",
	})
	if err == types.ErrNotFound {
		return &DefaultMetrics, nil
	}
	if err != nil {
		return nil, err
	}

	var metrics MetricsConfig
	if err := json.Unmarshal(cfg.ConfigValue, &metrics); err != nil {
		log.Printf("error unmarshalling stored metrics: %v", err)
		return &DefaultMetrics, nil
	}
	return &metrics, nil
}

func (s *localService) CreateMetric(ctx context.Context, userID string, label string) error {
	metrics, err := s.GetUserMetrics(ctx, userID)
	if err != nil {
		return err
	}

	updated := copyMetrics(*metrics)

	key := strings.ToLower(strings.ReplaceAll(label, " ", "_"))

	maxPriority := 0
	for _, m := range updated {
		if m.Priority > maxPriority {
			maxPriority = m.Priority
		}
	}

	updated[key] = MetricConfig{
		Label:    label,
		Priority: maxPriority + 1,
	}

	return s.storeMetrics(ctx, userID, updated)
}

func (s *localService) UpdateMetricLabel(ctx context.Context, userID string, key string, label string) error {
	metrics, err := s.GetUserMetrics(ctx, userID)
	if err != nil {
		return err
	}

	updated := copyMetrics(*metrics)
	if cfg, exists := updated[key]; exists {
		cfg.Label = label
		updated[key] = cfg
		return s.storeMetrics(ctx, userID, updated)
	}
	return nil
}

func (s *localService) DeleteMetric(ctx context.Context, userID string, key string) error {
	metrics, err := s.GetUserMetrics(ctx, userID)
	if err != nil {
		return err
	}

	if _, exists := (*metrics)[key]; !exists {
		return nil
	}

	updated := copyMetrics(*metrics)
	delete(updated, key)
	return s.storeMetrics(ctx, userID, updated)
}

func (s *localService) storeMetrics(ctx context.Context, userID string, metrics MetricsConfig) error {
	data, err := json.Marshal(metrics)
	if err != nil {
		return err
	}
	return s.stg.StoreUserConfig(ctx, types.StoreUserConfigParams{
		UserID:      userID,
		ID:          "metrics",
		ConfigValue: data,
	})
}

func (s *localService) GetTopMetric(cfg MetricsConfig) *TopMetric {
	if len(cfg) == 0 {
		return nil
	}

	type kv struct {
		Key string
		Val MetricConfig
	}

	var sorted []kv
	for k, v := range cfg {
		sorted = append(sorted, kv{k, v})
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Val.Priority < sorted[j].Val.Priority
	})

	return &TopMetric{
		Key:   sorted[0].Key,
		Label: sorted[0].Val.Label,
	}
}

func copyMetrics(metrics MetricsConfig) MetricsConfig {
	updated := make(MetricsConfig, len(metrics))
	for k, v := range metrics {
		updated[k] = v
	}
	return updated
}

func fromStorage(entry types.UserFoodlogentry) UserFoodLog {
	return UserFoodLog{
		ID:        entry.ID.String(),
		UserID:    entry.UserID,
		Name:      entry.Name,
		Metrics:   entry.Metrics,
		Labels:    entry.Labels,
		TimeStart: entry.TimeStart,
		TimeEnd:   entry.TimeEnd,

		CreatedAt: entry.CreatedAt,
		UpdatedAt: entry.UpdatedAt,
	}
}

func mapStorageError(err error) error {
	if errors.Is(err, types.ErrNotFound) {
		return ErrNotFound
	}
	return err
}
