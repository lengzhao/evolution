package cli

import (
	"fmt"
	"os"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/skill"
	"github.com/spf13/cobra"
)

func newSkillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Manage evolved skills",
	}

	var fromFile string
	var fromStdin bool
	var dryRun bool
	var force bool
	var name string

	apply := &cobra.Command{
		Use:   "apply [name]",
		Short: "Apply skill content from file or stdin",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(projectDir())
			if err != nil {
				return err
			}
			w := newSkillWriter(cfg)

			skillName := name
			if skillName == "" && len(args) > 0 {
				skillName = args[0]
			}
			if skillName == "" {
				return exitErr("skill name required")
			}

			var content []byte
			switch {
			case fromStdin:
				content, err = os.ReadFile("/dev/stdin")
			case fromFile != "":
				content, err = os.ReadFile(fromFile)
			default:
				return exitErr("--from or --from-stdin required")
			}
			if err != nil {
				return err
			}
			if dryRun {
				fmt.Fprintf(os.Stdout, "would apply skill %s (%d bytes)\n", skillName, len(content))
				return nil
			}
			return w.Apply(skillName, string(content), force)
		},
	}
	apply.Flags().StringVar(&fromFile, "from", "", "read skill content from file")
	apply.Flags().BoolVar(&fromStdin, "from-stdin", false, "read skill content from stdin")
	apply.Flags().BoolVar(&dryRun, "dry-run", false, "preview without writing")
	apply.Flags().BoolVar(&force, "force", false, "overwrite user-authored skills")
	apply.Flags().StringVar(&name, "name", "", "skill name")

	cmd.AddCommand(apply)
	return cmd
}

func newSkillWriter(cfg *config.Config) *skill.Writer {
	return &skill.Writer{
		SkillsDir:                cfg.SkillsDir,
		HistoryDir:               cfg.HistoryDir,
		MaxBytes:                 cfg.MaxSkillSizeBytes,
		AllowOverwriteUserSkills: cfg.AllowOverwriteUserSkills,
	}
}

func newSnapshotCmd() *cobra.Command {
	var skillName string
	var all bool

	cmd := &cobra.Command{
		Use:   "snapshot",
		Short: "Create snapshots of current skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(projectDir())
			if err != nil {
				return err
			}
			w := newSkillWriter(cfg)

			names := []string{}
			if all {
				names, err = w.List()
				if err != nil {
					return err
				}
			} else if skillName != "" {
				names = []string{skillName}
			} else {
				return exitErr("--skill or --all required")
			}

			for _, n := range names {
				if err := w.Snapshot(n); err != nil {
					return err
				}
				fmt.Fprintf(os.Stdout, "snapshotted %s\n", n)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&skillName, "skill", "", "skill name")
	cmd.Flags().BoolVar(&all, "all", false, "snapshot all skills")
	return cmd
}

func newRollbackCmd() *cobra.Command {
	var skillName string

	cmd := &cobra.Command{
		Use:   "rollback",
		Short: "Rollback a skill to the previous snapshot",
		RunE: func(cmd *cobra.Command, args []string) error {
			if skillName == "" && len(args) > 0 {
				skillName = args[0]
			}
			if skillName == "" {
				return exitErr("--skill required")
			}
			cfg, err := config.Load(projectDir())
			if err != nil {
				return err
			}
			w := newSkillWriter(cfg)
			if err := w.Rollback(skillName); err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "rolled back %s\n", skillName)
			return nil
		},
	}
	cmd.Flags().StringVar(&skillName, "skill", "", "skill name")
	return cmd
}

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List agent-created skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(projectDir())
			if err != nil {
				return err
			}
			w := newSkillWriter(cfg)
			names, err := w.List()
			if err != nil {
				return err
			}
			for _, n := range names {
				fmt.Fprintln(os.Stdout, n)
			}
			return nil
		},
	}
}
