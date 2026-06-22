package reflect

import (
	"context"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/store"
)

// ShouldReflectTurn reports whether a completed turn is ready for reflection.
func ShouldReflectTurn(ctx context.Context, cfg *config.Config, s *store.Store, sessionID string, turnIndex int) (bool, error) {
	if cfg.ReflectTriggerMode == config.ReflectTriggerToolCount {
		return false, nil
	}
	if sessionID == "" || turnIndex < 0 {
		return false, nil
	}

	last, err := s.LastReflectTurnIndex(ctx, sessionID)
	if err != nil {
		return false, err
	}
	if turnIndex <= last {
		return false, nil
	}

	count, err := s.TurnTraceCount(ctx, sessionID, turnIndex)
	if err != nil {
		return false, err
	}
	minTools := cfg.EffectiveMinToolsPerTurn()
	if count < minTools {
		return false, nil
	}
	return true, nil
}
