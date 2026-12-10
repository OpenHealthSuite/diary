package auth

import (
	"net/http"
	"net/url"
	"strings"
)

var exemptPaths = []string{
	"/api/ping",
	"/static/",
	"/favicon.ico",
	"/auth/login",
	"/auth/callback",
	"/auth/logout",
}

func isExempt(path string) bool {
	for _, prefix := range exemptPaths {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func loginRedirect(w http.ResponseWriter, r *http.Request) {
	target := r.URL.RequestURI()
	if isSafeRedirect(target) {
		http.Redirect(w, r, "/auth/login?redirect="+url.QueryEscape(target), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
}

// Only app page routes may be used as post-login redirect targets, so that a
// crafted ?redirect= cannot send a user to arbitrary paths (issue #9).
var redirectTargets = []string{
	"/",
	"/logs",
	"/config",
	"/reports",
}

func isSafeRedirect(target string) bool {
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return false
	}
	if strings.ContainsAny(target, "\r\n") {
		return false
	}
	path := target
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	for _, allowed := range redirectTargets {
		if path == allowed || strings.HasPrefix(path, allowed+"/") {
			return true
		}
	}
	return false
}
