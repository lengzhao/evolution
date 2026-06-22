package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/log"
	"github.com/lengzhao/evolution/internal/store"
	"github.com/spf13/cobra"
)

func newTraceCmd() *cobra.Command {
	var (
		event  string
		strict bool
	)

	cmd := &cobra.Command{
		Use:   "trace",
		Short: "Manage execution traces",
	}
	ingest := &cobra.Command{
		Use:   "ingest",
		Short: "Ingest a hook event from stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTraceIngest(cmd.Context(), event, os.Stdin, strict)
		},
	}
	ingest.Flags().StringVar(&event, "event", "", "hook event name (PostToolBatch, SessionEnd, UserPromptSubmit)")
	ingest.Flags().BoolVar(&strict, "strict", false, "fail when stdin is empty (use from hooks)")
	_ = ingest.MarkFlagRequired("event")

	stats := &cobra.Command{
		Use:   "stats",
		Short: "Show trace statistics for the current session",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTraceStats(cmd.Context())
		},
	}

	cmd.AddCommand(ingest, stats)
	return cmd
}

func openStore(ctx context.Context) (*store.Store, *config.Config, error) {
	cfg, err := config.Load(projectDir())
	if err != nil {
		return nil, nil, err
	}
	s, err := store.Open(ctx, cfg.DBPath)
	if err != nil {
		return nil, nil, err
	}
	return s, cfg, nil
}

func runTraceIngest(ctx context.Context, event string, r io.Reader, strict bool) error {
	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if len(body) == 0 {
		cfg, _ := config.Load(projectDir())
		if cfg != nil {
			log.Append(cfg.LogPath, "WARN", fmt.Sprintf("trace ingest %s: empty stdin", event))
		}
		if strict {
			return exitErr("empty hook payload for event %s", event)
		}
		return nil
	}

	cfg, err := config.Load(projectDir())
	if err != nil {
		return err
	}

	result, err := ingestEvent(ctx, cfg, event, body)
	if err != nil {
		log.Append(cfg.LogPath, "ERROR", fmt.Sprintf("trace ingest %s: %v", event, err))
		return err
	}
	if result.Count > 0 {
		log.Append(cfg.LogPath, "INFO", fmt.Sprintf("trace ingest %s: session=%s count=%d", event, result.SessionID, result.Count))
	}
	return nil
}

func runTraceStats(ctx context.Context) error {
	s, _, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer s.Close()

	count, err := s.TotalTraceCount(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "traces: %d\n", count)
	return nil
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
