package apikeys

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/internal/config"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMemoryStorage(t *testing.T) types.Storage {
	t.Helper()
	strg, err := sqlite.SetupSqlite(&config.ServerConfiguration{SqliteFile: ":memory:"})
	require.NoError(t, err)
	return strg
}

func newTestService(t *testing.T, cfg *config.ServerConfiguration) (ApiKeysService, types.Storage) {
	t.Helper()
	strg := newMemoryStorage(t)
	svc, err := NewApiKeysService(cfg, strg)
	require.NoError(t, err)
	return svc, strg
}

func alphaCfg() *config.ServerConfiguration {
	return &config.ServerConfiguration{
		ApiKeyEncryptionKey: "enc-key",
		AlphaTesterUserIds:  []string{"alpha-one", "alpha-two"},
	}
}

func Test_ApiKeys_CreateRequiresAlphaMembership(t *testing.T) {
	svc, _ := newTestService(t, alphaCfg())
	ctx := context.Background()

	created, err := svc.CreateApiKey(ctx, "alpha-one", "my key")
	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, created.Id)
	assert.Equal(t, "my key", created.Label)
	assert.Len(t, created.Secret, 43)

	_, err = svc.CreateApiKey(ctx, "not-an-alpha-user", "my key")
	assert.ErrorIs(t, err, ErrNotAlphaTester)
}

func Test_ApiKeys_EmptyAlphaListBlocksEveryone(t *testing.T) {
	svc, _ := newTestService(t, &config.ServerConfiguration{ApiKeyEncryptionKey: "enc-key"})
	ctx := context.Background()

	_, err := svc.CreateApiKey(ctx, "alpha-one", "my key")
	assert.ErrorIs(t, err, ErrNotAlphaTester)

	_, err = svc.CreateApiKey(ctx, "", "my key")
	assert.ErrorIs(t, err, ErrNotAlphaTester)
}

func Test_ApiKeys_BlankAlphaEntriesAreFiltered(t *testing.T) {
	svc, _ := newTestService(t, &config.ServerConfiguration{
		ApiKeyEncryptionKey: "enc-key",
		AlphaTesterUserIds:  []string{"", "alpha-one", " "},
	})
	ctx := context.Background()

	_, err := svc.CreateApiKey(ctx, "alpha-one", "my key")
	assert.NoError(t, err)

	_, err = svc.CreateApiKey(ctx, "", "my key")
	assert.ErrorIs(t, err, ErrNotAlphaTester)

	_, err = svc.CreateApiKey(ctx, " ", "my key")
	assert.ErrorIs(t, err, ErrNotAlphaTester)
}

func Test_ApiKeys_DisabledStates(t *testing.T) {
	cases := []struct {
		name string
		cfg  *config.ServerConfiguration
	}{
		{"single user mode", &config.ServerConfiguration{UserId: "solo", ApiKeyEncryptionKey: "enc-key", AlphaTesterUserIds: []string{"solo"}}},
		{"no encryption key", &config.ServerConfiguration{AlphaTesterUserIds: []string{"alpha-one"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, _ := newTestService(t, c.cfg)
			ctx := context.Background()

			_, err := svc.CreateApiKey(ctx, "alpha-one", "my key")
			assert.ErrorIs(t, err, ErrDisabled)

			_, err = svc.ListApiKeys(ctx, "alpha-one")
			assert.ErrorIs(t, err, ErrDisabled)

			err = svc.DeleteApiKey(ctx, "alpha-one", uuid.New())
			assert.ErrorIs(t, err, ErrDisabled)
		})
	}
}

func Test_ApiKeys_LabelValidation(t *testing.T) {
	svc, _ := newTestService(t, alphaCfg())
	ctx := context.Background()

	for _, label := range []string{"", "   ", "\t\n"} {
		_, err := svc.CreateApiKey(ctx, "alpha-one", label)
		assert.ErrorIs(t, err, ErrInvalidLabel)
	}

	created, err := svc.CreateApiKey(ctx, "alpha-one", "  padded  ")
	require.NoError(t, err)
	assert.Equal(t, "padded", created.Label)

	l, err := svc.ListApiKeys(ctx, "alpha-one")
	require.NoError(t, err)
	require.Len(t, l, 1)
	assert.Equal(t, "padded", l[0].Label)
}

func Test_ApiKeys_SecretsAreUniquePerKey(t *testing.T) {
	svc, _ := newTestService(t, alphaCfg())
	ctx := context.Background()

	first, err := svc.CreateApiKey(ctx, "alpha-one", "key one")
	require.NoError(t, err)
	second, err := svc.CreateApiKey(ctx, "alpha-one", "key two")
	require.NoError(t, err)

	assert.NotEqual(t, first.Id, second.Id)
	assert.NotEqual(t, first.Secret, second.Secret)
}

func Test_ApiKeys_ListAndDelete(t *testing.T) {
	svc, _ := newTestService(t, alphaCfg())
	ctx := context.Background()

	created, err := svc.CreateApiKey(ctx, "alpha-one", "my key")
	require.NoError(t, err)

	l, err := svc.ListApiKeys(ctx, "alpha-one")
	require.NoError(t, err)
	require.Len(t, l, 1)
	assert.Equal(t, created.Id, l[0].Id)
	assert.Equal(t, "my key", l[0].Label)
	assert.False(t, l[0].CreatedAt.IsZero())

	require.NoError(t, svc.DeleteApiKey(ctx, "alpha-one", created.Id))

	err = svc.DeleteApiKey(ctx, "alpha-one", created.Id)
	assert.ErrorIs(t, err, ErrNotFound)

	err = svc.DeleteApiKey(ctx, "alpha-one", uuid.New())
	assert.ErrorIs(t, err, ErrNotFound)

	l, err = svc.ListApiKeys(ctx, "alpha-one")
	require.NoError(t, err)
	assert.Len(t, l, 0)
}

func Test_ApiKeys_CannotDeleteAnotherUsersKey(t *testing.T) {
	svc, _ := newTestService(t, alphaCfg())
	ctx := context.Background()

	created, err := svc.CreateApiKey(ctx, "alpha-one", "my key")
	require.NoError(t, err)

	err = svc.DeleteApiKey(ctx, "alpha-two", created.Id)
	assert.ErrorIs(t, err, ErrNotFound)

	l, err := svc.ListApiKeys(ctx, "alpha-one")
	require.NoError(t, err)
	require.Len(t, l, 1)
	assert.Equal(t, created.Id, l[0].Id)
}
