package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/storage/postgres/strggen"
	"github.com/openhealthsuite/diary/internal/storage/types"
)

func (p *PostgresStorage) CreateUserApiKey(ctx context.Context, userID string, label string, saltedHashedKey string, salt string) (uuid.UUID, error) {
	return p.Querier.CreateUserApiKey(ctx, strggen.CreateUserApiKeyParams{
		UserID:          userID,
		Label:           label,
		SaltedHashedKey: saltedHashedKey,
		Salt:            salt,
	})
}

func (p *PostgresStorage) DeleteUserApiKey(ctx context.Context, userID string, id uuid.UUID) (bool, error) {
	rows, err := p.Querier.DeleteUserApiKey(ctx, strggen.DeleteUserApiKeyParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (p *PostgresStorage) GetApiKey(ctx context.Context, id uuid.UUID) (*types.ApiKey, error) {
	k, err := p.Querier.GetApiKeyById(ctx, id)
	if err != nil {
		return nil, err
	}
	return &types.ApiKey{
		UserId:          k.UserID,
		Id:              id,
		Label:           k.Label,
		SaltedHashedKey: k.SaltedHashedKey,
		Salt:            k.Salt,
		CreatedAt:       k.CreatedAt.Time,
	}, nil
}

func (p *PostgresStorage) ListUserApiKeys(ctx context.Context, userID string) ([]types.ApiKey, error) {
	ks, err := p.Querier.ListUserApiKeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	resp := []types.ApiKey{}
	for _, k := range ks {
		resp = append(resp, types.ApiKey{
			UserId:          k.UserID,
			Id:              k.ID,
			Label:           k.Label,
			SaltedHashedKey: k.SaltedHashedKey,
			Salt:            k.Salt,
			CreatedAt:       k.CreatedAt.Time,
		})
	}
	return resp, nil
}
