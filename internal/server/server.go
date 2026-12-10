package server

import (
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/openhealthsuite/diary/internal/api"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/charts"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/openhealthsuite/diary/internal/pages"
	"github.com/openhealthsuite/diary/internal/storage"
	strgtyp "github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/rs/zerolog/log"
)

type DiaryServer interface {
	RunServer() (*chan os.Signal, error)
}

func NewServer(cfg *config.ServerConfiguration) (DiaryServer, error) {
	strg, err := storage.NewStorage(cfg)
	if err != nil {
		return nil, err
	}
	mtr, err := metrics.NewMetricsProvider(strg)
	if err != nil {
		return nil, err
	}
	lgs, err := foodlogs.NewFoodLogService(strg)
	if err != nil {
		return nil, err
	}
	sts := &ServerState{
		Config:   cfg,
		storage:  strg,
		metrics:  mtr,
		foodlogs: lgs,
	}
	err = sts.setupAuth()
	if err != nil {
		return nil, err
	}
	err = sts.setupHttpServer()
	if err != nil {
		return nil, err
	}
	return sts, nil
}

func (sts *ServerState) setupAuth() error {
	authr, err := auth.NewAuthenticator(sts.Config)
	if err != nil {
		return err
	}
	sts.auth = authr
	if sts.Config.SignoutEndpoint == "" {
		sts.Config.SignoutEndpoint = authr.LogoutEndpoint()
	}
	return nil
}

func (sts *ServerState) setupHttpServer() error {
	mux := http.NewServeMux()

	sts.auth.RegisterRoutes(mux)

	err := pages.Setup(sts.Config, sts.storage, sts.metrics, sts.foodlogs, mux)

	if err != nil {
		return err
	}

	err = charts.Setup(sts.Config, sts.storage, sts.metrics, sts.foodlogs, mux)
	if err != nil {
		return err
	}

	err = api.Setup(sts.Config, sts.storage, sts.metrics, sts.foodlogs, mux)

	if err != nil {
		return err
	}

	var handler http.Handler = mux
	handler = sts.auth.Middleware()(handler)
	if sessionMiddleware := sts.auth.SessionMiddleware(); sessionMiddleware != nil {
		handler = sessionMiddleware(handler)
	}
	handler = recoveryMiddleware(handler)

	sts.httpServer = &http.Server{
		Addr:              fmt.Sprintf(":%d", sts.Config.Port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	return nil
}

func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Error().Msgf("panic recovered: %v\n%s", rec, debug.Stack())
				w.WriteHeader(http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type ServerState struct {
	Config   *config.ServerConfiguration
	storage  strgtyp.Storage
	metrics  metrics.MetricsProvider
	foodlogs foodlogs.FoodLogService

	auth       auth.Authenticator
	httpServer *http.Server
}

func (sts *ServerState) RunServer() (*chan os.Signal, error) {

	quit := make(chan os.Signal, 1)

	go func() {
		<-quit
		log.Info().Msg("receive interrupt signal")
		if err := sts.httpServer.Close(); err != nil {
			log.Error().Err(err).Msg("Server Close error")
		}
	}()

	go func() {
		if err := sts.httpServer.ListenAndServe(); err != nil {
			if err == http.ErrServerClosed {
				log.Info().Msg("Server closed under request")
			} else {
				log.Error().Err(err).Msg("Server closed unexpectedly")
			}
		}

	}()
	return &quit, nil
}
