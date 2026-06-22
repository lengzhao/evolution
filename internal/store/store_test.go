package store

import (
	"context"
	"testing"
)

func TestIngestTrace(t *testing.T) {
	ctx := context.Background()
	s, err := OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	err = s.IngestTrace(ctx, Trace{
		SessionID: "sess-1",
		ToolName:  "Bash",
		Success:   true,
	})
	if err != nil {
		t.Fatal(err)
	}

	count, err := s.SessionToolCount(ctx, "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1, got %d", count)
	}
}

func TestRecentTraces(t *testing.T) {
	ctx := context.Background()
	s, err := OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for i := 0; i < 3; i++ {
		if err := s.IngestTrace(ctx, Trace{SessionID: "s1", ToolName: "Read", Turn: i, TurnIndex: -1}); err != nil {
			t.Fatal(err)
		}
	}

	traces, err := s.RecentTraces(ctx, "s1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(traces) != 2 {
		t.Fatalf("expected 2 traces, got %d", len(traces))
	}
}

func TestRecordUserPromptAndIngestTrace(t *testing.T) {
	ctx := context.Background()
	s, err := OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	turn, err := s.RecordUserPrompt(ctx, "sess-ctx", "deploy to staging")
	if err != nil {
		t.Fatal(err)
	}
	if turn != 0 {
		t.Fatalf("turn = %d, want 0", turn)
	}

	if err := s.IngestTrace(ctx, Trace{SessionID: "sess-ctx", ToolName: "Bash", TurnIndex: -1}); err != nil {
		t.Fatal(err)
	}

	traces, err := s.RecentTraces(ctx, "sess-ctx", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(traces) != 1 {
		t.Fatalf("expected 1 trace, got %d", len(traces))
	}
	if traces[0].UserPrompt != "deploy to staging" || traces[0].TurnIndex != 0 {
		t.Fatalf("unexpected trace context: %+v", traces[0])
	}
}

func TestIngestTraceWithoutUserPromptKeepsUnknownTurn(t *testing.T) {
	ctx := context.Background()
	s, err := OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.IngestTrace(ctx, Trace{SessionID: "orphan", ToolName: "Read", TurnIndex: -1}); err != nil {
		t.Fatal(err)
	}

	traces, err := s.RecentTraces(ctx, "orphan", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(traces) != 1 {
		t.Fatalf("expected 1 trace, got %d", len(traces))
	}
	if traces[0].TurnIndex != -1 || traces[0].UserPrompt != "" {
		t.Fatalf("expected unknown turn context, got %+v", traces[0])
	}
}

func TestTurnReflectHelpers(t *testing.T) {
	ctx := context.Background()
	s, err := OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	sessionID := "turn-reflect"
	if _, err := s.RecordUserPrompt(ctx, sessionID, "first task"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := s.IngestTrace(ctx, Trace{SessionID: sessionID, ToolName: "Read"}); err != nil {
			t.Fatal(err)
		}
	}

	count, err := s.TurnTraceCount(ctx, sessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("turn trace count = %d, want 3", count)
	}

	traces, err := s.TracesForTurn(ctx, sessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(traces) != 3 {
		t.Fatalf("expected 3 traces, got %d", len(traces))
	}

	last, err := s.LastReflectTurnIndex(ctx, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if last != -1 {
		t.Fatalf("last reflect turn = %d, want -1", last)
	}

	if err := s.MarkReflectTurn(ctx, sessionID, 0); err != nil {
		t.Fatal(err)
	}
	last, err = s.LastReflectTurnIndex(ctx, sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if last != 0 {
		t.Fatalf("last reflect turn = %d, want 0", last)
	}
}

func TestMigrateP1Idempotent(t *testing.T) {
	ctx := context.Background()
	s, err := OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.migrateP1(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.migrateP1(ctx); err != nil {
		t.Fatalf("second migrate failed: %v", err)
	}
}

func TestMigrateP0Idempotent(t *testing.T) {
	ctx := context.Background()
	s, err := OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.migrateP0(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.migrateP0(ctx); err != nil {
		t.Fatalf("second migrate failed: %v", err)
	}
}

func TestLatestSessionID(t *testing.T) {
	ctx := context.Background()
	s, err := OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for i := 0; i < 20; i++ {
		if err := s.IngestTrace(ctx, Trace{SessionID: "old-heavy", ToolName: "Read"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.IngestTrace(ctx, Trace{SessionID: "new-active", ToolName: "Bash"}); err != nil {
		t.Fatal(err)
	}

	id, err := s.LatestSessionID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if id != "new-active" {
		t.Fatalf("LatestSessionID = %q, want new-active", id)
	}
}
