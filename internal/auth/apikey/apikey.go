package apikey

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/google/uuid"

	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

type ApiKeyAuthenticator struct {
	strg types.Storage

	enabled bool
	secret  string
}

func New(cfg *config.ServerConfiguration, strg types.Storage) *ApiKeyAuthenticator {
	return &ApiKeyAuthenticator{enabled: cfg.ApiKeyEncryptionKey != "", secret: cfg.ApiKeyEncryptionKey, strg: strg}
}

var (
	ApiKeyIdHeader     string = "x-openhealthsuite-diary-api-id"
	ApiKeySecretHeader string = "x-openhealthsuite-diary-api-secret"
)

func (a *ApiKeyAuthenticator) Enabled() bool {
	return a.enabled
}

func (a *ApiKeyAuthenticator) CheckForKeyId(w http.ResponseWriter, r *http.Request) (*string, bool) {
	if !a.enabled {
		return nil, false
	}
	idstr := r.Header.Get(ApiKeyIdHeader)
	key := r.Header.Get(ApiKeySecretHeader)
	if idstr == "" || key == "" {
		return nil, false
	}

	id, err := uuid.Parse(idstr)
	if err != nil {
		return nil, false
	}

	k, err := a.strg.GetApiKey(r.Context(), id)
	if err != nil {
		return nil, false
	}

	encin := EncryptValue(a.secret, key, k.Salt)
	if encin != k.HashedSaltedKey {
		return nil, false
	}

	return &k.UserId, true
}

func EncryptValue(secret, val, salt string) string {
	hasher := sha256.New()
	hasher.Write([]byte(secret + val + salt))
	return hex.EncodeToString(hasher.Sum(nil))
}
