package cli

import (
	"context"
	"fmt"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/hook"
	"github.com/lengzhao/evolution/internal/log"
	"github.com/lengzhao/evolution/internal/reflect"
	"github.com/lengzhao/evolution/internal/store"
)

func ingestUserPrompt(ctx context.Context, cfg *config.Config, s *store.Store, sessionID, prompt string) (IngestResult, error) {
	if sessionID == "" || prompt == "" {
		return IngestResult{}, nil
	}
	if hook.IsSelfReferentialPrompt(prompt) {
		log.Append(cfg.LogPath, "INFO", "user prompt: skipped self-referential prompt")
		return IngestResult{}, nil
	}

	completedTurn, err := s.CurrentTurnIndex(ctx, sessionID)
	if err != nil {
		return IngestResult{}, err
	}

	tc, err := s.TurnContext(ctx, sessionID)
	if err != nil {
		return IngestResult{}, err
	}
	if tc.UserPrompt == prompt {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("user prompt: duplicate skipped session=%s turn=%d", sessionID, tc.TurnIndex))
	} else {
		turn, err := s.RecordUserPrompt(ctx, sessionID, prompt)
		if err != nil {
			return IngestResult{}, err
		}
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("user prompt: session=%s turn=%d", sessionID, turn))
	}

	result := IngestResult{SessionID: sessionID, Count: 1}
	if completedTurn >= 0 {
		ok, err := reflect.ShouldReflectTurn(ctx, cfg, s, sessionID, completedTurn)
		if err != nil {
			return IngestResult{}, err
		}
		if ok {
			result.ReflectTurn = completedTurn
		}
	}
	return result, nil
}

func ingestSessionEndReflectTurn(ctx context.Context, cfg *config.Config, s *store.Store, sessionID string) (int, error) {
	if sessionID == "" {
		return -1, nil
	}
	turn, err := s.CurrentTurnIndex(ctx, sessionID)
	if err != nil {
		return -1, err
	}
	ok, err := reflect.ShouldReflectTurn(ctx, cfg, s, sessionID, turn)
	if err != nil {
		return -1, err
	}
	if !ok {
		return -1, nil
	}
	return turn, nil
}
