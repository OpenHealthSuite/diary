package auth

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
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

func loginRedirect(ctx *gin.Context) {
	target := ctx.Request.URL.RequestURI()
	if isSafeRedirect(target) {
		ctx.Redirect(http.StatusSeeOther, "/auth/login?redirect="+url.QueryEscape(target))
		return
	}
	ctx.Redirect(http.StatusSeeOther, "/auth/login")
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
