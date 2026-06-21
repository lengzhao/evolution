package hook

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lengzhao/evolution/internal/store"
)

type hookEnvelope struct {
	SessionID string          `json:"session_id"`
	Session   *sessionMeta    `json:"session"`
	ToolUse   *toolUseEvent   `json:"tool_use"`
	ToolUses  []toolUseEvent  `json:"tool_uses"`
	ToolName  string          `json:"tool_name"`
	Input     json.RawMessage `json:"input"`
	Output    json.RawMessage `json:"output"`
	IsError   bool            `json:"is_error"`
	Summary   string          `json:"summary"`
}

type sessionMeta struct {
	ID string `json:"id"`
}

type toolUseEvent struct {
	Name   string          `json:"name"`
	Tool   string          `json:"tool"`
	Input  json.RawMessage `json:"input"`
	Output json.RawMessage `json:"output"`
	Error  bool            `json:"error"`
	IsError bool           `json:"is_error"`
}

// ParsePostToolBatch extracts traces from a hook event payload.
func ParsePostToolBatch(body []byte) ([]store.Trace, error) {
	var env hookEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, err
	}

	sessionID := env.SessionID
	if sessionID == "" && env.Session != nil {
		sessionID = env.Session.ID
	}
	if sessionID == "" {
		sessionID = "unknown"
	}

	var events []toolUseEvent
	if len(env.ToolUses) > 0 {
		events = env.ToolUses
	} else if env.ToolUse != nil {
		events = []toolUseEvent{*env.ToolUse}
	} else if env.ToolName != "" {
		events = []toolUseEvent{{
			Name:   env.ToolName,
			Input:  env.Input,
			Output: env.Output,
			Error:  env.IsError,
		}}
	}

	if len(events) == 0 {
		return nil, nil
	}

	out := make([]store.Trace, 0, len(events))
	for i, ev := range events {
		name := ev.Name
		if name == "" {
			name = ev.Tool
		}
		out = append(out, store.Trace{
			SessionID:     sessionID,
			Turn:          i,
			ToolName:      name,
			InputSummary:  summarize(ev.Input),
			OutputSummary: summarize(ev.Output),
			Success:       !(ev.Error || ev.IsError),
		})
	}
	return FilterSelfTraces(out), nil
}

// FilterSelfTraces removes tool calls triggered by evolution itself.
func FilterSelfTraces(traces []store.Trace) []store.Trace {
	if len(traces) == 0 {
		return traces
	}
	out := make([]store.Trace, 0, len(traces))
	for _, tr := range traces {
		if !IsSelfReferential(tr) {
			out = append(out, tr)
		}
	}
	return out
}

// IsSelfReferential reports whether a trace was produced by evolution CLI/hooks.
func IsSelfReferential(tr store.Trace) bool {
	text := strings.ToLower(tr.InputSummary + " " + tr.OutputSummary)
	markers := []string{
		" evolution ",
		"/evolution",
		"evolution reflect",
		"evolution hook",
		"evolution trace",
		"evolution evolve",
		"evolution archive",
		"evolution-plugin/bin/evolution",
		"claude-code-evolution",
		"/evolution:evolve",
	}
	// Pad for boundary checks on short strings.
	padded := " " + text + " "
	for _, m := range markers {
		if strings.Contains(padded, m) {
			return true
		}
	}
	return false
}

// ParseSessionEnd extracts session summary from SessionEnd hook payload.
func ParseSessionEnd(body []byte) (store.SessionSummary, error) {
	var env hookEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return store.SessionSummary{}, err
	}
	sessionID := env.SessionID
	if sessionID == "" && env.Session != nil {
		sessionID = env.Session.ID
	}
	return store.SessionSummary{
		SessionID: sessionID,
		Summary:   env.Summary,
	}, nil
}

func summarize(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 500 {
		return s[:500] + "..."
	}
	return s
}

// MustParse is a test helper.
func MustParse(body string) ([]store.Trace, error) {
	traces, err := ParsePostToolBatch([]byte(body))
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	return traces, nil
}
