package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"net/http"

	"github.com/boj/redistore"
	"github.com/gorilla/sessions"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/rs/zerolog/log"
)

const redisPoolMaxIdle = 10

type sessionContextKey struct{}

// sessionFrom returns the session the session middleware placed on the
// request. It is only non-nil in the oauth2 flow, whose routes always run
// behind that middleware.
func sessionFrom(r *http.Request) *sessions.Session {
	sess, _ := r.Context().Value(sessionContextKey{}).(*sessions.Session)
	return sess
}

func newSessionMiddleware(cfg *config.ServerConfiguration) (func(http.Handler) http.Handler, error) {
	store, err := newRedisStore(cfg)
	if err != nil {
		return nil, err
	}
	cookieName := cfg.SessionCookieName
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sess, err := store.Get(r, cookieName)
			if err != nil {
				log.Warn().Err(err).Msg("could not load the session, starting a new one")
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionContextKey{}, sess)))
		})
	}, nil
}

func newRedisStore(cfg *config.ServerConfiguration) (*redistore.RediStore, error) {
	authKey, encryptKey, err := sessionKeyPairs(cfg.SessionSecret)
	if err != nil {
		return nil, err
	}

	str, err := redistore.NewRediStoreWithURL(redisPoolMaxIdle, cfg.SessionRedisUrl, authKey, encryptKey)
	if err != nil {
		return nil, err
	}

	conn := str.Pool.Get()
	if _, err = conn.Do("PING"); err != nil {
		conn.Close()
		str.Close()
		return nil, err
	}
	conn.Close()

	return str, nil
}

func sessionKeyPairs(secret string) (authKey, encryptKey []byte, err error) {
	material := []byte(secret)
	if secret == "" {
		material = make([]byte, 32)
		if _, err := rand.Read(material); err != nil {
			return nil, nil, err
		}
		log.Warn().Msg("no OPENFOODDIARY_SESSION_SECRET set, generated an ephemeral one. Sessions will not survive a restart and will not be shared between replicas.")
	}
	authSum := sha256.Sum256(append([]byte("ofd-session-auth:"), material...))
	encryptSum := sha256.Sum256(append([]byte("ofd-session-encrypt:"), material...))
	return authSum[:], encryptSum[:], nil
}
