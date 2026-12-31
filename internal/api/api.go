package api

import (
	"encoding/json"
	"html/template"
	"net/http"

	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	"github.com/openhealthsuite/diary/internal/metrics"
	"github.com/openhealthsuite/diary/internal/templates"
	"github.com/openhealthsuite/diary/internal/userconfig"
)

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen --config=../../tools/oapi_codegen/server.cfg.yaml ../../api/swagger.yaml
//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen --config=../../tools/oapi_codegen/types.cfg.yaml ../../api/swagger.yaml

type ApiState struct {
	Config     *config.ServerConfiguration
	Metrics    metrics.MetricsProvider
	FoodLogs   foodlogs.FoodLogService
	UserConfig userconfig.UserConfigService
	ApiKeys    apikeys.ApiKeysService
	tmpl       *template.Template
}

func (srvst *ApiState) AsGeneratedInterface() generated.ServerInterface {
	return srvst
}

func Setup(
	config *config.ServerConfiguration,
	metrics metrics.MetricsProvider,
	foodLogs foodlogs.FoodLogService,
	userConfig userconfig.UserConfigService,
	apiKeys apikeys.ApiKeysService,
	mux *http.ServeMux,
) error {
	sts := &ApiState{
		Config:     config,
		Metrics:    metrics,
		FoodLogs:   foodLogs,
		UserConfig: userConfig,
		ApiKeys:    apiKeys,
	}

	tmpl, err := templates.LoadTemplates()
	if err != nil {
		return err
	}
	sts.tmpl = tmpl

	generated.HandlerWithOptions(sts.AsGeneratedInterface(), generated.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: apiErrorHandler,
	})
	return nil
}

// apiErrorHandler keeps the JSON error shape the generated gin server used
// for path/query parameter binding errors.
func apiErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	body, _ := json.Marshal(map[string]string{"msg": err.Error()})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	w.Write(body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(body)
}

func writeText(w http.ResponseWriter, status int, s string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	w.Write([]byte(s))
}

// TestEndpoint implements generated.ServerInterface.
func (g *ApiState) TestEndpoint(w http.ResponseWriter, r *http.Request) {
	writeText(w, http.StatusOK, "OK")
}
