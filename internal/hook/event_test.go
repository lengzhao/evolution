package hook

import (
	"testing"
)

func TestParsePostToolBatch(t *testing.T) {
	body := `{
		"session_id": "sess-abc",
		"tool_uses": [
			{"name": "Bash", "input": {"command": "ls"}, "output": "file.txt", "error": false},
			{"name": "Read", "input": {"file": "a.go"}, "output": "package main", "error": false}
		]
	}`
	traces, err := ParsePostToolBatch([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(traces) != 2 {
		t.Fatalf("expected 2 traces, got %d", len(traces))
	}
	if traces[0].SessionID != "sess-abc" || traces[0].ToolName != "Bash" {
		t.Fatalf("unexpected first trace: %+v", traces[0])
	}
}

func TestParseSessionEnd(t *testing.T) {
	body := `{"session_id": "sess-1", "summary": "fixed deploy bug"}`
	summary, err := ParseSessionEnd([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if summary.SessionID != "sess-1" || summary.Summary != "fixed deploy bug" {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}
