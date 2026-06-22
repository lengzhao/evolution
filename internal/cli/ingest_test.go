package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/store"
)

func TestIngestEventPostToolBatch(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := configLoadForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	body := `{"session_id":"sess-hook","tool_uses":[{"name":"Read","input":{},"output":{}}]}`
	result, err := ingestEvent(ctx, cfg, "PostToolBatch", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if result.SessionID != "sess-hook" {
		t.Fatalf("session = %q, want sess-hook", result.SessionID)
	}
	if result.Count != 1 {
		t.Fatalf("count = %d, want 1", result.Count)
	}
}

func TestIngestEventFiltersSelfTraces(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := configLoadForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	body := `{"session_id":"sess-hook","tool_uses":[
		{"name":"Bash","input":{"command":"evolution reflect"}},
		{"name":"Read","input":{"file":"a.go"}}
	]}`
	result, err := ingestEvent(ctx, cfg, "PostToolBatch", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if result.Count != 1 {
		t.Fatalf("count = %d, want 1 (self trace filtered)", result.Count)
	}
}

func TestIngestEventUserPromptSubmit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := configLoadForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	body := `{"session_id":"sess-ups","prompt":"implement auth middleware"}`
	result, err := ingestEvent(ctx, cfg, "UserPromptSubmit", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if result.SessionID != "sess-ups" || result.Count != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}

	s, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	tc, err := s.TurnContext(ctx, "sess-ups")
	if err != nil {
		t.Fatal(err)
	}
	if tc.UserPrompt != "implement auth middleware" || tc.TurnIndex != 0 {
		t.Fatalf("unexpected turn context: %+v", tc)
	}
}

func TestIngestEventUserPromptSubmitDisabled(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := configLoadForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.CaptureUserPrompts = false
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	body := `{"session_id":"sess-ups","prompt":"ignored"}`
	result, err := ingestEvent(ctx, cfg, "UserPromptSubmit", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if result.Count != 0 {
		t.Fatalf("expected no ingest when disabled, got %+v", result)
	}
}

func TestIngestEventUserPromptReflectTurn(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := configLoadForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ToolCallThreshold = 3
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	s, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.RecordUserPrompt(ctx, "sess-turn", "task one"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := s.IngestTrace(ctx, store.Trace{SessionID: "sess-turn", ToolName: "Read"}); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	result, err := ingestEvent(ctx, cfg, "UserPromptSubmit", []byte(`{"session_id":"sess-turn","prompt":"task two"}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.ReflectTurn != 0 {
		t.Fatalf("ReflectTurn = %d, want 0", result.ReflectTurn)
	}
}

func TestIngestEventUserPromptExpansion(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := configLoadForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	body := `{"session_id":"sess-exp","command_name":"deploy","prompt":"/deploy staging"}`
	result, err := ingestEvent(ctx, cfg, "UserPromptExpansion", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if result.SessionID != "sess-exp" || result.Count != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}

	s, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	tc, err := s.TurnContext(ctx, "sess-exp")
	if err != nil {
		t.Fatal(err)
	}
	if tc.UserPrompt != "/deploy staging" || tc.TurnIndex != 0 {
		t.Fatalf("unexpected turn context: %+v", tc)
	}
}

func TestIngestEventUserPromptExpansionDuplicateSubmit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := configLoadForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	expansion := `{"session_id":"sess-dup","prompt":"/foo bar"}`
	if _, err := ingestEvent(ctx, cfg, "UserPromptExpansion", []byte(expansion)); err != nil {
		t.Fatal(err)
	}
	result, err := ingestEvent(ctx, cfg, "UserPromptSubmit", []byte(expansion))
	if err != nil {
		t.Fatal(err)
	}
	if result.Count != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}

	s, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	turn, err := s.CurrentTurnIndex(ctx, "sess-dup")
	if err != nil {
		t.Fatal(err)
	}
	if turn != 0 {
		t.Fatalf("turn index = %d, want 0", turn)
	}
	tc, err := s.TurnContext(ctx, "sess-dup")
	if err != nil {
		t.Fatal(err)
	}
	if tc.UserPrompt != "/foo bar" {
		t.Fatalf("prompt = %q", tc.UserPrompt)
	}
}

func TestIngestEventEmptyBody(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cfg, err := configLoadForTest(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ingestEvent(ctx, cfg, "PostToolBatch", nil)
	if err == nil {
		t.Fatal("expected error for empty body")
	}
	if !strings.Contains(err.Error(), "empty hook payload") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func configLoadForTest(dir string) (*config.Config, error) {
	return config.Load(dir)
}