package server

import (
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/openhealthsuite/diary/internal/api"
	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/auth"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/openhealthsuite/diary/internal/storage"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/openhealthsuite/diary/internal/userconfig"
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
	cfgSvc, err := userconfig.NewUserConfigService(strg)
	if err != nil {
		return nil, err
	}
	keySvc, err := apikeys.NewApiKeysService(cfg, strg)
	if err != nil {
		return nil, err
	}
	sts := &ServerState{
		Config:     cfg,
		metrics:    mtr,
		foodlogs:   lgs,
		userConfig: cfgSvc,
		apiKeys:    keySvc,
	}
	err = sts.setupAuth(strg)
	if err != nil {
		return nil, err
	}
	err = sts.setupHttpServer()
	if err != nil {
		return nil, err
	}
	return sts, nil
}

func (sts *ServerState) setupAuth(strg types.Storage) error {
	authr, err := auth.NewAuthenticator(sts.Config, strg)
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

	stscdir := "web/static"
	// static
	if sts.Config.StaticDirectory != "" {
		stscdir = sts.Config.StaticDirectory
	}
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, stscdir+"/favicon.ico")
	})
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(stscdir))))

	// fallback
	// A bare "/" pattern also catches unknown paths (a method-restricted
	// "GET /" would conflict with the "/static/" subtree pattern), so it
	// reproduces gin's default 404 for anything that is not the root.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("404 page not found"))
			return
		}
		http.Redirect(w, r, "/logs", http.StatusSeeOther)
	})

	err := api.Setup(sts.Config, sts.metrics, sts.foodlogs, sts.userConfig, sts.apiKeys, mux)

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
	Config     *config.ServerConfiguration
	metrics    metrics.MetricsProvider
	foodlogs   foodlogs.FoodLogService
	userConfig userconfig.UserConfigService
	apiKeys    apikeys.ApiKeysService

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
