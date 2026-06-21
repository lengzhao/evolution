package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/guard"
	"github.com/lengzhao/evolution/internal/log"
	"github.com/lengzhao/evolution/internal/reflect"
	"github.com/lengzhao/evolution/internal/store"
	"github.com/spf13/cobra"
)

func newHookCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hook",
		Short: "Handle Claude Code plugin hook events",
	}
	cmd.AddCommand(newHookPostToolBatchCmd(), newHookSessionEndCmd())
	return cmd
}

func newHookPostToolBatchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "post-tool-batch",
		Short: "Ingest PostToolBatch hook payload from stdin and trigger reflect when threshold is reached",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runHookPostToolBatch(cmd.Context(), os.Stdin)
		},
	}
}

func newHookSessionEndCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "session-end",
		Short: "Ingest SessionEnd hook payload from stdin and optionally archive",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runHookSessionEnd(cmd.Context(), os.Stdin)
		},
	}
}

func runHookPostToolBatch(ctx context.Context, r io.Reader) error {
	if guard.ShouldSkipHooks() {
		return nil
	}

	cfg, err := config.Load(projectDir())
	if err != nil {
		return err
	}

	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}

	result, err := ingestEvent(ctx, cfg, "PostToolBatch", body)
	if err != nil {
		log.Append(cfg.LogPath, "ERROR", fmt.Sprintf("post-tool-batch ingest: %v", err))
		return err
	}
	if result.SessionID == "" {
		return nil
	}

	s, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	count, err := s.SessionToolCount(ctx, result.SessionID)
	s.Close()
	if err != nil {
		return err
	}

	if count == 0 || count%cfg.ToolCallThreshold != 0 {
		return nil
	}

	if guard.IsLocked(cfg.EvolutionDir()) {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("skip reflect: evolution already running session=%s count=%d", result.SessionID, count))
		return nil
	}

	log.Append(cfg.LogPath, "INFO", fmt.Sprintf("threshold reached session=%s count=%d, starting reflect", result.SessionID, count))
	return detachReflect(cfg, reflect.Options{
		Mode:           "incremental",
		CheckThreshold: true,
		SessionID:      result.SessionID,
	})
}

func runHookSessionEnd(ctx context.Context, r io.Reader) error {
	if guard.ShouldSkipHooks() {
		return nil
	}

	cfg, err := config.Load(projectDir())
	if err != nil {
		return err
	}

	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}

	result, err := ingestEvent(ctx, cfg, "SessionEnd", body)
	if err != nil {
		log.Append(cfg.LogPath, "ERROR", fmt.Sprintf("session-end ingest: %v", err))
		return err
	}

	if !cfg.ReflectOnSessionEnd {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("session ended session=%s (reflect disabled)", result.SessionID))
		return nil
	}

	if guard.IsLocked(cfg.EvolutionDir()) {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("skip archive reflect: evolution already running session=%s", result.SessionID))
		return nil
	}

	log.Append(cfg.LogPath, "INFO", fmt.Sprintf("session ended session=%s, starting archive reflect", result.SessionID))
	return detachReflect(cfg, reflect.Options{
		Mode:      "archive",
		SessionID: result.SessionID,
	})
}

func detachReflect(cfg *config.Config, opts reflect.Options) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	args := []string{"reflect", "--mode", opts.Mode}
	if opts.CheckThreshold {
		args = append(args, "--check-threshold")
	}
	if opts.SessionID != "" {
		args = append(args, "--session-id", opts.SessionID)
	}

	if err := os.MkdirAll(cfg.EvolutionDir(), 0o755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(cfg.LogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()

	cmd := exec.Command(exe, args...)
	cmd.Env = guard.EnvironWithSuppress(os.Environ())
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start background reflect: %w", err)
	}
	log.Append(cfg.LogPath, "INFO", fmt.Sprintf("background reflect started pid=%d session=%s", cmd.Process.Pid, opts.SessionID))
	return nil
}
