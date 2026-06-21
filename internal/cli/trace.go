package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/hook"
	"github.com/lengzhao/evolution/internal/store"
	"github.com/spf13/cobra"
)

func newTraceCmd() *cobra.Command {
	var event string

	cmd := &cobra.Command{
		Use:   "trace",
		Short: "Manage execution traces",
	}
	ingest := &cobra.Command{
		Use:   "ingest",
		Short: "Ingest a hook event from stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTraceIngest(cmd.Context(), event, os.Stdin)
		},
	}
	ingest.Flags().StringVar(&event, "event", "", "hook event name (PostToolBatch, SessionEnd)")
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

func runTraceIngest(ctx context.Context, event string, r io.Reader) error {
	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if len(body) == 0 {
		return nil
	}

	s, cfg, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer s.Close()

	switch event {
	case "PostToolBatch":
		traces, err := hook.ParsePostToolBatch(body)
		if err != nil {
			return err
		}
		for _, tr := range traces {
			if err := s.IngestTrace(ctx, tr); err != nil {
				return err
			}
		}
	case "SessionEnd":
		summary, err := hook.ParseSessionEnd(body)
		if err != nil {
			return err
		}
		if err := s.EndSession(ctx, summary); err != nil {
			return err
		}
	default:
		return exitErr("unsupported event: %s", event)
	}

	_ = cfg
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
