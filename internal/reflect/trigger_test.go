package reflect

import (
	"context"
	"testing"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/store"
)

func TestShouldReflectTurn(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{
		ReflectTriggerMode: config.ReflectTriggerTurn,
		ToolCallThreshold:  5,
	}
	s, err := store.OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	sessionID := "sess-turn"
	if _, err := s.RecordUserPrompt(ctx, sessionID, "task one"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if err := s.IngestTrace(ctx, store.Trace{SessionID: sessionID, ToolName: "Read"}); err != nil {
			t.Fatal(err)
		}
	}

	ok, err := ShouldReflectTurn(ctx, cfg, s, sessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected false before min tools reached")
	}

	if err := s.IngestTrace(ctx, store.Trace{SessionID: sessionID, ToolName: "Bash"}); err != nil {
		t.Fatal(err)
	}
	ok, err = ShouldReflectTurn(ctx, cfg, s, sessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected true when turn has enough tools")
	}

	if err := s.MarkReflectTurn(ctx, sessionID, 0); err != nil {
		t.Fatal(err)
	}
	ok, err = ShouldReflectTurn(ctx, cfg, s, sessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected false after turn already reflected")
	}
}

func TestShouldReflectTurnToolCountMode(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{ReflectTriggerMode: config.ReflectTriggerToolCount}
	s, err := store.OpenTest(ctx, t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ok, err := ShouldReflectTurn(ctx, cfg, s, "s", 0)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected false in tool_count mode")
	}
}
