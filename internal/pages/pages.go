package pages

import (
	"html/template"
	"net/http"

	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/metrics"
	strgtyp "github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/rs/zerolog/log"
)

type PagesState struct {
	Config   *config.ServerConfiguration
	Storage  strgtyp.Storage
	Metrics  metrics.MetricsProvider
	FoodLogs foodlogs.FoodLogService

	tmpl *template.Template
}

func Setup(
	config *config.ServerConfiguration,
	storage strgtyp.Storage,
	metrics metrics.MetricsProvider,
	foodLogs foodlogs.FoodLogService,
	mux *http.ServeMux,
) error {
	sts := &PagesState{
		Config:   config,
		Storage:  storage,
		FoodLogs: foodLogs,
		Metrics:  metrics,
	}

	err := sts.setupTemplateRendering()
	if err != nil {
		return err
	}

	sts.registerStatic(mux)

	sts.registerRoutes(mux)

	return nil
}

func (sts *PagesState) setupTemplateRendering() error {
	tmpldr := "web/template"
	if sts.Config.TemplateDirectory != "" {
		tmpldr = sts.Config.TemplateDirectory
	}
	tmpl, err := loadTemplates(tmpldr)
	if err != nil {
		return err
	}
	sts.tmpl = tmpl
	return nil
}

func (sts *PagesState) renderHTML(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if err := sts.tmpl.ExecuteTemplate(w, name, data); err != nil {
		log.Error().Err(err).Str("template", name).Msg("template rendering failed")
	}
}

func writeText(w http.ResponseWriter, status int, s string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	w.Write([]byte(s))
}

func (sts *PagesState) registerStatic(mux *http.ServeMux) {
	stscdir := "web/static"
	if sts.Config.StaticDirectory != "" {
		stscdir = sts.Config.StaticDirectory
	}
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, stscdir+"/favicon.ico")
	})
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(stscdir))))
}

func (sts *PagesState) registerRoutes(mux *http.ServeMux) {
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
	mux.HandleFunc("GET /config", sts.handleConfig)

	mux.HandleFunc("GET /logs", sts.handleLogs)
	mux.HandleFunc("GET /logs/new", sts.handleNewLogForm)
	mux.HandleFunc("GET /logs/{id}", sts.handleEditLogForm)

	mux.HandleFunc("POST /logs", sts.handleCreateLog)
	mux.HandleFunc("PUT /logs/{id}", sts.handleUpdateLog)
	mux.HandleFunc("DELETE /logs/{id}", sts.handleDeleteLog)

	mux.HandleFunc("GET /reports", sts.handleReports)

	mux.HandleFunc("POST /config/metrics", sts.handleSaveMetrics)
	mux.HandleFunc("POST /config/metrics/new", sts.handleCreateMetric)
	mux.HandleFunc("DELETE /config/metrics/{key}", sts.handleDeleteMetric)
	mux.HandleFunc("GET /config/purge", sts.handlePurgePage)
	mux.HandleFunc("DELETE /config/purge", sts.handlePurgeLogs)
	mux.HandleFunc("GET /config/upload", sts.handleUploadPage)

	mux.HandleFunc("POST /tutorial/log", sts.handleTutorialLog)
}