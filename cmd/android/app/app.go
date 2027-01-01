package app

import (
	"context"
	"sort"
	"time"

	"github.com/openhealthsuite/diary/cmd/android/app/export"
	"github.com/openhealthsuite/diary/cmd/android/app/service"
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

type SyncSource interface {
	DataChanged() bool
	Pending() bool
	Syncing() bool
}

type State struct {
	userID string
	svc    service.Service

	ServerConfig     ServerConfig
	ServerTesting    bool
	ServerStatus     string
	serverConfigPath string
	serverResults    chan serverProbeResult

	Exporting     bool
	ExportStatus  string
	exporter      *export.Service
	invalidate    func()
	exportResults chan exportResult

	ApiPanelUnlocked bool
	configTaps       []time.Time

	OnServerConfigSaved func(ServerConfig)

	syncSrc SyncSource

	Page           Page
	Version        int
	CurrentDay     time.Time
	Logs           []service.UserFoodLog
	MetricConfig   service.MetricsConfig
	TopMetric      *service.TopMetric
	TopMetricTotal float64

	SyncPending  bool
	SyncInFlight bool

	Modal      Modal
	EditLogID  string
	FormErrors map[string]string
}

func New(userID string, svc service.Service, serverConfigPath string, srvCfg ServerConfig) (*State, error) {
	s := &State{
		userID:           userID,
		svc:              svc,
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

func (s *State) SetPage(p Page) {
	s.Page = p
}

func (s *State) SetSyncSource(src SyncSource) {
	s.syncSrc = src
}

func (s *State) PollSync() {
	if s.syncSrc == nil {
		return
	}
	if s.syncSrc.DataChanged() {
		_ = s.refresh(context.Background())
	}
	s.SyncPending = s.syncSrc.Pending()
	s.SyncInFlight = s.syncSrc.Syncing()
}

func (s *State) MetricKeys() []string {
	type kv struct {
		key string
		cfg service.MetricConfig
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
