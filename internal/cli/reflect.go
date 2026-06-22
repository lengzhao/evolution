package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/reflect"
	"github.com/spf13/cobra"
)

func newReflectCmd() *cobra.Command {
	var (
		mode           string
		checkThreshold bool
		dryRun         bool
		force          bool
		sessionID      string
		turnIndex      int
	)

	cmd := &cobra.Command{
		Use:   "reflect",
		Short: "Run runtime reflection to create or update skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(projectDir())
			if err != nil {
				return err
			}
			runner, err := reflect.NewRunner(cfg)
			if err != nil {
				return err
			}
			return runner.Run(cmd.Context(), reflect.Options{
				Mode:           mode,
				CheckThreshold: checkThreshold,
				DryRun:         dryRun,
				SessionID:      sessionID,
				TurnIndex:      turnIndex,
				Force:          force,
			})
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "incremental", "reflect mode: incremental or archive")
	cmd.Flags().BoolVar(&checkThreshold, "check-threshold", false, "only reflect when tool call threshold is reached")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print prompt without calling claude")
	cmd.Flags().BoolVar(&force, "force", false, "allow overwriting user-authored skills")
	cmd.Flags().StringVar(&sessionID, "session-id", "", "session to reflect on (default: most recent trace)")
	cmd.Flags().IntVar(&turnIndex, "turn-index", -1, "reflect a single completed turn (turn mode)")
	return cmd
}

func newArchiveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "archive",
		Short: "Archive session summary on SessionEnd",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runArchive(cmd.Context())
		},
	}
}

func runArchive(ctx context.Context) error {
	cfg, err := config.Load(projectDir())
	if err != nil {
		return err
	}
	if !cfg.ReflectOnSessionEnd {
		return nil
	}
	runner, err := reflect.NewRunner(cfg)
	if err != nil {
		return err
	}
	return runner.Run(ctx, reflect.Options{Mode: "archive", CheckThreshold: false})
}

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Initialize evolution directories and database",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(projectDir())
			if err != nil {
				return err
			}
			if err := cfg.EnsureDirs(); err != nil {
				return err
			}
			s, _, err := openStore(ctxFrom(cmd))
			if err != nil {
				return err
			}
			s.Close()
			fmt.Fprintln(os.Stdout, "initialized", cfg.DBPath)
			return nil
		},
	}
}

func ctxFrom(cmd *cobra.Command) context.Context {
	if cmd.Context() != nil {
		return cmd.Context()
	}
	return context.Background()
}
