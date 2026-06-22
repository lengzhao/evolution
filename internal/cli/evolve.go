package cli

import (
	"fmt"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/evolve"
	"github.com/lengzhao/evolution/internal/prompt"
	"github.com/spf13/cobra")

func newEvolveCmd() *cobra.Command {
	var (
		skillName  string
		iterations int
		dryRun     bool
		force      bool
	)

	cmd := &cobra.Command{
		Use:   "evolve",
		Short: "Offline multi-iteration skill evolution",
		RunE: func(cmd *cobra.Command, args []string) error {
			if skillName == "" {
				return exitErr("--skill required")
			}
			cfg, err := config.Load(projectDir())
			if err != nil {
				return err
			}
			runner, err := evolve.NewRunner(cfg)
			if err != nil {
				return err
			}
			return runner.Run(cmd.Context(), evolve.Options{
				SkillName:  skillName,
				Iterations: iterations,
				DryRun:     dryRun,
				Force:      force,
			})
		},
	}
	cmd.Flags().StringVar(&skillName, "skill", "", "skill name to evolve")
	cmd.Flags().IntVar(&iterations, "iterations", 1, "number of evolution iterations")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "preview without writing")
	cmd.Flags().BoolVar(&force, "force", false, "allow overwriting user-authored skills")
	return cmd
}

func newPromptCmd() *cobra.Command {
	var (
		tracesLast       int
		includeRawTraces bool
	)

	cmd := &cobra.Command{
		Use:   "prompt",
		Short: "Render prompt templates",
	}
	render := &cobra.Command{
		Use:   "render [template]",
		Short: "Render a prompt template",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(projectDir())
			if err != nil {
				return err
			}
			s, _, err := openStore(cmd.Context())
			if err != nil {
				return err
			}
			defer s.Close()

			traces, err := s.RecentTraces(cmd.Context(), "", tracesLast)
			if err != nil {
				return err
			}
			w := newSkillWriter(cfg)
			summaries, _ := w.ListSummaries()
			data, err := prompt.NewReflectData(traces, summaries, cfg.EffectiveMinToolsPerTurn(), "", includeRawTraces)
			if err != nil {
				return err
			}
			r := &prompt.Renderer{PluginRoot: cfg.PluginRoot}
			out, err := r.Render(args[0], data)
			if err != nil {
				return err
			}
			fmt.Print(out)
			return nil
		},
	}
	render.Flags().IntVar(&tracesLast, "traces-last", 15, "number of recent traces to include")
	render.Flags().BoolVar(&includeRawTraces, "include-raw-traces", false, "include verbose raw traces JSON in output")
	cmd.AddCommand(render)
	return cmd
}
