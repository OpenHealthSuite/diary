package userconfig

import (
	"context"
	"errors"

	storage "github.com/openhealthsuite/diary/internal/storage/types"
)

var ErrNotFound = errors.New("user config item not found")

type UserConfigService interface {
	GetUserConfig(ctx context.Context, userID, itemID string) ([]byte, error)
	StoreUserConfig(ctx context.Context, userID, itemID string, value []byte) error
}

type internalUserConfigService struct {
	storage storage.Storage
}

func NewUserConfigService(strg storage.Storage) (UserConfigService, error) {
	return &internalUserConfigService{
		storage: strg,
	}, nil
}

// GetUserConfig implements [UserConfigService].
func (svc *internalUserConfigService) GetUserConfig(ctx context.Context, userID, itemID string) ([]byte, error) {
	cfg, err := svc.storage.GetUserConfig(ctx, storage.GetUserConfigParams{
		UserID: userID,
		ID:     itemID,
	})
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return cfg.ConfigValue, nil
}

// StoreUserConfig implements [UserConfigService].
func (svc *internalUserConfigService) StoreUserConfig(ctx context.Context, userID, itemID string, value []byte) error {
	return svc.storage.StoreUserConfig(ctx, storage.StoreUserConfigParams{
		UserID:      userID,
		ID:          itemID,
		ConfigValue: value,
	})
}
