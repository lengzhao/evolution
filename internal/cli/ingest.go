package cli

import (
	"context"
	"fmt"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/hook"
	"github.com/lengzhao/evolution/internal/log"
	"github.com/lengzhao/evolution/internal/store"
)

// IngestResult summarizes a hook ingest operation.
type IngestResult struct {
	SessionID   string
	Count       int
	ReflectTurn int // completed turn to reflect, or -1
}

func ingestEvent(ctx context.Context, cfg *config.Config, event string, body []byte) (IngestResult, error) {
	if len(body) == 0 {
		return IngestResult{}, fmt.Errorf("empty hook payload for event %s", event)
	}

	s, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return IngestResult{}, err
	}
	defer s.Close()

	var result IngestResult

	switch event {
	case "PostToolBatch":
		traces, err := hook.ParsePostToolBatch(body)
		if err != nil {
			return IngestResult{}, err
		}
		if len(traces) == 0 {
			log.Append(cfg.LogPath, "WARN", "PostToolBatch: no tool calls in payload")
			return IngestResult{}, nil
		}
		traces = hook.FilterSelfTraces(traces)
		if len(traces) == 0 {
			log.Append(cfg.LogPath, "INFO", "PostToolBatch: skipped self-referential traces")
			return IngestResult{}, nil
		}
		for _, tr := range traces {
			if err := s.IngestTrace(ctx, tr); err != nil {
				return IngestResult{}, err
			}
		}
		result.SessionID = traces[0].SessionID
		result.Count = len(traces)
	case "UserPromptSubmit":
		if !cfg.CaptureUserPrompts {
			return IngestResult{}, nil
		}
		ev, err := hook.ParseUserPromptSubmit(body, cfg.MaxUserPromptBytes)
		if err != nil {
			return IngestResult{}, err
		}
		return ingestUserPrompt(ctx, cfg, s, ev.SessionID, ev.Prompt)
	case "UserPromptExpansion":
		if !cfg.CaptureUserPrompts {
			return IngestResult{}, nil
		}
		ev, err := hook.ParseUserPromptExpansion(body, cfg.MaxUserPromptBytes)
		if err != nil {
			return IngestResult{}, err
		}
		return ingestUserPrompt(ctx, cfg, s, ev.SessionID, ev.Prompt)
	case "SessionEnd":
		summary, err := hook.ParseSessionEnd(body)
		if err != nil {
			return IngestResult{}, err
		}
		if summary.SessionID != "" {
			count, err := s.SessionToolCount(ctx, summary.SessionID)
			if err != nil {
				return IngestResult{}, err
			}
			summary.ToolCount = count
		}
		if err := s.EndSession(ctx, summary); err != nil {
			return IngestResult{}, err
		}
		result.SessionID = summary.SessionID
		turn, err := ingestSessionEndReflectTurn(ctx, cfg, s, summary.SessionID)
		if err != nil {
			return IngestResult{}, err
		}
		result.ReflectTurn = turn
	default:
		return IngestResult{}, exitErr("unsupported event: %s", event)
	}

	return result, nil
}
