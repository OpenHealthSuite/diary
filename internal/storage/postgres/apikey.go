package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/storage/postgres/strggen"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

// CreateUserApiKey implements [types.Storage].
func (p *PostgresStorage) CreateUserApiKey(ctx context.Context, user_id string, label string, hashed_salted_string string, salt string) (uuid.UUID, error) {
	return p.Querier.CreateUserApiKey(ctx, strggen.CreateUserApiKeyParams{
		UserID:          user_id,
		Label:           label,
		SaltedHashedKey: hashed_salted_string,
		Salt:            salt,
	})
}

// DeleteUserApiKey implements [types.Storage].
func (p *PostgresStorage) DeleteUserApiKey(ctx context.Context, user_id string, id uuid.UUID) (bool, error) {
	rows, err := p.Querier.DeleteUserApiKey(ctx, strggen.DeleteUserApiKeyParams{
		ID:     id,
		UserID: user_id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

// GetUserApiKey implements [types.Storage].
func (p *PostgresStorage) GetApiKey(ctx context.Context, id uuid.UUID) (*types.ApiKey, error) {
	k, err := p.Querier.GetApiKeyById(ctx, id)
	if err != nil {
		return nil, err
	}
	return &types.ApiKey{
		UserId:          k.UserID,
		Id:              id,
		Label:           k.Label,
		HashedSaltedKey: k.SaltedHashedKey,
		Salt:            k.Salt,
		CreatedAt:       k.CreatedAt.Time,
	}, nil
}

// ListUserApiKeys implements [types.Storage].
func (p *PostgresStorage) ListUserApiKeys(ctx context.Context, user_id string) ([]types.ApiKey, error) {
	ks, err := p.Querier.ListUserApiKeys(ctx, user_id)
	if err != nil {
		return nil, err
	}
	resp := []types.ApiKey{}
	for _, k := range ks {
		resp = append(resp, types.ApiKey{
			UserId:          k.UserID,
			Id:              k.ID,
			Label:           k.Label,
			HashedSaltedKey: k.SaltedHashedKey,
			Salt:            k.Salt,
			CreatedAt:       k.CreatedAt.Time,
		})
	}
	return resp, nil
}
