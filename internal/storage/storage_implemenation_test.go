package storage_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openhealthsuite/diary/internal/config"
	pgstr "github.com/openhealthsuite/diary/internal/storage/postgres"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func setupPostgres(ctx context.Context, t *testing.T) (types.Storage, func()) {
	dbName := "test"
	dbUser := "user"
	dbPassword := "password"

	postgresContainer, err := postgres.Run(ctx,
		"docker.io/postgres:18",
		postgres.WithDatabase(dbName),
		postgres.WithUsername(dbUser),
		postgres.WithPassword(dbPassword),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(5*time.Second)),
	)
	if err != nil {
		log.Error().Err(err).Msg("error starting container")
		t.FailNow()
	}
	cfg := config.ServerConfiguration{
		PostgresConnectionString: postgresContainer.MustConnectionString(ctx),
	}

	strg, err := pgstr.SetupPostgres(&cfg)

	if err != nil {
		log.Error().Err(err).Msg("error setting up storage")
		t.FailNow()
	}
	return strg, func() {
		if err := postgresContainer.Terminate(ctx); err != nil {
			log.Fatal().Err(err).Msg("failed to terminate container")
		}
	}
}

func setupSqlite(ctx context.Context, t *testing.T) (types.Storage, func()) {

	cfg := config.ServerConfiguration{
		SqliteFile: ":memory:",
	}

	strg, err := sqlite.SetupSqlite(&cfg)

	if err != nil {
		log.Error().Err(err).Msg("error setting up storage")
		t.FailNow()
	}
	return strg, func() {

	}
}

func Test_StorageImplementations(xt *testing.T) {
	ctx := context.Background()

	impl := []struct {
		name  string
		strg  types.Storage
		clnup func()
	}{}
	pg, pgc := setupPostgres(ctx, xt)
	impl = append(impl, struct {
		name  string
		strg  types.Storage
		clnup func()
	}{"postgres", pg, pgc})
	sql, sqlc := setupSqlite(ctx, xt)
	impl = append(impl, struct {
		name  string
		strg  types.Storage
		clnup func()
	}{"sqlite", sql, sqlc})

	for _, imp := range impl {
		strg := imp.strg
		defer imp.clnup()
		xt.Run(imp.name, func(t *testing.T) {
			t.Run("CRUD of log", func(t *testing.T) {
				userid := "jimbloggs"
				ts := mustParseTime("2006-01-02 15:04:05", "2020-11-12 08:00:00")
				te := mustParseTime("2006-01-02 15:04:05", "2020-11-12 09:12:00")
				id, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "My Food Log",
					Labels:    []string{},
					TimeStart: ts,
					TimeEnd:   te,
					Metrics: map[string]float64{
						"cals": 123,
						"hap":  456,
					},
				})
				require.NoError(t, err)

				strd, err := strg.GetFoodLogEntry(ctx, types.GetFoodLogEntryParams{
					UserID: userid,
					ID:     *id,
				})

				require.NoError(t, err)
				assert.Equal(t, "My Food Log", strd.Name)
				assert.Equal(t, ts, strd.TimeStart)
				assert.Equal(t, te, strd.TimeEnd)
				assert.Equal(t, float64(123), strd.Metrics["cals"])
				assert.Equal(t, float64(456), strd.Metrics["hap"])

				err = strg.UpdateFoodLogEntry(ctx, types.UpdateFoodLogEntryParams{
					ID:     *id,
					UserID: userid,
					Name:   "My Updated Name",
					Labels: []string{},
					Metrics: map[string]float64{
						"cals": 765,
					},
					TimeStart: ts.Add(time.Hour),
					TimeEnd:   te.Add(2 * time.Hour),
				})
				require.NoError(t, err)

				strd, err = strg.GetFoodLogEntry(ctx, types.GetFoodLogEntryParams{
					UserID: userid,
					ID:     *id,
				})

				require.NoError(t, err)
				assert.Equal(t, "My Updated Name", strd.Name)
				assert.Equal(t, ts.Add(time.Hour), strd.TimeStart)
				assert.Equal(t, te.Add(2*time.Hour), strd.TimeEnd)
				assert.Equal(t, float64(765), strd.Metrics["cals"])
				assert.Equal(t, float64(0), strd.Metrics["hap"])

				err = strg.DeleteFoodLogEntry(ctx, types.DeleteFoodLogEntryParams{
					UserID: userid,
					ID:     *id,
				})
				require.NoError(t, err)

				strd, err = strg.GetFoodLogEntry(ctx, types.GetFoodLogEntryParams{
					UserID: userid,
					ID:     *id,
				})

				require.NoError(t, err)
				assert.NotNil(t, strd.DeletedAt)
				// deleted entries are anonymised on delete
				assert.Equal(t, "", strd.Name)
				assert.Empty(t, strd.Labels)

				lst, err := strg.QueryFoodLogEntries(ctx, types.QueryFoodLogEntriesParams{
					UserID:    userid,
					TimeStart: ts.Add(time.Hour * -1),
					TimeEnd:   ts.Add(time.Hour * 5),
				})
				require.NoError(t, err)
				assert.Len(t, lst, 0)
			})

			t.Run("Create with client-supplied id", func(t *testing.T) {
				userid := "client-id-user"
				ts := mustParseTime("2006-01-02 15:04:05", "2020-11-12 08:00:00")
				te := mustParseTime("2006-01-02 15:04:05", "2020-11-12 09:12:00")
				clientID := uuid.NewString()
				id, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					ID:        clientID,
					Name:      "Client ided",
					Labels:    []string{},
					TimeStart: ts,
					TimeEnd:   te,
					Metrics:   map[string]float64{"cals": 1},
				})
				require.NoError(t, err)
				assert.Equal(t, clientID, id.String())

				strd, err := strg.GetFoodLogEntry(ctx, types.GetFoodLogEntryParams{
					UserID: userid,
					ID:     *id,
				})
				require.NoError(t, err)
				assert.Equal(t, "Client ided", strd.Name)
			})

			t.Run("QueryAllFoodLogEntries returns everything non-deleted including metricless", func(t *testing.T) {
				userid := "query-all-user"
				other := "query-all-other"
				base := mustParseTime("2006-01-02 15:04:05", "2020-11-12 08:00:00")

				withMetrics, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "With metrics",
					Labels:    []string{},
					TimeStart: base,
					TimeEnd:   base.Add(time.Hour),
					Metrics:   map[string]float64{"cals": 1},
				})
				require.NoError(t, err)
				toDelete, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "Deleted later",
					Labels:    []string{},
					TimeStart: base.Add(time.Hour),
					TimeEnd:   base.Add(2 * time.Hour),
					Metrics:   map[string]float64{"cals": 2},
				})
				require.NoError(t, err)
				metricless, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "No metrics",
					Labels:    []string{},
					TimeStart: base.Add(2 * time.Hour),
					TimeEnd:   base.Add(3 * time.Hour),
					Metrics:   map[string]float64{},
				})
				require.NoError(t, err)
				otherUser, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    other,
					Name:      "Other user",
					Labels:    []string{},
					TimeStart: base,
					TimeEnd:   base.Add(time.Hour),
					Metrics:   map[string]float64{"cals": 9},
				})
				require.NoError(t, err)

				require.NoError(t, strg.DeleteFoodLogEntry(ctx, types.DeleteFoodLogEntryParams{
					UserID: userid,
					ID:     *toDelete,
				}))

				lst, err := strg.QueryAllFoodLogEntries(ctx, userid)
				require.NoError(t, err)

				byID := map[uuid.UUID]types.UserFoodlogentry{}
				for _, e := range lst {
					byID[e.ID] = e
				}
				assert.Len(t, lst, 2)
				assert.Contains(t, byID, *withMetrics)
				assert.Contains(t, byID, *metricless)
				assert.NotContains(t, byID, *toDelete)
				assert.NotContains(t, byID, *otherUser)

				assert.Equal(t, float64(1), byID[*withMetrics].Metrics["cals"])
				assert.Empty(t, byID[*metricless].Metrics)
			})

			t.Run("Day queries and exports include metricless entries", func(t *testing.T) {
				userid := "metricless-user"
				ts := mustParseTime("2006-01-02 15:04:05", "2020-11-12 08:00:00")
				te := mustParseTime("2006-01-02 15:04:05", "2020-11-12 09:00:00")
				id, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "No metrics",
					Labels:    []string{},
					TimeStart: ts,
					TimeEnd:   te,
					Metrics:   map[string]float64{},
				})
				require.NoError(t, err)

				lst, err := strg.QueryFoodLogEntries(ctx, types.QueryFoodLogEntriesParams{
					UserID:    userid,
					TimeStart: ts.Add(-time.Hour),
					TimeEnd:   te.Add(time.Hour),
				})
				require.NoError(t, err)
				require.Len(t, lst, 1, "entries without metric rows must appear in day queries")
				assert.Equal(t, *id, lst[0].ID)
				assert.Empty(t, lst[0].Metrics)

				exported, err := strg.ExportFoodLogEntries(ctx, userid)
				require.NoError(t, err)
				require.Len(t, exported, 1, "entries without metric rows must appear in exports")
				assert.Empty(t, exported[0].Metrics)
			})

			t.Run("Update non-existent log returns error", func(t *testing.T) {
				userid := "jimbloggs"
				ts := mustParseTime("2006-01-02 15:04:05", "2020-11-12 08:00:00")
				te := mustParseTime("2006-01-02 15:04:05", "2020-11-12 09:12:00")
				err := strg.UpdateFoodLogEntry(ctx, types.UpdateFoodLogEntryParams{
					ID:        uuid.New(),
					UserID:    userid,
					Name:      "My Food Log",
					Labels:    []string{},
					TimeStart: ts,
					TimeEnd:   te,
					Metrics: map[string]float64{
						"cals": 123,
						"hap":  456,
					},
				})
				require.Error(t, err)
				assert.Equal(t, types.ErrNotFound, err)
			})

			t.Run("Test export", func(t *testing.T) {
				userid := "exportbloggs"
				ts := mustParseTime("2006-01-02 15:04:05", "2020-11-12 08:00:00")
				te := mustParseTime("2006-01-02 15:04:05", "2020-11-12 09:12:00")
				id1, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "My Food Log 1",
					Labels:    []string{},
					TimeStart: ts,
					TimeEnd:   te,
					Metrics: map[string]float64{
						"cals": 123,
						"hap":  456,
					},
				})
				require.NoError(t, err)
				id2, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "My Food Log 2",
					Labels:    []string{},
					TimeStart: ts.Add(time.Hour),
					TimeEnd:   te.Add(time.Hour),
					Metrics: map[string]float64{
						"cals": 234,
						"hap":  567,
					},
				})
				require.NoError(t, err)
				id3, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "My Food Log 3",
					Labels:    []string{},
					TimeStart: ts.Add(time.Hour * 2),
					TimeEnd:   te.Add(time.Hour * 2),
					Metrics: map[string]float64{
						"cals": 345,
						"hap":  678,
					},
				})
				require.NoError(t, err)

				exprt, err := strg.ExportFoodLogEntries(ctx, userid)

				require.NoError(t, err)
				require.Len(t, exprt, 3)
				assert.Equal(t, *id1, exprt[0].ID)
				assert.Equal(t, float64(123), exprt[0].Metrics["cals"])
				assert.Equal(t, *id2, exprt[1].ID)
				assert.Equal(t, float64(234), exprt[1].Metrics["cals"])
				assert.Equal(t, *id3, exprt[2].ID)
				assert.Equal(t, float64(678), exprt[2].Metrics["hap"])
			})

			t.Run("Test query", func(t *testing.T) {
				userid := "querybloggs"
				ts := mustParseTime("2006-01-02 15:04:05", "2020-11-12 08:00:00")
				te := mustParseTime("2006-01-02 15:04:05", "2020-11-12 09:12:00")
				id1, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "My Food Log 1",
					Labels:    []string{},
					TimeStart: ts,
					TimeEnd:   te,
					Metrics: map[string]float64{
						"cals": 123,
						"hap":  456,
					},
				})
				require.NoError(t, err)
				id2, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "My Food Log 2",
					Labels:    []string{},
					TimeStart: ts.Add(time.Hour),
					TimeEnd:   te.Add(time.Hour),
					Metrics: map[string]float64{
						"cals": 234,
						"hap":  567,
					},
				})
				require.NoError(t, err)
				id3, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
					UserID:    userid,
					Name:      "My Food Log 3",
					Labels:    []string{},
					TimeStart: ts.Add(time.Hour * 2),
					TimeEnd:   te.Add(time.Hour * 2),
					Metrics: map[string]float64{
						"cals": 345,
						"hap":  678,
					},
				})
				require.NoError(t, err)

				exprt, err := strg.QueryFoodLogEntries(ctx, types.QueryFoodLogEntriesParams{
					UserID:    userid,
					TimeStart: ts.Add(-time.Hour),
					TimeEnd:   te.Add(time.Hour * 3),
				})

				require.NoError(t, err)
				require.Len(t, exprt, 3)
				assert.Equal(t, *id1, exprt[0].ID)
				assert.Equal(t, float64(123), exprt[0].Metrics["cals"])
				assert.Equal(t, *id2, exprt[1].ID)
				assert.Equal(t, float64(234), exprt[1].Metrics["cals"])
				assert.Equal(t, *id3, exprt[2].ID)
				assert.Equal(t, float64(678), exprt[2].Metrics["hap"])

				exprt, err = strg.QueryFoodLogEntries(ctx, types.QueryFoodLogEntriesParams{
					UserID:    userid,
					TimeStart: exprt[1].TimeStart.Add(-time.Minute),
					TimeEnd:   exprt[1].TimeEnd.Add(time.Minute),
				})
				require.NoError(t, err)
				require.Len(t, exprt, 1)
				assert.Equal(t, *id2, exprt[0].ID)
				assert.Equal(t, float64(234), exprt[0].Metrics["cals"])
			})

			t.Run("CRD of API Keys", func(t *testing.T) {
				jbuserid := "jim-bob"
				el, err := strg.ListUserApiKeys(ctx, jbuserid)
				require.NoError(t, err)
				assert.Len(t, el, 0)

				nid, err := strg.CreateUserApiKey(ctx, jbuserid, "Somewhere", "some-hashed-salted-string", "some-salt")

				require.NoError(t, err)
				assert.NotNil(t, nid, 0)

				l, err := strg.ListUserApiKeys(ctx, jbuserid)
				require.NoError(t, err)
				assert.Len(t, l, 1)
				assert.Equal(t, l[0].Id, nid)

				k, err := strg.GetApiKey(ctx, nid)
				require.NoError(t, err)
				assert.Equal(t, k.Id, nid)
				assert.Equal(t, k.UserId, jbuserid)
				assert.Equal(t, k.Label, "Somewhere")
				assert.Equal(t, k.SaltedHashedKey, "some-hashed-salted-string")
				assert.Equal(t, k.Salt, "some-salt")
				assert.False(t, k.CreatedAt.IsZero())

				deleted, err := strg.DeleteUserApiKey(ctx, jbuserid, nid)
				require.NoError(t, err)
				assert.True(t, deleted)

				el, err = strg.ListUserApiKeys(ctx, jbuserid)
				require.NoError(t, err)
				assert.Len(t, el, 0)

			})

			t.Run("API Key isolation and delete outcomes", func(t *testing.T) {
				owner := "key-owner"
				other := "key-peeker"

				nid, err := strg.CreateUserApiKey(ctx, owner, "Theirs", "h1", "s1")
				require.NoError(t, err)

				deleted, err := strg.DeleteUserApiKey(ctx, other, nid)
				require.NoError(t, err)
				assert.False(t, deleted)

				l, err := strg.ListUserApiKeys(ctx, owner)
				require.NoError(t, err)
				require.Len(t, l, 1)
				assert.Equal(t, nid, l[0].Id)

				deleted, err = strg.DeleteUserApiKey(ctx, owner, uuid.New())
				require.NoError(t, err)
				assert.False(t, deleted)

				deleted, err = strg.DeleteUserApiKey(ctx, owner, nid)
				require.NoError(t, err)
				assert.True(t, deleted)
			})

			t.Run("API Keys are listed oldest first", func(t *testing.T) {
				uid := "key-order-user"

				first, err := strg.CreateUserApiKey(ctx, uid, "first", "h1", "s1")
				require.NoError(t, err)

				time.Sleep(1100 * time.Millisecond)

				second, err := strg.CreateUserApiKey(ctx, uid, "second", "h2", "s2")
				require.NoError(t, err)

				l, err := strg.ListUserApiKeys(ctx, uid)
				require.NoError(t, err)
				require.Len(t, l, 2)
				assert.Equal(t, first, l[0].Id)
				assert.Equal(t, second, l[1].Id)
				assert.False(t, l[0].CreatedAt.IsZero())
			})
		})
	}

}

func mustParseTime(fmt, str string) time.Time {
	t, err := time.Parse(fmt, str)
	if err != nil {
		panic(err)
	}
	return t
}
