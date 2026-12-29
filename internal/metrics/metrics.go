package metrics

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/openhealthsuite/diary/internal/storage/types"
	storage "github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/rs/zerolog/log"
)

// MetricConfig represents a single metric configuration
type MetricConfig struct {
	Label    string `json:"label"`
	Priority int    `json:"priority"`
}

// MetricsConfig is a map of metric key to config
type MetricsConfig map[string]MetricConfig

type MetricsProvider interface {
	GetUserMetrics(ctx context.Context, user_id string) (*MetricsConfig, error)
	UpdateMetricLabel(ctx context.Context, user_id string, key string, label string) error
	CreateMetric(ctx context.Context, user_id string, label string) error
	DeleteMetric(ctx context.Context, user_id string, key string) error
	GetTopMetric(metrics MetricsConfig) *TopMetric
}

type internalMetricsProvider struct {
	strg storage.Storage
}

func NewMetricsProvider(strg storage.Storage) (MetricsProvider, error) {
	return &internalMetricsProvider{
		strg: strg,
	}, nil
}

var DefaultMetrics = MetricsConfig{
	"calories": {Label: "Calories", Priority: 0},
}

// GetUserMetrics implements [MetricsProvider].
func (i *internalMetricsProvider) GetUserMetrics(ctx context.Context, user_id string) (*MetricsConfig, error) {
	cfg, err := i.strg.GetUserConfig(ctx, types.GetUserConfigParams{
		UserID: user_id,
		ID:     "metrics",
	})
	if err == storage.ErrNotFound {
		return &DefaultMetrics, nil
	}
	if err != nil {
		return nil, err
	}

	var metrics MetricsConfig
	if err := json.Unmarshal(cfg.ConfigValue, &metrics); err != nil {
		log.Error().Err(err).Msg("error unmarshalling stored metrics")
		return &DefaultMetrics, nil
	}
	return &metrics, nil
}

// UpdateMetricLabel implements [MetricsProvider].
func (i *internalMetricsProvider) UpdateMetricLabel(ctx context.Context, user_id string, key string, label string) error {
	metrics, err := i.GetUserMetrics(ctx, user_id)
	if err != nil {
		return err
	}

	updated := copyMetrics(*metrics)
	if cfg, exists := updated[key]; exists {
		cfg.Label = label
		updated[key] = cfg
		return i.storeMetrics(ctx, user_id, updated)
	}
	return nil
}

// CreateMetric implements [MetricsProvider].
func (i *internalMetricsProvider) CreateMetric(ctx context.Context, user_id string, label string) error {
	metrics, err := i.GetUserMetrics(ctx, user_id)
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

	return i.storeMetrics(ctx, user_id, updated)
}

// DeleteMetric implements [MetricsProvider].
func (i *internalMetricsProvider) DeleteMetric(ctx context.Context, user_id string, key string) error {
	metrics, err := i.GetUserMetrics(ctx, user_id)
	if err != nil {
		return err
	}

	if _, exists := (*metrics)[key]; !exists {
		return nil
	}

	updated := copyMetrics(*metrics)
	delete(updated, key)
	return i.storeMetrics(ctx, user_id, updated)
}

func copyMetrics(metrics MetricsConfig) MetricsConfig {
	updated := make(MetricsConfig, len(metrics))
	for k, v := range metrics {
		updated[k] = v
	}
	return updated
}

func (i *internalMetricsProvider) storeMetrics(ctx context.Context, user_id string, metrics MetricsConfig) error {
	data, err := json.Marshal(metrics)
	if err != nil {
		return err
	}
	return i.strg.StoreUserConfig(ctx, types.StoreUserConfigParams{
		UserID:      user_id,
		ID:          "metrics",
		ConfigValue: data,
	})
}

// TopMetric represents the highest priority metric for display
type TopMetric struct {
	Key   string
	Label string
}

func (i *internalMetricsProvider) GetTopMetric(metrics MetricsConfig) *TopMetric {
	if len(metrics) == 0 {
		return nil
	}

	type kv struct {
		Key string
		Val MetricConfig
	}

	var sorted []kv
	for k, v := range metrics {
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
