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
	cmd.AddCommand(
		newHookPostToolBatchCmd(),
		newHookSessionEndCmd(),
		newHookUserPromptSubmitCmd(),
		newHookUserPromptExpansionCmd(),
	)
	return cmd
}

func newHookPostToolBatchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "post-tool-batch",
		Short: "Ingest PostToolBatch hook payload from stdin",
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

func newHookUserPromptSubmitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "user-prompt-submit",
		Short: "Ingest UserPromptSubmit hook payload from stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runHookUserPromptSubmit(cmd.Context(), os.Stdin)
		},
	}
}

func newHookUserPromptExpansionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "user-prompt-expansion",
		Short: "Ingest UserPromptExpansion hook payload from stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runHookUserPromptExpansion(cmd.Context(), os.Stdin)
		},
	}
}

// failOpenHook logs hook failures and exits 0 so Claude Code is never blocked.
func failOpenHook(cfg *config.Config, event string, err error) {
	if err == nil {
		return
	}
	path := ""
	if cfg != nil {
		path = cfg.LogPath
	}
	log.Append(path, "ERROR", fmt.Sprintf("%s hook: %v (ignored, exit 0)", event, err))
}

func runHookUserPromptSubmit(ctx context.Context, r io.Reader) error {
	if guard.ShouldSkipHooks() {
		return nil
	}

	cfg, err := config.Load(projectDir())
	if err != nil {
		failOpenHook(nil, "user-prompt-submit", err)
		return nil
	}

	body, err := io.ReadAll(r)
	if err != nil {
		failOpenHook(cfg, "user-prompt-submit", err)
		return nil
	}

	result, err := ingestEvent(ctx, cfg, "UserPromptSubmit", body)
	if err != nil {
		failOpenHook(cfg, "user-prompt-submit", err)
		return nil
	}
	if err := maybeDetachReflect(cfg, result); err != nil {
		failOpenHook(cfg, "user-prompt-submit", err)
	}
	return nil
}

func runHookUserPromptExpansion(ctx context.Context, r io.Reader) error {
	if guard.ShouldSkipHooks() {
		return nil
	}

	cfg, err := config.Load(projectDir())
	if err != nil {
		failOpenHook(nil, "user-prompt-expansion", err)
		return nil
	}

	body, err := io.ReadAll(r)
	if err != nil {
		failOpenHook(cfg, "user-prompt-expansion", err)
		return nil
	}

	result, err := ingestEvent(ctx, cfg, "UserPromptExpansion", body)
	if err != nil {
		failOpenHook(cfg, "user-prompt-expansion", err)
		return nil
	}
	if err := maybeDetachReflect(cfg, result); err != nil {
		failOpenHook(cfg, "user-prompt-expansion", err)
	}
	return nil
}

func runHookPostToolBatch(ctx context.Context, r io.Reader) error {
	if guard.ShouldSkipHooks() {
		return nil
	}

	cfg, err := config.Load(projectDir())
	if err != nil {
		failOpenHook(nil, "post-tool-batch", err)
		return nil
	}

	body, err := io.ReadAll(r)
	if err != nil {
		failOpenHook(cfg, "post-tool-batch", err)
		return nil
	}

	result, err := ingestEvent(ctx, cfg, "PostToolBatch", body)
	if err != nil {
		failOpenHook(cfg, "post-tool-batch", err)
		return nil
	}
	if result.SessionID == "" {
		return nil
	}

	if cfg.ReflectTriggerMode != config.ReflectTriggerToolCount {
		return nil
	}

	s, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		failOpenHook(cfg, "post-tool-batch", err)
		return nil
	}
	count, err := s.SessionToolCount(ctx, result.SessionID)
	s.Close()
	if err != nil {
		failOpenHook(cfg, "post-tool-batch", err)
		return nil
	}

	if count == 0 || count%cfg.ToolCallThreshold != 0 {
		return nil
	}

	if guard.IsLocked(cfg.EvolutionDir()) {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("skip reflect: evolution already running session=%s count=%d", result.SessionID, count))
		return nil
	}

	log.Append(cfg.LogPath, "INFO", fmt.Sprintf("threshold reached session=%s count=%d, starting reflect", result.SessionID, count))
	if err := detachReflect(cfg, reflect.Options{
		Mode:           "incremental",
		CheckThreshold: true,
		SessionID:      result.SessionID,
	}); err != nil {
		failOpenHook(cfg, "post-tool-batch", err)
	}
	return nil
}

func runHookSessionEnd(ctx context.Context, r io.Reader) error {
	if guard.ShouldSkipHooks() {
		return nil
	}

	cfg, err := config.Load(projectDir())
	if err != nil {
		failOpenHook(nil, "session-end", err)
		return nil
	}

	body, err := io.ReadAll(r)
	if err != nil {
		failOpenHook(cfg, "session-end", err)
		return nil
	}

	result, err := ingestEvent(ctx, cfg, "SessionEnd", body)
	if err != nil {
		failOpenHook(cfg, "session-end", err)
		return nil
	}

	if result.ReflectTurn >= 0 {
		if err := maybeDetachTurnReflect(cfg, result.SessionID, result.ReflectTurn); err != nil {
			failOpenHook(cfg, "session-end", err)
		}
	}

	if !cfg.ReflectOnSessionEnd {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("session ended session=%s (archive reflect disabled)", result.SessionID))
		return nil
	}

	if guard.IsLocked(cfg.EvolutionDir()) {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("skip archive reflect: evolution already running session=%s", result.SessionID))
		return nil
	}

	log.Append(cfg.LogPath, "INFO", fmt.Sprintf("session ended session=%s, starting archive reflect", result.SessionID))
	if err := detachReflect(cfg, reflect.Options{
		Mode:      "archive",
		SessionID: result.SessionID,
	}); err != nil {
		failOpenHook(cfg, "session-end", err)
	}
	return nil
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
	if opts.TurnIndex >= 0 {
		args = append(args, "--turn-index", fmt.Sprintf("%d", opts.TurnIndex))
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
	log.Append(cfg.LogPath, "INFO", fmt.Sprintf("background reflect started pid=%d session=%s turn=%d", cmd.Process.Pid, opts.SessionID, opts.TurnIndex))
	return nil
}
