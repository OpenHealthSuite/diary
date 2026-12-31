package apikeys

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

var (
	ErrDisabled       = errors.New("api keys are not enabled")
	ErrNotAlphaTester = errors.New("api key creation is limited to alpha testers")
	ErrNotFound       = errors.New("api key not found")
	ErrInvalidLabel   = errors.New("api key label must not be empty")
)

type CreatedApiKey struct {
	Id     uuid.UUID
	Label  string
	Secret string
}

type ApiKeySummary struct {
	Id        uuid.UUID
	Label     string
	CreatedAt time.Time
}

type ApiKeysService interface {
	CreateApiKey(ctx context.Context, userID, label string) (*CreatedApiKey, error)
	ListApiKeys(ctx context.Context, userID string) ([]ApiKeySummary, error)
	DeleteApiKey(ctx context.Context, userID string, id uuid.UUID) error
	Enabled() bool
}

type internalApiKeysService struct {
	strg         types.Storage
	enabled      bool
	secret       string
	alphaTesters []string
}

func NewApiKeysService(cfg *config.ServerConfiguration, strg types.Storage) (ApiKeysService, error) {
	return &internalApiKeysService{
		strg:         strg,
		enabled:      cfg.UserId == "" && cfg.ApiKeyEncryptionKey != "",
		secret:       cfg.ApiKeyEncryptionKey,
		alphaTesters: nonEmptyStrings(cfg.AlphaTesterUserIds),
	}, nil
}

// CreateApiKey implements [ApiKeysService].
func (svc *internalApiKeysService) CreateApiKey(ctx context.Context, userID, label string) (*CreatedApiKey, error) {
	if !svc.enabled {
		return nil, ErrDisabled
	}
	label = strings.TrimSpace(label)
	if label == "" {
		return nil, ErrInvalidLabel
	}
	if !slices.Contains(svc.alphaTesters, userID) {
		return nil, ErrNotAlphaTester
	}

	secret, err := newSecret()
	if err != nil {
		return nil, err
	}
	salt, err := newSalt()
	if err != nil {
		return nil, err
	}

	id, err := svc.strg.CreateUserApiKey(ctx, userID, label, hashApiKey(svc.secret, secret, salt), salt)
	if err != nil {
		return nil, err
	}
	return &CreatedApiKey{Id: id, Label: label, Secret: secret}, nil
}

// ListApiKeys implements [ApiKeysService].
func (svc *internalApiKeysService) ListApiKeys(ctx context.Context, userID string) ([]ApiKeySummary, error) {
	if !svc.enabled {
		return nil, ErrDisabled
	}
	keys, err := svc.strg.ListUserApiKeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	resp := make([]ApiKeySummary, 0, len(keys))
	for _, k := range keys {
		resp = append(resp, ApiKeySummary{Id: k.Id, Label: k.Label, CreatedAt: k.CreatedAt})
	}
	return resp, nil
}

// DeleteApiKey implements [ApiKeysService].
func (svc *internalApiKeysService) DeleteApiKey(ctx context.Context, userID string, id uuid.UUID) error {
	if !svc.enabled {
		return ErrDisabled
	}
	deleted, err := svc.strg.DeleteUserApiKey(ctx, userID, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrNotFound
	}
	return nil
}

// Enabled implements [ApiKeysService].
func (svc *internalApiKeysService) Enabled() bool {
	return svc.enabled
}

func newSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func newSalt() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hashApiKey(secret, presentedKey, salt string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(presentedKey))
	mac.Write([]byte(salt))
	return hex.EncodeToString(mac.Sum(nil))
}

func nonEmptyStrings(vals []string) []string {
	resp := []string{}
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v != "" {
			resp = append(resp, v)
		}
	}
	return resp
}
