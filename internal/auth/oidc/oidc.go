package oidc

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gorilla/securecookie"
	"github.com/openhealthsuite/diary/internal/api/generated"
	"github.com/openhealthsuite/diary/internal/apikeys"
	"github.com/openhealthsuite/diary/internal/auth/shared"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/rs/zerolog/log"
	"golang.org/x/oauth2"
)

const (
	loginPath    = "/auth/login"
	callbackPath = "/auth/callback"
	logoutPath   = "/auth/logout"

	sessionKeyUserId = "user_id"
)

type oidcAuthenticator struct {
	verifier          *oidc.IDTokenVerifier
	oauth2Config      *oauth2.Config
	sessionMiddleware func(http.Handler) http.Handler
	pendingCookies    *securecookie.SecureCookie
	redirectURL       string
	cookieSecure      bool
	maxAge            int
	providerLogoutURL string
	apikeyauth        ApiKeyAuth
}

type ApiKeyAuth interface {
	CheckForKeyId(w http.ResponseWriter, r *http.Request) (*string, bool)
}

func New(cfg *config.ServerConfiguration, strg types.Storage) (shared.Authenticator, error) {
	if cfg.Oauth2ClientId == "" || cfg.Oauth2Issuer == "" {
		return nil, shared.ErrNoAuthConfigured
	}
	if cfg.SessionRedisUrl == "" {
		return nil, errors.New("OPENFOODDIARY_SESSION_REDIS_URL is required for the oauth2 login flow")
	}
	if cfg.SessionCookieName == "" {
		return nil, errors.New("OPENFOODDIARY_SESSION_COOKIE_NAME must not be empty")
	}

	sessionMiddleware, err := newSessionMiddleware(cfg)
	if err != nil {
		return nil, err
	}

	pendingCookies, err := newPendingCookieStore(cfg.SessionSecret)
	if err != nil {
		return nil, err
	}

	provider, err := oidc.NewProvider(context.Background(), cfg.Oauth2Issuer)
	if err != nil {
		return nil, fmt.Errorf("could not reach the oidc issuer %q: %w", cfg.Oauth2Issuer, err)
	}

	return &oidcAuthenticator{
		verifier: provider.Verifier(&oidc.Config{
			ClientID:          cfg.Oauth2ClientId,
			SkipIssuerCheck:   cfg.Oauth2SkipIssuerVerification,
			SkipClientIDCheck: cfg.Oauth2SkipIssuerVerification,
		}),
		oauth2Config: &oauth2.Config{
			ClientID:     cfg.Oauth2ClientId,
			ClientSecret: cfg.Oauth2ClientSecret,
			RedirectURL:  cfg.Oauth2RedirectUrl,
			Endpoint:     provider.Endpoint(),
			Scopes:       []string{oidc.ScopeOpenID},
		},
		sessionMiddleware: sessionMiddleware,
		pendingCookies:    pendingCookies,
		redirectURL:       cfg.Oauth2RedirectUrl,
		cookieSecure:      cfg.SessionSecure,
		maxAge:            cfg.SessionMaxAge,
		providerLogoutURL: endSessionEndpoint(provider),
		apikeyauth:        apikeys.NewApiKeyAuth(cfg, strg),
	}, nil
}

func (a *oidcAuthenticator) SessionMiddleware() func(http.Handler) http.Handler {
	return a.sessionMiddleware
}

func (a *oidcAuthenticator) redirectURLFor(r *http.Request) string {
	if a.redirectURL != "" {
		return a.redirectURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwarded := r.Header.Get("X-Forwarded-Proto"); forwarded != "" {
		scheme = forwarded
	}
	host := r.Host
	if forwarded := r.Header.Get("X-Forwarded-Host"); forwarded != "" {
		host = forwarded
	}
	if host == "" {
		return ""
	}
	return scheme + "://" + host + callbackPath
}

func (a *oidcAuthenticator) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(loginPath, a.handleLogin)
	mux.HandleFunc(callbackPath, a.handleCallback)
	mux.HandleFunc(logoutPath, a.handleLogout)
}

func (a *oidcAuthenticator) LogoutEndpoint() string {
	return logoutPath
}

func (a *oidcAuthenticator) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isExempt(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			if userId, ok := a.apikeyauth.CheckForKeyId(w, r); ok {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, *userId)))
				return
			}

			if userId, ok := a.sessionUserId(r); ok {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), shared.UserIdKey, userId)))
				return
			}
			loginRedirect(w, r)
		})
	}
}

func (a *oidcAuthenticator) sessionUserId(r *http.Request) (string, bool) {
	raw := sessionFrom(r).Values[sessionKeyUserId]
	userId, ok := raw.(string)
	if !ok || userId == "" {
		return "", false
	}
	return userId, true
}

func (a *oidcAuthenticator) handleLogin(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.sessionUserId(r); ok {
		http.Redirect(w, r, postLoginTarget(r), http.StatusSeeOther)
		return
	}

	state, err := randomToken()
	if err != nil {
		abortAuth(w, r, err)
		return
	}
	nonce, err := randomToken()
	if err != nil {
		abortAuth(w, r, err)
		return
	}
	verifier := oauth2.GenerateVerifier()

	redirectUrl := a.redirectURLFor(r)
	if redirectUrl == "" {
		abortAuth(w, r, errors.New("could not determine the oauth2 callback url, set OPENFOODDIARY_OAUTH2_REDIRECT_URL"))
		return
	}

	// The login state lives in the pending cookie, not in a session: an
	// unauthenticated visitor must not be able to create server-side state.
	if err := a.setPendingLogin(w, pendingLogin{
		State:    state,
		Nonce:    nonce,
		Verifier: verifier,
		Redirect: postLoginTarget(r),
	}); err != nil {
		abortAuth(w, r, err)
		return
	}

	oauth2Config := *a.oauth2Config
	oauth2Config.RedirectURL = redirectUrl

	http.Redirect(w, r, oauth2Config.AuthCodeURL(
		state,
		oidc.Nonce(nonce),
		oauth2.S256ChallengeOption(verifier),
	), http.StatusSeeOther)
}

func (a *oidcAuthenticator) handleCallback(w http.ResponseWriter, r *http.Request) {
	pending, valid := a.readPendingLogin(r)
	if !valid {
		abortAuth(w, r, errors.New("no pending login, please start the login flow again"))
		return
	}
	a.clearPendingLogin(w)

	if err := r.ParseForm(); err != nil {
		abortAuth(w, r, err)
		return
	}
	if providerErr := r.Form.Get("error"); providerErr != "" {
		abortAuth(w, r, fmt.Errorf("identity provider returned an error: %s", providerErr))
		return
	}
	if pending.State == "" || r.Form.Get("state") != pending.State {
		abortAuth(w, r, errors.New("oauth2 state mismatch, possible cross-site request forgery"))
		return
	}
	code := r.Form.Get("code")
	if code == "" {
		abortAuth(w, r, errors.New("no authorization code in the oauth2 callback"))
		return
	}

	redirectUrl := a.redirectURLFor(r)
	if redirectUrl == "" {
		abortAuth(w, r, errors.New("could not determine the oauth2 callback url, set OPENFOODDIARY_OAUTH2_REDIRECT_URL"))
		return
	}
	oauth2Config := *a.oauth2Config
	oauth2Config.RedirectURL = redirectUrl

	token, err := oauth2Config.Exchange(r.Context(), code, oauth2.VerifierOption(pending.Verifier))
	if err != nil {
		abortAuth(w, r, fmt.Errorf("could not exchange the authorization code: %w", err))
		return
	}

	rawIdToken, ok := token.Extra("id_token").(string)
	if !ok || rawIdToken == "" {
		abortAuth(w, r, errors.New("no id_token in the oauth2 token response"))
		return
	}

	idToken, err := a.verifier.Verify(r.Context(), rawIdToken)
	if err != nil {
		abortAuth(w, r, fmt.Errorf("could not verify the id_token: %w", err))
		return
	}
	if idToken.Nonce != pending.Nonce {
		abortAuth(w, r, errors.New("id_token nonce mismatch"))
		return
	}

	if idToken.Subject == "" {
		abortAuth(w, r, errors.New("the id_token has no sub claim"))
		return
	}

	// First (and only) server-side session this flow creates: the user is
	// authenticated at this point.
	sess := sessionFrom(r)
	sess.Values[sessionKeyUserId] = idToken.Subject
	sess.Options.Path = "/"
	sess.Options.MaxAge = a.maxAge
	sess.Options.HttpOnly = true
	sess.Options.Secure = a.cookieSecure
	sess.Options.SameSite = http.SameSiteLaxMode
	if err := sess.Save(r, w); err != nil {
		abortAuth(w, r, err)
		return
	}

	redirect := pending.Redirect
	if !isSafeRedirect(redirect) {
		redirect = "/logs"
	}
	http.Redirect(w, r, redirect, http.StatusSeeOther)
}

func (a *oidcAuthenticator) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	for key := range sess.Values {
		delete(sess.Values, key)
	}
	sess.Options.Path = "/"
	sess.Options.MaxAge = -1
	sess.Options.HttpOnly = true
	sess.Options.Secure = a.cookieSecure
	sess.Options.SameSite = http.SameSiteLaxMode
	if err := sess.Save(r, w); err != nil {
		abortAuth(w, r, err)
		return
	}
	if a.providerLogoutURL != "" {
		http.Redirect(w, r, a.providerLogoutURL, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}

func postLoginTarget(r *http.Request) string {
	if redirect := r.URL.Query().Get("redirect"); isSafeRedirect(redirect) {
		return redirect
	}
	if referer := r.Referer(); referer != "" {
		if u, err := url.Parse(referer); err == nil && isSafeRedirect(u.Path) {
			return u.Path
		}
	}
	return "/logs"
}

func endSessionEndpoint(provider *oidc.Provider) string {
	claims := struct {
		EndSessionEndpoint string `json:"end_session_endpoint"`
	}{}
	if err := provider.Claims(&claims); err != nil {
		return ""
	}
	return claims.EndSessionEndpoint
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func abortAuth(w http.ResponseWriter, r *http.Request, err error) {
	log.Error().Err(err).Str("path", r.URL.Path).Msg("auth flow failed")
	reject(w, http.StatusUnauthorized, errors.New("authentication failed"))
}

func reject(w http.ResponseWriter, status int32, err error) {
	body, _ := json.Marshal(generated.Error{Code: status, Message: err.Error()})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(int(status))
	w.Write(body)
}
