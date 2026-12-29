package userconfig_test

import (
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openhealthsuite/diary/internal/config"
	pgstr "github.com/openhealthsuite/diary/internal/storage/postgres"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/openhealthsuite/diary/internal/userconfig"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func setupPostgres(ctx context.Context, t *testing.T) (types.Storage, func()) {
	t.Helper()

	postgresContainer, err := postgres.Run(ctx,
		"docker.io/postgres:18",
		postgres.WithDatabase("test"),
		postgres.WithUsername("user"),
		postgres.WithPassword("password"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(5*time.Second)),
	)
	require.NoError(t, err)

	cfg := config.ServerConfiguration{
		PostgresConnectionString: postgresContainer.MustConnectionString(ctx),
	}
	strg, err := pgstr.SetupPostgres(&cfg)
	require.NoError(t, err)

	return strg, func() {
		if err := postgresContainer.Terminate(ctx); err != nil {
			log.Error().Err(err).Msg("failed to terminate container")
		}
	}
}

func setupSqlite(ctx context.Context, t *testing.T) (types.Storage, func()) {
	t.Helper()

	cfg := config.ServerConfiguration{
		SqliteFile: ":memory:",
	}
	strg, err := sqlite.SetupSqlite(&cfg)
	require.NoError(t, err)

	return strg, func() {}
}

func Test_UserConfigService(t *testing.T) {
	ctx := context.Background()

	impl := []struct {
		name  string
		strg  types.Storage
		clnup func()
	}{}
	pg, pgc := setupPostgres(ctx, t)
	impl = append(impl, struct {
		name  string
		strg  types.Storage
		clnup func()
	}{"postgres", pg, pgc})
	sql, sqlc := setupSqlite(ctx, t)
	impl = append(impl, struct {
		name  string
		strg  types.Storage
		clnup func()
	}{"sqlite", sql, sqlc})

	for _, imp := range impl {
		t.Run(imp.name, func(t *testing.T) {
			defer imp.clnup()

			svc, err := userconfig.NewUserConfigService(imp.strg)
			require.NoError(t, err)

			t.Run("Get on unset key returns ErrNotFound", func(t *testing.T) {
				_, err := svc.GetUserConfig(ctx, "cfg-user", "spare-key")
				assert.ErrorIs(t, err, userconfig.ErrNotFound)
			})

			t.Run("Store then get round trips the value", func(t *testing.T) {
				userid := "cfg-user"
				value := []byte(`{"some":"json","nested":{"list":[1,2,3]}}`)
				require.NoError(t, svc.StoreUserConfig(ctx, userid, "spare-key", value))

				got, err := svc.GetUserConfig(ctx, userid, "spare-key")
				require.NoError(t, err)
				assert.JSONEq(t, string(value), string(got))
			})

			t.Run("Store overwrites a previous value", func(t *testing.T) {
				userid := "cfg-user"
				require.NoError(t, svc.StoreUserConfig(ctx, userid, "spare-key", []byte(`"first"`)))
				require.NoError(t, svc.StoreUserConfig(ctx, userid, "spare-key", []byte(`"second"`)))

				got, err := svc.GetUserConfig(ctx, userid, "spare-key")
				require.NoError(t, err)
				assert.Equal(t, []byte(`"second"`), got)
			})

			t.Run("Items are isolated per user", func(t *testing.T) {
				require.NoError(t, svc.StoreUserConfig(ctx, "owner", "private-key", []byte(`"mine"`)))

				got, err := svc.GetUserConfig(ctx, "owner", "private-key")
				require.NoError(t, err)
				assert.Equal(t, []byte(`"mine"`), got)

				_, err = svc.GetUserConfig(ctx, "nosy-user", "private-key")
				assert.ErrorIs(t, err, userconfig.ErrNotFound)
			})
		})
	}
}
