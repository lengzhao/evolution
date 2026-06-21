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
		if err := s.IngestTrace(ctx, Trace{SessionID: "s1", ToolName: "Read", Turn: i}); err != nil {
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
