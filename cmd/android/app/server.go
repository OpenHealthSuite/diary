package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/pkg/client"
)

const (
	productionServerURL = "https://diary.openhealthsuite.com/"
	localServerURL      = "http://localhost:8080/"
	serverTestTimeout   = 10 * time.Second
)

type ServerConfig struct {
	URL    string `json:"url"`
	KeyID  string `json:"keyId,omitempty"`
	Secret string `json:"secret,omitempty"`
}

func DefaultServerURL() string {
	return DefaultServerURLFor(runtime.GOOS)
}

func DefaultServerURLFor(goos string) string {
	if goos == "android" {
		return productionServerURL
	}
	return localServerURL
}

func LoadServerConfig(path string) (ServerConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ServerConfig{}, nil
		}
		return ServerConfig{}, err
	}
	cfg := ServerConfig{}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ServerConfig{}, nil
	}
	return cfg, nil
}

func SaveServerConfig(path string, cfg ServerConfig) error {
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

type ProbeOutcome int

const (
	ProbeConnected ProbeOutcome = iota
	ProbeNeedsLogin
	ProbeKeyRejected
)

func normalizeServerURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", errors.New("enter a server URL")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", errors.New("that server URL is not valid")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("the server URL must start with http:// or https://")
	}
	if parsed.Host == "" {
		return "", errors.New("the server URL must include a host")
	}
	return trimmed, nil
}

func probeServer(ctx context.Context, rawURL, keyID, secret string) (ProbeOutcome, error) {
	base, err := normalizeServerURL(rawURL)
	if err != nil {
		return ProbeConnected, err
	}

	httpClient := &http.Client{
		Timeout: serverTestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	diaryClient, err := client.NewClient(base, client.WithHTTPClient(httpClient))
	if err != nil {
		return ProbeConnected, err
	}

	pingResp, err := diaryClient.TestEndpoint(ctx)
	if err != nil {
		return ProbeConnected, fmt.Errorf("can't reach the server: %w", err)
	}
	defer pingResp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(pingResp.Body, 64))
	if pingResp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "OK" {
		return ProbeConnected, errors.New("that URL is not a Diary server")
	}

	var reqEditors []client.RequestEditorFn
	if keyID != "" && secret != "" {
		reqEditors = append(reqEditors, func(_ context.Context, req *http.Request) error {
			req.Header.Set(apikeys.ApiKeyIdHeader, keyID)
			req.Header.Set(apikeys.ApiKeySecretHeader, secret)
			return nil
		})
	}

	logsResp, err := diaryClient.QueryFoodLogs(ctx, &client.QueryFoodLogsParams{}, reqEditors...)
	if err != nil {
		return ProbeConnected, fmt.Errorf("can't reach the server: %w", err)
	}
	defer logsResp.Body.Close()

	switch {
	case logsResp.StatusCode == http.StatusOK:
		return ProbeConnected, nil
	case logsResp.StatusCode >= 300 && logsResp.StatusCode < 400:
		if keyID != "" && secret != "" {
			return ProbeKeyRejected, nil
		}
		return ProbeNeedsLogin, nil
	default:
		return ProbeConnected, fmt.Errorf("the server answered %d", logsResp.StatusCode)
	}
}

type serverProbeResult struct {
	outcome ProbeOutcome
	err     error
	url     string
	keyID   string
	secret  string
}

func (s *State) TestServer(rawURL, keyID, secret string) {
	if s.ServerTesting {
		return
	}
	if (keyID == "") != (secret == "") {
		s.ServerStatus = "enter both the API key id and the secret, or neither"
		return
	}
	s.ServerTesting = true
	s.ServerStatus = ""
	s.serverResults = make(chan serverProbeResult, 1)
	go func() {
		outcome, err := probeServer(context.Background(), rawURL, keyID, secret)
		s.serverResults <- serverProbeResult{outcome: outcome, err: err, url: rawURL, keyID: keyID, secret: secret}
	}()
}

func (s *State) PollServerTest() {
	if s.serverResults == nil {
		return
	}
	select {
	case res := <-s.serverResults:
		s.ServerTesting = false
		s.serverResults = nil
		s.applyProbeResult(res)
	default:
	}
}

func (s *State) applyProbeResult(res serverProbeResult) {
	if res.err != nil {
		s.ServerStatus = res.err.Error()
		return
	}
	switch res.outcome {
	case ProbeConnected:
		base, err := normalizeServerURL(res.url)
		if err != nil {
			s.ServerStatus = err.Error()
			return
		}
		cfg := ServerConfig{URL: base, KeyID: res.keyID, Secret: res.secret}
		if err := SaveServerConfig(s.serverConfigPath, cfg); err != nil {
			s.ServerStatus = err.Error()
			return
		}
		s.ServerConfig = cfg
		if s.OnServerConfigSaved != nil {
			s.OnServerConfigSaved(cfg)
		}
		status := "Connected to " + base
		if cfg.KeyID != "" && cfg.Secret != "" {
			status += " (API key)"
		}
		s.ServerStatus = status
	case ProbeNeedsLogin:
		s.ServerStatus = "This server needs login - create an API key on the website and enter it here"
	case ProbeKeyRejected:
		s.ServerStatus = "The server rejected that API key"
	}
}
