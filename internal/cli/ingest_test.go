package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/lengzhao/evolution/internal/config"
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