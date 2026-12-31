package sync

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	KindUpsert = "upsert"
	KindDelete = "delete"
)

type DirtyEntry struct {
	ID         string
	Kind       string
	EnqueuedAt time.Time
}

type Outbox struct {
	db     *sql.DB
	userID string
}

func OpenOutbox(db *sql.DB, userID string) (*Outbox, error) {
	o := &Outbox{db: db, userID: userID}
	for _, stmt := range outboxSchema {
		if _, err := db.Exec(stmt); err != nil {
			return nil, err
		}
	}
	return o, nil
}

var outboxSchema = []string{
	`CREATE TABLE IF NOT EXISTS sync_outbox (
		user_id TEXT NOT NULL,
		id TEXT NOT NULL,
		kind TEXT NOT NULL,
		enqueued_at TEXT NOT NULL,
		PRIMARY KEY (user_id, id)
	)`,
	`CREATE TABLE IF NOT EXISTS sync_pushed (
		user_id TEXT NOT NULL,
		id TEXT NOT NULL,
		pushed_at TEXT NOT NULL,
		PRIMARY KEY (user_id, id)
	)`,
	`CREATE TABLE IF NOT EXISTS sync_state (
		user_id TEXT NOT NULL,
		key TEXT NOT NULL,
		value TEXT NOT NULL,
		PRIMARY KEY (user_id, key)
	)`,
}

func (o *Outbox) Enqueue(ctx context.Context, id string, kind string) error {
	_, err := o.db.ExecContext(ctx,
		`INSERT INTO sync_outbox (user_id, id, kind, enqueued_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (user_id, id) DO UPDATE SET kind = excluded.kind`,
		o.userID, id, kind, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (o *Outbox) EnqueueDelete(ctx context.Context, id string) error {
	pushed, err := o.IsPushed(ctx, id)
	if err != nil {
		return err
	}
	if !pushed {
		return o.Remove(ctx, id)
	}
	return o.Enqueue(ctx, id, KindDelete)
}

func (o *Outbox) Remove(ctx context.Context, id string) error {
	_, err := o.db.ExecContext(ctx,
		`DELETE FROM sync_outbox WHERE user_id = ? AND id = ?`, o.userID, id)
	return err
}

func (o *Outbox) List(ctx context.Context) ([]DirtyEntry, error) {
	rows, err := o.db.QueryContext(ctx,
		`SELECT id, kind, enqueued_at FROM sync_outbox WHERE user_id = ? ORDER BY enqueued_at, rowid`,
		o.userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []DirtyEntry
	for rows.Next() {
		var e DirtyEntry
		var enqueuedAt string
		if err := rows.Scan(&e.ID, &e.Kind, &enqueuedAt); err != nil {
			return nil, err
		}
		e.EnqueuedAt, _ = time.Parse(time.RFC3339Nano, enqueuedAt)
		result = append(result, e)
	}
	return result, rows.Err()
}

func (o *Outbox) DirtyIDSet(ctx context.Context) (map[string]bool, error) {
	entries, err := o.List(ctx)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(entries))
	for _, e := range entries {
		set[e.ID] = true
	}
	return set, nil
}

func (o *Outbox) Count(ctx context.Context) (int, error) {
	var n int
	err := o.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sync_outbox WHERE user_id = ?`, o.userID).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (o *Outbox) MarkPushed(ctx context.Context, id string) error {
	_, err := o.db.ExecContext(ctx,
		`INSERT INTO sync_pushed (user_id, id, pushed_at) VALUES (?, ?, ?)
		 ON CONFLICT (user_id, id) DO UPDATE SET pushed_at = excluded.pushed_at`,
		o.userID, id, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (o *Outbox) IsPushed(ctx context.Context, id string) (bool, error) {
	var n int
	err := o.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sync_pushed WHERE user_id = ? AND id = ?`, o.userID, id).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (o *Outbox) GetState(ctx context.Context, key string) (string, error) {
	var value string
	err := o.db.QueryRowContext(ctx,
		`SELECT value FROM sync_state WHERE user_id = ? AND key = ?`, o.userID, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

func (o *Outbox) SetState(ctx context.Context, key string, value string) error {
	_, err := o.db.ExecContext(ctx,
		`INSERT INTO sync_state (user_id, key, value) VALUES (?, ?, ?)
		 ON CONFLICT (user_id, key) DO UPDATE SET value = excluded.value`,
		o.userID, key, value)
	return err
}
