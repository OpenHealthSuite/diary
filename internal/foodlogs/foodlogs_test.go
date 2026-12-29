package foodlogs_test

import (
	"context"
	"encoding/csv"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openhealthsuite/diary/internal/config"
	"github.com/openhealthsuite/diary/internal/foodlogs"
	pgstr "github.com/openhealthsuite/diary/internal/storage/postgres"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/openhealthsuite/diary/internal/storage/types"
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

func createEntry(t *testing.T, ctx context.Context, strg types.Storage, userID, name string, start, end time.Time, labels []string, metrics map[string]float64) string {
	t.Helper()

	id, err := strg.CreateFoodLogEntry(ctx, types.CreateFoodLogEntryParams{
		UserID:    userID,
		Name:      name,
		Labels:    labels,
		TimeStart: start,
		TimeEnd:   end,
		Metrics:   metrics,
	})
	require.NoError(t, err)
	return id.String()
}

type erroringStorage struct {
	types.Storage
}

func (erroringStorage) QueryFoodLogEntries(ctx context.Context, arg types.QueryFoodLogEntriesParams) ([]types.UserFoodlogentry, error) {
	return nil, errors.New("storage unavailable")
}

func Test_FoodLogService(t *testing.T) {
	ctx := context.Background()

	t.Run("query methods propagate storage errors", func(t *testing.T) {
		failing, err := foodlogs.NewFoodLogService(erroringStorage{})
		require.NoError(t, err)

		_, err = failing.GetLogsForDate(ctx, "some-user", time.Now())
		assert.Error(t, err)

		_, err = failing.GetLogsBetweenDateTimes(ctx, "some-user", time.Now(), time.Now().Add(time.Hour))
		assert.Error(t, err)
	})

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

			svc, err := foodlogs.NewFoodLogService(imp.strg)
			require.NoError(t, err)

			t.Run("GetLogsForDate returns only the day's entries sorted by start time", func(t *testing.T) {
				userid := "day-user"
				day := time.Date(2024, time.March, 15, 0, 0, 0, 0, time.UTC)

				middayID := createEntry(t, ctx, imp.strg, userid, "Midday", day.Add(12*time.Hour), day.Add(13*time.Hour), []string{}, map[string]float64{"cals": 2})
				eodID := createEntry(t, ctx, imp.strg, userid, "End of day", day.Add(23*time.Hour), day.Add(23*time.Hour+30*time.Minute), []string{}, map[string]float64{"cals": 3})
				sodID := createEntry(t, ctx, imp.strg, userid, "Start of day", day, day.Add(30*time.Minute), []string{}, map[string]float64{"cals": 1})
				createEntry(t, ctx, imp.strg, userid, "Previous day", day.AddDate(0, 0, -1).Add(10*time.Hour), day.AddDate(0, 0, -1).Add(11*time.Hour), []string{}, map[string]float64{"cals": 4})
				createEntry(t, ctx, imp.strg, userid, "Next day", day.AddDate(0, 0, 1), day.AddDate(0, 0, 1).Add(time.Hour), []string{}, map[string]float64{"cals": 5})
				createEntry(t, ctx, imp.strg, userid, "Spans midnight", day.Add(23*time.Hour+30*time.Minute), day.AddDate(0, 0, 1).Add(30*time.Minute), []string{}, map[string]float64{"cals": 6})
				createEntry(t, ctx, imp.strg, "other-user", "Someone else's lunch", day.Add(12*time.Hour+30*time.Minute), day.Add(13*time.Hour+30*time.Minute), []string{}, map[string]float64{"cals": 7})

				logs, err := svc.GetLogsForDate(ctx, userid, day.Add(8*time.Hour))
				require.NoError(t, err)
				require.Len(t, logs, 3)
				assert.Equal(t, sodID, logs[0].ID)
				assert.Equal(t, middayID, logs[1].ID)
				assert.Equal(t, eodID, logs[2].ID)
				for i := 1; i < len(logs); i++ {
					assert.True(t, logs[i-1].TimeStart.Before(logs[i].TimeStart))
				}

				emptyLogs, err := svc.GetLogsForDate(ctx, userid, time.Date(2025, time.January, 1, 12, 0, 0, 0, time.UTC))
				require.NoError(t, err)
				assert.Len(t, emptyLogs, 0)
			})

			t.Run("GetLogsBetweenDateTimes returns entries contained in the range sorted by start time", func(t *testing.T) {
				userid := "range-user"
				day := time.Date(2024, time.March, 15, 0, 0, 0, 0, time.UTC)

				sodID := createEntry(t, ctx, imp.strg, userid, "Start of day", day, day.Add(30*time.Minute), []string{}, map[string]float64{"cals": 1})
				middayID := createEntry(t, ctx, imp.strg, userid, "Midday", day.Add(12*time.Hour), day.Add(13*time.Hour), []string{}, map[string]float64{"cals": 2})
				eodID := createEntry(t, ctx, imp.strg, userid, "End of day", day.Add(23*time.Hour), day.Add(23*time.Hour+30*time.Minute), []string{}, map[string]float64{"cals": 3})
				prevID := createEntry(t, ctx, imp.strg, userid, "Previous day", day.AddDate(0, 0, -1).Add(10*time.Hour), day.AddDate(0, 0, -1).Add(11*time.Hour), []string{}, map[string]float64{"cals": 4})
				spansID := createEntry(t, ctx, imp.strg, userid, "Spans midnight", day.Add(23*time.Hour+30*time.Minute), day.AddDate(0, 0, 1).Add(30*time.Minute), []string{}, map[string]float64{"cals": 5})
				nextID := createEntry(t, ctx, imp.strg, userid, "Next day", day.AddDate(0, 0, 1), day.AddDate(0, 0, 1).Add(time.Hour), []string{}, map[string]float64{"cals": 6})
				createEntry(t, ctx, imp.strg, "other-user", "Someone else's lunch", day.Add(12*time.Hour+30*time.Minute), day.Add(13*time.Hour+30*time.Minute), []string{}, map[string]float64{"cals": 7})

				logs, err := svc.GetLogsBetweenDateTimes(ctx, userid, day, day.AddDate(0, 0, 1))
				require.NoError(t, err)
				require.Len(t, logs, 3)
				assert.Equal(t, sodID, logs[0].ID)
				assert.Equal(t, middayID, logs[1].ID)
				assert.Equal(t, eodID, logs[2].ID)

				wideLogs, err := svc.GetLogsBetweenDateTimes(ctx, userid, day.AddDate(0, 0, -1), day.AddDate(0, 0, 2))
				require.NoError(t, err)
				require.Len(t, wideLogs, 6)
				assert.Equal(t, []string{prevID, sodID, middayID, eodID, spansID, nextID}, []string{wideLogs[0].ID, wideLogs[1].ID, wideLogs[2].ID, wideLogs[3].ID, wideLogs[4].ID, wideLogs[5].ID})

				emptyLogs, err := svc.GetLogsBetweenDateTimes(ctx, userid, time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, time.January, 2, 0, 0, 0, 0, time.UTC))
				require.NoError(t, err)
				assert.Len(t, emptyLogs, 0)
			})

			t.Run("GetLog returns the stored entry", func(t *testing.T) {
				userid := "get-user"
				ts := time.Date(2024, time.March, 15, 8, 0, 0, 0, time.UTC)
				te := time.Date(2024, time.March, 15, 8, 30, 0, 0, time.UTC)
				id := createEntry(t, ctx, imp.strg, userid, "Breakfast", ts, te, []string{"some label", "other label"}, map[string]float64{"cals": 123, "hap": 456})

				logEntry, err := svc.GetLog(ctx, userid, id)
				require.NoError(t, err)
				assert.Equal(t, id, logEntry.ID)
				assert.Equal(t, userid, logEntry.UserID)
				assert.Equal(t, "Breakfast", logEntry.Name)
				assert.Equal(t, []string{"some label", "other label"}, logEntry.Labels)
				assert.Equal(t, map[string]float64{"cals": 123, "hap": 456}, logEntry.Metrics)
				assert.Equal(t, ts, logEntry.TimeStart)
				assert.Equal(t, te, logEntry.TimeEnd)
				assert.False(t, logEntry.CreatedAt.IsZero())
				assert.False(t, logEntry.UpdatedAt.IsZero())

				_, err = svc.GetLog(ctx, userid, uuid.NewString())
				assert.ErrorIs(t, err, foodlogs.ErrNotFound)

				_, err = svc.GetLog(ctx, "other-user", id)
				assert.ErrorIs(t, err, foodlogs.ErrNotFound)

				_, err = svc.GetLog(ctx, userid, "not-a-uuid")
				assert.Error(t, err)

				deletedID := createEntry(t, ctx, imp.strg, userid, "Deleted entry", ts, te, []string{}, map[string]float64{"cals": 1})
				require.NoError(t, svc.DeleteLog(ctx, userid, deletedID))

				_, err = svc.GetLog(ctx, userid, deletedID)
				assert.ErrorIs(t, err, foodlogs.ErrDeleted)
			})

			t.Run("UpdateLog merges partial updates", func(t *testing.T) {
				userid := "update-user"
				ts := time.Date(2024, time.March, 15, 8, 0, 0, 0, time.UTC)
				te := time.Date(2024, time.March, 15, 8, 30, 0, 0, time.UTC)
				id := createEntry(t, ctx, imp.strg, userid, "Breakfast", ts, te, []string{"some label"}, map[string]float64{"cals": 123})

				newName := "Lunch"
				require.NoError(t, svc.UpdateLog(ctx, userid, id, foodlogs.UserFoodLogUpdate{Name: &newName}))

				renamed, err := svc.GetLog(ctx, userid, id)
				require.NoError(t, err)
				assert.Equal(t, "Lunch", renamed.Name)
				assert.Equal(t, []string{"some label"}, renamed.Labels)
				assert.Equal(t, map[string]float64{"cals": 123}, renamed.Metrics)
				assert.Equal(t, ts, renamed.TimeStart)
				assert.Equal(t, te, renamed.TimeEnd)

				newStart := ts.Add(time.Hour)
				newEnd := te.Add(time.Hour)
				require.NoError(t, svc.UpdateLog(ctx, userid, id, foodlogs.UserFoodLogUpdate{TimeStart: &newStart, TimeEnd: &newEnd}))

				moved, err := svc.GetLog(ctx, userid, id)
				require.NoError(t, err)
				assert.Equal(t, "Lunch", moved.Name)
				assert.Equal(t, newStart, moved.TimeStart)
				assert.Equal(t, newEnd, moved.TimeEnd)

				newMetrics := map[string]float64{"cals": 765}
				require.NoError(t, svc.UpdateLog(ctx, userid, id, foodlogs.UserFoodLogUpdate{Metrics: &newMetrics}))

				reMeasured, err := svc.GetLog(ctx, userid, id)
				require.NoError(t, err)
				assert.Equal(t, map[string]float64{"cals": 765}, reMeasured.Metrics)

				newLabels := []string{"new label"}
				require.NoError(t, svc.UpdateLog(ctx, userid, id, foodlogs.UserFoodLogUpdate{Labels: &newLabels}))

				reLabelled, err := svc.GetLog(ctx, userid, id)
				require.NoError(t, err)
				assert.Equal(t, []string{"new label"}, reLabelled.Labels)

				wholeName := "Dinner"
				wholeTime := time.Date(2024, time.March, 15, 18, 0, 0, 0, time.UTC)
				wholeEndTime := time.Date(2024, time.March, 15, 19, 0, 0, 0, time.UTC)
				wholeMetrics := map[string]float64{"cals": 999}
				require.NoError(t, svc.UpdateLog(ctx, userid, id, foodlogs.UserFoodLogUpdate{
					Name:      &wholeName,
					Labels:    &newLabels,
					TimeStart: &wholeTime,
					TimeEnd:   &wholeEndTime,
					Metrics:   &wholeMetrics,
				}))

				whole, err := svc.GetLog(ctx, userid, id)
				require.NoError(t, err)
				assert.Equal(t, "Dinner", whole.Name)
				assert.Equal(t, wholeTime, whole.TimeStart)
				assert.Equal(t, wholeEndTime, whole.TimeEnd)
				assert.Equal(t, map[string]float64{"cals": 999}, whole.Metrics)

				err = svc.UpdateLog(ctx, userid, uuid.NewString(), foodlogs.UserFoodLogUpdate{Name: &newName})
				assert.ErrorIs(t, err, foodlogs.ErrNotFound)

				err = svc.UpdateLog(ctx, "other-user", id, foodlogs.UserFoodLogUpdate{Name: &newName})
				assert.ErrorIs(t, err, foodlogs.ErrNotFound)

				err = svc.UpdateLog(ctx, userid, "not-a-uuid", foodlogs.UserFoodLogUpdate{Name: &newName})
				assert.Error(t, err)

				deletedID := createEntry(t, ctx, imp.strg, userid, "Deleted entry", ts, te, []string{}, map[string]float64{"cals": 1})
				require.NoError(t, svc.DeleteLog(ctx, userid, deletedID))
				err = svc.UpdateLog(ctx, userid, deletedID, foodlogs.UserFoodLogUpdate{Name: &newName})
				assert.ErrorIs(t, err, foodlogs.ErrDeleted)
			})

			t.Run("DeleteLog tombstones the entry", func(t *testing.T) {
				userid := "delete-user"
				ts := time.Date(2024, time.March, 15, 8, 0, 0, 0, time.UTC)
				te := time.Date(2024, time.March, 15, 8, 30, 0, 0, time.UTC)
				id := createEntry(t, ctx, imp.strg, userid, "Breakfast", ts, te, []string{"some label"}, map[string]float64{"cals": 123})

				require.NoError(t, svc.DeleteLog(ctx, userid, id))

				_, err = svc.GetLog(ctx, userid, id)
				assert.ErrorIs(t, err, foodlogs.ErrDeleted)

				logs, err := svc.GetLogsForDate(ctx, userid, time.Now())
				require.NoError(t, err)
				assert.Len(t, logs, 0)

				require.NoError(t, svc.DeleteLog(ctx, userid, id))

				require.NoError(t, svc.DeleteLog(ctx, userid, uuid.NewString()))

				err = svc.DeleteLog(ctx, userid, "not-a-uuid")
				assert.Error(t, err)
			})

			t.Run("CreateLog stores the entry and returns its id", func(t *testing.T) {
				userid := "create-user"
				ts := time.Date(2024, time.March, 15, 8, 0, 0, 0, time.UTC)
				te := time.Date(2024, time.March, 15, 8, 30, 0, 0, time.UTC)

				id, err := svc.CreateLog(ctx, userid, foodlogs.UserFoodLog{
					Name:      "Breakfast",
					Labels:    []string{"some label"},
					TimeStart: ts,
					TimeEnd:   te,
					Metrics:   map[string]float64{"cals": 123},
				})
				require.NoError(t, err)
				require.NotEmpty(t, id)

				entry, err := svc.GetLog(ctx, userid, id)
				require.NoError(t, err)
				assert.Equal(t, userid, entry.UserID)
				assert.Equal(t, "Breakfast", entry.Name)
				assert.Equal(t, []string{"some label"}, entry.Labels)
				assert.Equal(t, map[string]float64{"cals": 123}, entry.Metrics)
				assert.Equal(t, ts, entry.TimeStart)
				assert.Equal(t, te, entry.TimeEnd)
			})

			t.Run("ExportLogs writes the user's entries to a CSV file", func(t *testing.T) {
				userid := "export-user"
				ts := time.Date(2024, time.March, 15, 8, 0, 0, 0, time.UTC)
				te := time.Date(2024, time.March, 15, 8, 30, 0, 0, time.UTC)

				firstID := createEntry(t, ctx, imp.strg, userid, "First", ts, te, []string{"a label"}, map[string]float64{"cals": 1})
				secondID := createEntry(t, ctx, imp.strg, userid, "Second", ts.Add(time.Hour), te.Add(time.Hour), []string{}, map[string]float64{"cals": 2})
				createEntry(t, ctx, imp.strg, "other-user", "Not mine", ts, te, []string{}, map[string]float64{"cals": 3})

				export, err := svc.ExportLogs(ctx, userid)
				require.NoError(t, err)
				defer export.Close()
				defer os.Remove(export.Name())

				records, err := csv.NewReader(export).ReadAll()
				require.NoError(t, err)
				require.Len(t, records, 3)
				assert.Equal(t, []string{"id", "name", "timeStart", "timeEnd", "metrics", "labels"}, records[0])
				assert.Equal(t, []string{
					firstID,
					"First",
					ts.Format("2006-01-02T15:04:05Z"),
					te.Format("2006-01-02T15:04:05Z"),
					`{"cals":1}`,
					`["a label"]`,
				}, records[1])
				assert.Equal(t, []string{
					secondID,
					"Second",
					ts.Add(time.Hour).Format("2006-01-02T15:04:05Z"),
					te.Add(time.Hour).Format("2006-01-02T15:04:05Z"),
					`{"cals":2}`,
					`[]`,
				}, records[2])
			})

			t.Run("PurgeLogs empties the user's entries", func(t *testing.T) {
				userid := "purge-user"
				ts := time.Date(2024, time.March, 15, 8, 0, 0, 0, time.UTC)
				te := time.Date(2024, time.March, 15, 8, 30, 0, 0, time.UTC)

				createEntry(t, ctx, imp.strg, userid, "First", ts, te, []string{}, map[string]float64{"cals": 1})
				createEntry(t, ctx, imp.strg, userid, "Second", ts.Add(time.Hour), te.Add(time.Hour), []string{}, map[string]float64{"cals": 2})
				createEntry(t, ctx, imp.strg, "purge-other-user", "Not mine either", ts, te, []string{}, map[string]float64{"cals": 3})

				require.NoError(t, svc.PurgeLogs(ctx, userid))

				logs, err := svc.GetLogsBetweenDateTimes(ctx, userid, ts.Add(-time.Hour), te.Add(time.Hour))
				require.NoError(t, err)
				assert.Len(t, logs, 0)

				otherLogs, err := svc.GetLogsBetweenDateTimes(ctx, "purge-other-user", ts.Add(-time.Hour), te.Add(time.Hour))
				require.NoError(t, err)
				assert.Len(t, otherLogs, 1)

				require.NoError(t, svc.PurgeLogs(ctx, "never-stored-user"))
			})
		})
	}
}
