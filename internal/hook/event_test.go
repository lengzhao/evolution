package hook

import (
	"strings"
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

func TestParseUserPromptSubmit(t *testing.T) {
	body := `{"session_id":"sess-1","prompt":"fix the deploy script"}`
	ev, err := ParseUserPromptSubmit([]byte(body), 4096)
	if err != nil {
		t.Fatal(err)
	}
	if ev.SessionID != "sess-1" || ev.Prompt != "fix the deploy script" {
		t.Fatalf("unexpected event: %+v", ev)
	}
}

func TestParseUserPromptSubmitTruncates(t *testing.T) {
	long := strings.Repeat("x", 100)
	body := `{"session_id":"s1","prompt":"` + long + `"}`
	ev, err := ParseUserPromptSubmit([]byte(body), 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(ev.Prompt) != 23 { // 20 + "..."
		t.Fatalf("prompt len = %d, want 23", len(ev.Prompt))
	}
}

func TestParsePostToolBatchToolCallsFormat(t *testing.T) {
	body := `{
		"session_id": "sess-x",
		"tool_calls": [
			{"tool_name": "Read", "tool_input": {"file_path": "a.go"}, "tool_response": "package main"},
			{"tool_name": "Bash", "tool_input": {"command": "go test"}, "tool_response": "ok"}
		]
	}`
	traces, err := ParsePostToolBatch([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(traces) != 2 {
		t.Fatalf("expected 2 traces, got %d", len(traces))
	}
	if traces[0].ToolName != "Read" || traces[1].ToolName != "Bash" {
		t.Fatalf("unexpected traces: %+v", traces)
	}
	if traces[0].TurnIndex != -1 {
		t.Fatalf("expected TurnIndex -1, got %d", traces[0].TurnIndex)
	}
}

func TestParseUserPromptExpansion(t *testing.T) {
	body := `{
		"session_id": "sess-exp",
		"expansion_type": "slash_command",
		"command_name": "deploy",
		"command_args": "staging",
		"prompt": "/deploy staging"
	}`
	ev, err := ParseUserPromptExpansion([]byte(body), 4096)
	if err != nil {
		t.Fatal(err)
	}
	if ev.SessionID != "sess-exp" || ev.Prompt != "/deploy staging" {
		t.Fatalf("unexpected event: %+v", ev)
	}
}

func TestParseUserPromptExpansionBuildsPrompt(t *testing.T) {
	body := `{"session_id":"s1","command_name":"review","command_args":"PR-42"}`
	ev, err := ParseUserPromptExpansion([]byte(body), 4096)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Prompt != "/review PR-42" {
		t.Fatalf("prompt = %q, want /review PR-42", ev.Prompt)
	}
}

func TestIsSelfReferentialPrompt(t *testing.T) {
	if !IsSelfReferentialPrompt("please run evolution reflect --dry-run") {
		t.Fatal("expected self-referential prompt")
	}
	if IsSelfReferentialPrompt("implement feature X") {
		t.Fatal("expected normal prompt")
	}
}
