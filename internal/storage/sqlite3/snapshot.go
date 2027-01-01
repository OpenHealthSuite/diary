package sqlite

import (
	"context"
	"database/sql"
	"os"
)

func SnapshotToTempFile(ctx context.Context, dbPath string) (*os.File, error) {
	tmp, err := os.CreateTemp("", "diary-snapshot-*.sqlite")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	tmp.Close()
	os.Remove(tmpName)

	db, err := sql.Open(driverName, dbPath)
	if err != nil {
		os.Remove(tmpName)
		return nil, err
	}
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout=5000"); err != nil {
		db.Close()
		os.Remove(tmpName)
		return nil, err
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", tmpName); err != nil {
		db.Close()
		os.Remove(tmpName)
		return nil, err
	}
	db.Close()

	file, err := os.OpenFile(tmpName, os.O_RDWR, 0o600)
	if err != nil {
		os.Remove(tmpName)
		return nil, err
	}
	return file, nil
}
