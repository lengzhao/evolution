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
	CreatedAt     time.Time
}

// SessionSummary holds session-level metadata.
type SessionSummary struct {
	SessionID string
	Summary   string
	ToolCount int
}
