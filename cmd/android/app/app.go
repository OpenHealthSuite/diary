package app

import (
	"context"
	"sort"
	"time"

	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/metrics"
)

type Page int

const (
	PageLogs Page = iota
	PageConfig
)

type Modal int

const (
	ModalNone Modal = iota
	ModalAddLog
	ModalEditLog
)

type State struct {
	userID  string
	logs    foodlogs.FoodLogService
	metrics metrics.MetricsProvider

	ServerConfig     ServerConfig
	ServerTesting    bool
	ServerStatus     string
	serverConfigPath string
	serverResults    chan serverProbeResult

	Page           Page
	Version        int
	CurrentDay     time.Time
	Logs           []foodlogs.UserFoodLog
	MetricConfig   metrics.MetricsConfig
	TopMetric      *metrics.TopMetric
	TopMetricTotal float64

	Modal      Modal
	EditLogID  string
	FormErrors map[string]string
}

func New(userID string, lgs foodlogs.FoodLogService, mtr metrics.MetricsProvider, serverConfigPath string, srvCfg ServerConfig) (*State, error) {
	s := &State{
		userID:           userID,
		logs:             lgs,
		metrics:          mtr,
		ServerConfig:     srvCfg,
		serverConfigPath: serverConfigPath,
		CurrentDay:       time.Now(),
		FormErrors:       map[string]string{},
	}
	if err := s.refresh(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *State) refresh(ctx context.Context) error {
	cfg, err := s.metrics.GetUserMetrics(ctx, s.userID)
	if err != nil {
		return err
	}
	s.MetricConfig = *cfg
	s.TopMetric = s.metrics.GetTopMetric(s.MetricConfig)

	logs, err := s.logs.GetLogsForDate(ctx, s.userID, s.CurrentDay)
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

func (s *State) SetPage(p Page) {
	s.Page = p
}

func (s *State) ShiftDay(days int) error {
	s.CurrentDay = s.CurrentDay.AddDate(0, 0, days)
	return s.refresh(context.Background())
}

func (s *State) SetDay(day time.Time) error {
	s.CurrentDay = day
	return s.refresh(context.Background())
}

func (s *State) MetricKeys() []string {
	type kv struct {
		key string
		cfg metrics.MetricConfig
	}
	pairs := make([]kv, 0, len(s.MetricConfig))
	for k, cfg := range s.MetricConfig {
		pairs = append(pairs, kv{k, cfg})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].cfg.Priority != pairs[j].cfg.Priority {
			return pairs[i].cfg.Priority < pairs[j].cfg.Priority
		}
		return pairs[i].key < pairs[j].key
	})
	keys := make([]string, 0, len(pairs))
	for _, p := range pairs {
		keys = append(keys, p.key)
	}
	return keys
}
