package sqlite_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/openhealthsuite/diary/internal/config"
	sqlite "github.com/openhealthsuite/diary/internal/storage/sqlite3"
	"github.com/openhealthsuite/diary/internal/storage/types"
	"github.com/stretchr/testify/require"
)

func Test_MigrationsTest_DoubleMigration(t *testing.T) {
	sharedDb := filepath.Join(t.TempDir(), "ofd-e2e.sqlite")
	s, err := sqlite.SetupSqlite(&config.ServerConfiguration{
		SqliteFile: sharedDb,
	})
	require.NoError(t, err)
	id, err := s.CreateFoodLogEntry(t.Context(), types.CreateFoodLogEntryParams{
		UserID:    "joe",
		Name:      "askdm",
		Labels:    []string{},
		TimeStart: time.Now(),
		TimeEnd:   time.Now().Add(time.Hour),
		Metrics:   map[string]float64{},
	})
	require.NoError(t, err)

	ss, err := sqlite.SetupSqlite(&config.ServerConfiguration{
		SqliteFile: sharedDb,
	})
	require.NoError(t, err)

	ufl, err := ss.GetFoodLogEntry(t.Context(), types.GetFoodLogEntryParams{
		UserID: "joe",
		ID:     *id,
	})
	require.NoError(t, err)
	require.NotNil(t, ufl)
}
