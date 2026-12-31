package sqlite

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/storage/sqlite3/strggen"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/rs/zerolog/log"
)

// CreateUserApiKey implements [types.Storage].
func (p *Sqlite3Storage) CreateUserApiKey(ctx context.Context, user_id string, label string, hashed_salted_string string, salt string) (uuid.UUID, error) {
	nid := uuid.New()
	_, err := p.Querier.CreateUserApiKey(ctx, strggen.CreateUserApiKeyParams{
		ID:              nid.String(),
		UserID:          user_id,
		Label:           label,
		SaltedHashedKey: hashed_salted_string,
		Salt:            salt,
	})
	return nid, err
}

// DeleteUserApiKey implements [types.Storage].
func (p *Sqlite3Storage) DeleteUserApiKey(ctx context.Context, user_id string, id uuid.UUID) (bool, error) {
	rows, err := p.Querier.DeleteUserApiKey(ctx, strggen.DeleteUserApiKeyParams{
		ID:     id.String(),
		UserID: user_id,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

// GetUserApiKey implements [types.Storage].
func (p *Sqlite3Storage) GetApiKey(ctx context.Context, id uuid.UUID) (*types.ApiKey, error) {
	k, err := p.Querier.GetApiKeyById(ctx, id.String())
	if err != nil {
		return nil, err
	}
	return &types.ApiKey{
		UserId:          k.UserID,
		Id:              id,
		Label:           k.Label,
		HashedSaltedKey: k.SaltedHashedKey,
		Salt:            k.Salt,
		CreatedAt:       k.CreatedAt,
	}, nil
}

// ListUserApiKeys implements [types.Storage].
func (p *Sqlite3Storage) ListUserApiKeys(ctx context.Context, user_id string) ([]types.ApiKey, error) {
	ks, err := p.Querier.ListUserApiKeys(ctx, user_id)
	if err != nil {
		return nil, err
	}
	resp := []types.ApiKey{}
	for _, k := range ks {
		id, err := uuid.Parse(k.ID)
		if err != nil {
			log.Error().AnErr(fmt.Sprintf("error decoding key id %s", k.ID), err).Send()
			continue
		}
		resp = append(resp, types.ApiKey{
			UserId:          k.UserID,
			Id:              id,
			Label:           k.Label,
			HashedSaltedKey: k.SaltedHashedKey,
			Salt:            k.Salt,
			CreatedAt:       k.CreatedAt,
		})
	}
	return resp, nil
}
