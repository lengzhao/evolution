package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "evolution",
	Short: "Self-evolving skills for Claude Code",
	Long:  "Collect execution traces, reflect on sessions, and evolve SKILL.md files.",
}

// Execute runs the root command.
func Execute() error {
	return rootCmd.Execute()
}

// NewRootCmd returns the root command for testing.
func NewRootCmd() *cobra.Command {
	return rootCmd
}

func init() {
	rootCmd.AddCommand(
		newTraceCmd(),
		newHookCmd(),
		newReflectCmd(),
		newArchiveCmd(),
		newSkillCmd(),
		newSnapshotCmd(),
		newRollbackCmd(),
		newListCmd(),
		newEvolveCmd(),
		newPromptCmd(),
		newInitCmd(),
	)
}

func projectDir() string {
	if dir := os.Getenv("CLAUDE_PROJECT_DIR"); dir != "" {
		return dir
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

func exitErr(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}
