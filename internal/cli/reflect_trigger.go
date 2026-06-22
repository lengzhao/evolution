package cli

import (
	"fmt"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/guard"
	"github.com/lengzhao/evolution/internal/log"
	"github.com/lengzhao/evolution/internal/reflect"
)

func maybeDetachReflect(cfg *config.Config, result IngestResult) error {
	if result.ReflectTurn < 0 || result.SessionID == "" {
		return nil
	}
	if guard.IsLocked(cfg.EvolutionDir()) {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("skip reflect: evolution already running session=%s turn=%d", result.SessionID, result.ReflectTurn))
		return nil
	}
	log.Append(cfg.LogPath, "INFO", fmt.Sprintf("turn complete session=%s turn=%d, starting reflect", result.SessionID, result.ReflectTurn))
	return detachReflect(cfg, reflect.Options{
		Mode:           "incremental",
		CheckThreshold: true,
		SessionID:      result.SessionID,
		TurnIndex:      result.ReflectTurn,
	})
}

func maybeDetachTurnReflect(cfg *config.Config, sessionID string, turnIndex int) error {
	if turnIndex < 0 || sessionID == "" {
		return nil
	}
	if guard.IsLocked(cfg.EvolutionDir()) {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("skip reflect: evolution already running session=%s turn=%d", sessionID, turnIndex))
		return nil
	}
	log.Append(cfg.LogPath, "INFO", fmt.Sprintf("session end turn reflect session=%s turn=%d", sessionID, turnIndex))
	return detachReflect(cfg, reflect.Options{
		Mode:           "incremental",
		CheckThreshold: true,
		SessionID:      sessionID,
		TurnIndex:      turnIndex,
	})
}
