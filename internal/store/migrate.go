package store

import (
	"context"
	"fmt"
)

func (s *Store) migrateP0(ctx context.Context) error {
	if err := s.execIgnoreExists(ctx, `
		CREATE TABLE IF NOT EXISTS session_turns (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id TEXT NOT NULL,
			turn_index INTEGER NOT NULL,
			user_prompt TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT (datetime('now')),
			UNIQUE(session_id, turn_index)
		)`); err != nil {
		return err
	}
	if err := s.execIgnoreExists(ctx, `CREATE INDEX IF NOT EXISTS idx_session_turns_session ON session_turns(session_id)`); err != nil {
		return err
	}

	columns := []struct {
		table  string
		column string
		def    string
	}{
		{"sessions", "current_turn_index", "INTEGER NOT NULL DEFAULT -1"},
		{"traces", "user_prompt", "TEXT NOT NULL DEFAULT ''"},
		{"traces", "turn_index", "INTEGER NOT NULL DEFAULT -1"},
	}
	for _, col := range columns {
		ok, err := s.hasColumn(ctx, col.table, col.column)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		stmt := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", col.table, col.column, col.def)
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate %s.%s: %w", col.table, col.column, err)
		}
	}
	return nil
}

func (s *Store) migrateP1(ctx context.Context) error {
	if err := s.execIgnoreExists(ctx, `CREATE INDEX IF NOT EXISTS idx_traces_session_turn ON traces(session_id, turn_index)`); err != nil {
		return err
	}
	ok, err := s.hasColumn(ctx, "sessions", "last_reflect_turn_index")
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `ALTER TABLE sessions ADD COLUMN last_reflect_turn_index INTEGER NOT NULL DEFAULT -1`); err != nil {
		return fmt.Errorf("migrate sessions.last_reflect_turn_index: %w", err)
	}
	return nil
}

func (s *Store) hasColumn(ctx context.Context, table, column string) (bool, error) {
	rows, err := s.db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dfltValue any
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) execIgnoreExists(ctx context.Context, stmt string) error {
	_, err := s.db.ExecContext(ctx, stmt)
	return err
}
