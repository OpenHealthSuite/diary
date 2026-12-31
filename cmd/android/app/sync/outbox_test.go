package sync

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/openhealthsuite/diary/internal/config"
	sqlitestorage "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestOutbox(t *testing.T, userID string) (*Outbox, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "diary.sqlite")
	stg, err := sqlitestorage.SetupSqlite(&config.ServerConfiguration{SqliteFile: dbPath})
	require.NoError(t, err)
	sqliteStg, ok := stg.(*sqlitestorage.Sqlite3Storage)
	require.True(t, ok)
	outbox, err := OpenOutbox(sqliteStg.Db, userID)
	require.NoError(t, err)
	return outbox, dbPath
}

func Test_Outbox_EnqueueListRemove(t *testing.T) {
	ctx := context.Background()
	outbox, _ := newTestOutbox(t, "user-a")

	require.NoError(t, outbox.Enqueue(ctx, "id-1", KindUpsert))
	require.NoError(t, outbox.Enqueue(ctx, "id-2", KindDelete))

	entries, err := outbox.List(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "id-1", entries[0].ID)
	assert.Equal(t, KindUpsert, entries[0].Kind)
	assert.Equal(t, "id-2", entries[1].ID)
	assert.Equal(t, KindDelete, entries[1].Kind)

	count, err := outbox.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	require.NoError(t, outbox.Remove(ctx, "id-1"))
	count, err = outbox.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func Test_Outbox_EnqueueIsLatestStatePerRecord(t *testing.T) {
	ctx := context.Background()
	outbox, _ := newTestOutbox(t, "user-a")

	require.NoError(t, outbox.Enqueue(ctx, "id-1", KindUpsert))
	require.NoError(t, outbox.Enqueue(ctx, "id-1", KindDelete))

	entries, err := outbox.List(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, KindDelete, entries[0].Kind)

	dirty, err := outbox.DirtyIDSet(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"id-1": true}, dirty)
}

func Test_Outbox_EnqueueDeleteOnlyWhenPushed(t *testing.T) {
	ctx := context.Background()
	outbox, _ := newTestOutbox(t, "user-a")

	require.NoError(t, outbox.Enqueue(ctx, "id-1", KindUpsert))

	require.NoError(t, outbox.EnqueueDelete(ctx, "id-1"))
	entries, err := outbox.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, entries, "deleting a never-pushed record should leave nothing to send")

	require.NoError(t, outbox.Enqueue(ctx, "id-2", KindUpsert))
	require.NoError(t, outbox.MarkPushed(ctx, "id-2"))
	require.NoError(t, outbox.EnqueueDelete(ctx, "id-2"))
	entries, err = outbox.List(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "id-2", entries[0].ID)
	assert.Equal(t, KindDelete, entries[0].Kind)
}

func Test_Outbox_MarkPushedIsIdempotent(t *testing.T) {
	ctx := context.Background()
	outbox, _ := newTestOutbox(t, "user-a")

	pushed, err := outbox.IsPushed(ctx, "id-1")
	require.NoError(t, err)
	assert.False(t, pushed)

	require.NoError(t, outbox.MarkPushed(ctx, "id-1"))
	require.NoError(t, outbox.MarkPushed(ctx, "id-1"))

	pushed, err = outbox.IsPushed(ctx, "id-1")
	require.NoError(t, err)
	assert.True(t, pushed)
}

func Test_Outbox_StateRoundTrip(t *testing.T) {
	ctx := context.Background()
	outbox, _ := newTestOutbox(t, "user-a")

	missing, err := outbox.GetState(ctx, "nope")
	require.NoError(t, err)
	assert.Equal(t, "", missing)

	require.NoError(t, outbox.SetState(ctx, "key", "value-1"))
	require.NoError(t, outbox.SetState(ctx, "key", "value-2"))
	stored, err := outbox.GetState(ctx, "key")
	require.NoError(t, err)
	assert.Equal(t, "value-2", stored)
}

func Test_Outbox_IsPerUser(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "diary.sqlite")
	stg, err := sqlitestorage.SetupSqlite(&config.ServerConfiguration{SqliteFile: dbPath})
	require.NoError(t, err)
	sqliteStg := stg.(*sqlitestorage.Sqlite3Storage)

	outboxA, err := OpenOutbox(sqliteStg.Db, "user-a")
	require.NoError(t, err)
	outboxB, err := OpenOutbox(sqliteStg.Db, "user-b")
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, outboxA.Enqueue(ctx, "id-1", KindUpsert))

	countA, err := outboxA.Count(ctx)
	require.NoError(t, err)
	countB, err := outboxB.Count(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, countA)
	assert.Equal(t, 0, countB)
}

func Test_Outbox_SurvivesReopen(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "diary.sqlite")

	stg, err := sqlitestorage.SetupSqlite(&config.ServerConfiguration{SqliteFile: dbPath})
	require.NoError(t, err)
	first, err := OpenOutbox(stg.(*sqlitestorage.Sqlite3Storage).Db, "user-a")
	require.NoError(t, err)

	ctx := context.Background()
	require.NoError(t, first.Enqueue(ctx, "id-1", KindUpsert))
	require.NoError(t, first.MarkPushed(ctx, "id-2"))
	require.NoError(t, first.SetState(ctx, "last_sync", "watermark-value"))

	reopenedStg, err := sqlitestorage.SetupSqlite(&config.ServerConfiguration{SqliteFile: dbPath})
	require.NoError(t, err)
	reopened, err := OpenOutbox(reopenedStg.(*sqlitestorage.Sqlite3Storage).Db, "user-a")
	require.NoError(t, err)

	entries, err := reopened.List(ctx)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "id-1", entries[0].ID)

	pushed, err := reopened.IsPushed(ctx, "id-2")
	require.NoError(t, err)
	assert.True(t, pushed)

	state, err := reopened.GetState(ctx, "last_sync")
	require.NoError(t, err)
	assert.Equal(t, "watermark-value", state)
}
