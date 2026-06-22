package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

// Store wraps SQLite access for traces and sessions.
type Store struct {
	db *sql.DB
}

// Open opens or creates the database at path.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.configure(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) configure(ctx context.Context) error {
	pragmas := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
	}
	for _, p := range pragmas {
		if _, err := s.db.ExecContext(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, schemaSQL); err != nil {
		return err
	}
	if err := s.migrateP0(ctx); err != nil {
		return err
	}
	return s.migrateP1(ctx)
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// RecordUserPrompt stores a user prompt as a new session turn.
func (s *Store) RecordUserPrompt(ctx context.Context, sessionID, prompt string) (int, error) {
	if sessionID == "" {
		sessionID = "unknown"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return -1, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)

	var nextTurn int
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(turn_index), -1) + 1 FROM session_turns WHERE session_id = ?`, sessionID).Scan(&nextTurn)
	if err != nil {
		return -1, err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO session_turns (session_id, turn_index, user_prompt, created_at)
		VALUES (?, ?, ?, ?)`, sessionID, nextTurn, prompt, now)
	if err != nil {
		return -1, err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO sessions (session_id, started_at, current_turn_index, tool_count)
		VALUES (?, ?, ?, 0)
		ON CONFLICT(session_id) DO UPDATE SET current_turn_index = excluded.current_turn_index`,
		sessionID, now, nextTurn)
	if err != nil {
		return -1, err
	}

	if err := tx.Commit(); err != nil {
		return -1, err
	}
	return nextTurn, nil
}

// TurnContext returns the current turn index and user prompt for a session.
func (s *Store) TurnContext(ctx context.Context, sessionID string) (TurnContext, error) {
	var turnIndex int
	var userPrompt string
	err := s.db.QueryRowContext(ctx, `
		SELECT s.current_turn_index, COALESCE(st.user_prompt, '')
		FROM sessions s
		LEFT JOIN session_turns st ON st.session_id = s.session_id AND st.turn_index = s.current_turn_index
		WHERE s.session_id = ?`, sessionID).Scan(&turnIndex, &userPrompt)
	if err == sql.ErrNoRows {
		return TurnContext{TurnIndex: -1}, nil
	}
	if err != nil {
		return TurnContext{}, err
	}
	return TurnContext{TurnIndex: turnIndex, UserPrompt: userPrompt}, nil
}

// SessionSummaryText returns the stored session summary if any.
func (s *Store) SessionSummaryText(ctx context.Context, sessionID string) (string, error) {
	var summary string
	err := s.db.QueryRowContext(ctx, `SELECT summary FROM sessions WHERE session_id = ?`, sessionID).Scan(&summary)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return summary, err
}

// IngestTrace inserts a trace and updates session tool count.
func (s *Store) IngestTrace(ctx context.Context, tr Trace) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	created := tr.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}

	if tr.TurnIndex < 0 {
		var turnIndex int
		var userPrompt string
		err := tx.QueryRowContext(ctx, `
			SELECT s.current_turn_index, COALESCE(st.user_prompt, '')
			FROM sessions s
			LEFT JOIN session_turns st ON st.session_id = s.session_id AND st.turn_index = s.current_turn_index
			WHERE s.session_id = ?`, tr.SessionID).Scan(&turnIndex, &userPrompt)
		if err == nil && turnIndex >= 0 && userPrompt != "" {
			tr.TurnIndex = turnIndex
			tr.UserPrompt = userPrompt
		}
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO traces (session_id, turn, tool_name, input_summary, output_summary, success, skill_used, user_prompt, turn_index, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tr.SessionID, tr.Turn, tr.ToolName, tr.InputSummary, tr.OutputSummary, boolToInt(tr.Success), tr.SkillUsed,
		tr.UserPrompt, tr.TurnIndex, created.Format(time.RFC3339),
	)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO sessions (session_id, started_at, tool_count)
		VALUES (?, ?, 1)
		ON CONFLICT(session_id) DO UPDATE SET tool_count = tool_count + 1`,
		tr.SessionID, created.Format(time.RFC3339),
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// SessionToolCount returns tool count for a session.
func (s *Store) SessionToolCount(ctx context.Context, sessionID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT tool_count FROM sessions WHERE session_id = ?`, sessionID).Scan(&count)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return count, err
}

// LatestSessionID returns the session id of the most recent trace.
func (s *Store) LatestSessionID(ctx context.Context) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `
		SELECT session_id FROM traces ORDER BY id DESC LIMIT 1`).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

// TotalTraceCount returns total traces across all sessions.
func (s *Store) TotalTraceCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM traces`).Scan(&count)
	return count, err
}

// RecentTraces returns the last n traces for a session (or all if sessionID empty).
func (s *Store) RecentTraces(ctx context.Context, sessionID string, n int) ([]Trace, error) {
	query := `SELECT id, session_id, turn, tool_name, input_summary, output_summary, success, skill_used, user_prompt, turn_index, created_at
		FROM traces`
	args := []any{}
	if sessionID != "" {
		query += ` WHERE session_id = ?`
		args = append(args, sessionID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, n)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanTraces(rows)
}

// EndSession marks a session ended with optional summary.
func (s *Store) EndSession(ctx context.Context, summary SessionSummary) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (session_id, ended_at, summary, tool_count)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(session_id) DO UPDATE SET ended_at = excluded.ended_at, summary = excluded.summary`,
		summary.SessionID, now, summary.Summary, summary.ToolCount,
	)
	return err
}

// SaveSkillVersion records a skill version in DB.
func (s *Store) SaveSkillVersion(ctx context.Context, name, content, sessionID string) error {
	var version int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM skill_versions WHERE skill_name = ?`, name).Scan(&version)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO skill_versions (skill_name, content, source_session, version)
		VALUES (?, ?, ?, ?)`, name, content, sessionID, version)
	return err
}

// ListSkillVersions returns version history for a skill.
func (s *Store) ListSkillVersions(ctx context.Context, name string) ([]struct {
	Version   int
	Content   string
	CreatedAt string
}, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT version, content, created_at FROM skill_versions
		WHERE skill_name = ? ORDER BY version DESC`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []struct {
		Version   int
		Content   string
		CreatedAt string
	}
	for rows.Next() {
		var item struct {
			Version   int
			Content   string
			CreatedAt string
		}
		if err := rows.Scan(&item.Version, &item.Content, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// OpenTest opens an in-memory database for tests.
func OpenTest(ctx context.Context, t interface{ TempDir() string }) (*Store, error) {
	path := filepath.Join(t.TempDir(), "test.db")
	return Open(ctx, path)
}

// FormatSession returns a debug string.
func FormatSession(id string, count int) string {
	return fmt.Sprintf("%s (%d tools)", id, count)
}

// CurrentTurnIndex returns the active turn index for a session (-1 if none).
func (s *Store) CurrentTurnIndex(ctx context.Context, sessionID string) (int, error) {
	var idx int
	err := s.db.QueryRowContext(ctx, `SELECT current_turn_index FROM sessions WHERE session_id = ?`, sessionID).Scan(&idx)
	if err == sql.ErrNoRows {
		return -1, nil
	}
	return idx, err
}

// TurnTraceCount returns tool traces attached to a session turn.
func (s *Store) TurnTraceCount(ctx context.Context, sessionID string, turnIndex int) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM traces WHERE session_id = ? AND turn_index = ?`, sessionID, turnIndex).Scan(&count)
	return count, err
}

// TracesForTurn returns traces for one turn in chronological order.
func (s *Store) TracesForTurn(ctx context.Context, sessionID string, turnIndex int) ([]Trace, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, turn, tool_name, input_summary, output_summary, success, skill_used, user_prompt, turn_index, created_at
		FROM traces WHERE session_id = ? AND turn_index = ?
		ORDER BY id ASC`, sessionID, turnIndex)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTraces(rows)
}

// LastReflectTurnIndex returns the last turn index reflected for a session.
func (s *Store) LastReflectTurnIndex(ctx context.Context, sessionID string) (int, error) {
	var idx int
	err := s.db.QueryRowContext(ctx, `SELECT last_reflect_turn_index FROM sessions WHERE session_id = ?`, sessionID).Scan(&idx)
	if err == sql.ErrNoRows {
		return -1, nil
	}
	return idx, err
}

// MarkReflectTurn records that a turn was processed by reflect.
func (s *Store) MarkReflectTurn(ctx context.Context, sessionID string, turnIndex int) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (session_id, last_reflect_turn_index)
		VALUES (?, ?)
		ON CONFLICT(session_id) DO UPDATE SET last_reflect_turn_index = excluded.last_reflect_turn_index`,
		sessionID, turnIndex)
	return err
}

func scanTraces(rows *sql.Rows) ([]Trace, error) {
	var out []Trace
	for rows.Next() {
		var tr Trace
		var success int
		var created string
		if err := rows.Scan(&tr.ID, &tr.SessionID, &tr.Turn, &tr.ToolName, &tr.InputSummary, &tr.OutputSummary, &success, &tr.SkillUsed, &tr.UserPrompt, &tr.TurnIndex, &created); err != nil {
			return nil, err
		}
		tr.Success = success == 1
		tr.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, tr)
	}
	return out, rows.Err()
}
