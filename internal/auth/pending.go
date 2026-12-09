package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/securecookie"
)

// The pending oauth2 login state is kept in a short-lived, encrypted cookie
// instead of the server-side session store, so that unauthenticated hits on
// /auth/login cannot grow the session backend (issue #9). The actual session
// is only created on /auth/callback, once the user has been authenticated.
const (
	pendingCookieName = "ofd-oauth-pending"
	pendingTTL        = 10 * time.Minute
)

// pendingLogin is the oauth2 state that must survive the round trip to the
// identity provider and back. It is encrypted at rest in the cookie, so the
// PKCE verifier is not readable by the browser.
type pendingLogin struct {
	State    string
	Nonce    string
	Verifier string
	Redirect string
}

func newPendingCookieStore(secret string) (*securecookie.SecureCookie, error) {
	material := []byte(secret)
	if secret == "" {
		// Same caveat as the session store: an ephemeral key is process-local,
		// so pending logins neither survive a restart nor work across replicas.
		material = make([]byte, 32)
		if _, err := rand.Read(material); err != nil {
			return nil, err
		}
	}
	hashKey := sha256.Sum256(append([]byte("ofd-pending-auth:"), material...))
	blockKey := sha256.Sum256(append([]byte("ofd-pending-encrypt:"), material...))
	store := securecookie.New(hashKey[:], blockKey[:]).
		SetSerializer(securecookie.JSONEncoder{}).
		MaxAge(int(pendingTTL.Seconds()))
	return store, nil
}

func (a *oidcAuthenticator) setPendingLogin(ctx *gin.Context, p pendingLogin) error {
	value, err := a.pendingCookies.Encode(pendingCookieName, p)
	if err != nil {
		return err
	}
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     pendingCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(pendingTTL.Seconds()),
		HttpOnly: true,
		Secure:   a.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (a *oidcAuthenticator) clearPendingLogin(ctx *gin.Context) {
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     pendingCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   a.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *oidcAuthenticator) readPendingLogin(ctx *gin.Context) (pendingLogin, bool) {
	value, err := ctx.Cookie(pendingCookieName)
	if err != nil {
		return pendingLogin{}, false
	}
	var p pendingLogin
	if err := a.pendingCookies.Decode(pendingCookieName, value, &p); err != nil {
		return pendingLogin{}, false
	}
	return p, true
}
