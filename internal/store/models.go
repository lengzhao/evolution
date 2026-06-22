package store

import "time"

// Trace represents a single tool call record.
type Trace struct {
	ID            int64
	SessionID     string
	Turn          int
	ToolName      string
	InputSummary  string
	OutputSummary string
	Success       bool
	SkillUsed     string
	UserPrompt    string
	TurnIndex     int
	CreatedAt     time.Time
}

// SessionSummary holds session-level metadata.
type SessionSummary struct {
	SessionID string
	Summary   string
	ToolCount int
}

// SessionTurn is one user prompt submission within a session.
type SessionTurn struct {
	ID         int64
	SessionID  string
	TurnIndex  int
	UserPrompt string
	CreatedAt  time.Time
}

// TurnContext is the active user task for associating tool traces.
type TurnContext struct {
	TurnIndex  int
	UserPrompt string
}
