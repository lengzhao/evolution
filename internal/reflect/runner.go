package reflect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/guard"
	"github.com/lengzhao/evolution/internal/log"
	"github.com/lengzhao/evolution/internal/prompt"
	"github.com/lengzhao/evolution/internal/skill"
	"github.com/lengzhao/evolution/internal/store"
)

// Options controls reflect behavior.
type Options struct {
	Mode           string
	CheckThreshold bool
	DryRun         bool
	SessionID      string
	TurnIndex      int
	Force          bool
}

// Runner orchestrates runtime reflection.
type Runner struct {
	cfg      *config.Config
	store    *store.Store
	writer   *skill.Writer
	renderer *prompt.Renderer
	claude   ClaudeRunner
}

// ClaudeRunner executes claude -p prompts.
type ClaudeRunner interface {
	Run(ctx context.Context, prompt string) (string, error)
}

type execClaude struct{}

// ExecClaude is the default Claude CLI runner.
type ExecClaude = execClaude

func (execClaude) Run(ctx context.Context, prompt string) (string, error) {
	cmd := exec.CommandContext(ctx, "claude", "-p", prompt, "--output-format", "json")
	cmd.Env = guard.EnvironWithSuppress(os.Environ())
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("claude -p: %w", err)
	}
	return string(out), nil
}

// NewRunner creates a reflect runner.
func NewRunner(cfg *config.Config) (*Runner, error) {
	s, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		return nil, err
	}
	return &Runner{
		cfg:    cfg,
		store:  s,
		writer: &skill.Writer{
			SkillsDir:                cfg.SkillsDir,
			HistoryDir:               cfg.HistoryDir,
			MaxBytes:                 cfg.MaxSkillSizeBytes,
			AllowOverwriteUserSkills: cfg.AllowOverwriteUserSkills,
		},
		renderer: &prompt.Renderer{PluginRoot: cfg.PluginRoot},
		claude: execClaude{},
	}, nil
}

// Close closes underlying resources.
func (r *Runner) Close() error {
	return r.store.Close()
}

// Run executes reflection.
func (r *Runner) Run(ctx context.Context, opts Options) error {
	defer r.store.Close()

	if !opts.DryRun {
		release, err := guard.Acquire(r.cfg.EvolutionDir())
		if errors.Is(err, guard.ErrBusy) {
			log.Append(r.cfg.LogPath, "INFO", "reflect skipped: evolution already running")
			return nil
		}
		if err != nil {
			return err
		}
		defer release()
	}

	sessionID := opts.SessionID
	if sessionID == "" {
		var err error
		sessionID, err = r.store.LatestSessionID(ctx)
		if err != nil {
			return err
		}
	}
	if sessionID == "" {
		return nil
	}

	var traces []store.Trace
	if opts.TurnIndex >= 0 {
		ok, err := ShouldReflectTurn(ctx, r.cfg, r.store, sessionID, opts.TurnIndex)
		if err != nil {
			return err
		}
		if opts.CheckThreshold && !ok {
			return nil
		}
		traces, err = r.store.TracesForTurn(ctx, sessionID, opts.TurnIndex)
		if err != nil {
			return err
		}
		if len(traces) == 0 {
			return nil
		}
	} else {
		count, err := r.store.SessionToolCount(ctx, sessionID)
		if err != nil {
			return err
		}

		if opts.CheckThreshold && count > 0 && count%r.cfg.ToolCallThreshold != 0 {
			return nil
		}

		if opts.Mode == "archive" && count%r.cfg.ToolCallThreshold != 0 && opts.CheckThreshold {
			return nil
		}

		traces, err = r.store.RecentTraces(ctx, sessionID, r.cfg.ToolCallThreshold)
		if err != nil {
			return err
		}
	}
	if len(traces) == 0 {
		return nil
	}

	skillSummaries, _ := r.writer.ListSummaries()
	sessionSummary, _ := r.store.SessionSummaryText(ctx, sessionID)
	data, err := prompt.NewReflectData(traces, skillSummaries, r.cfg.EffectiveMinToolsPerTurn(), sessionSummary, opts.DryRun)
	if err != nil {
		return err
	}

	templateName := "reflect-incremental"
	if opts.Mode == "archive" {
		templateName = "reflect-archive"
	}

	rendered, err := r.renderer.Render(templateName, data)
	if err != nil {
		return err
	}

	if opts.DryRun {
		fmt.Fprintln(os.Stdout, rendered)
		return nil
	}

	out, err := r.claude.Run(ctx, rendered)
	if err != nil {
		return err
	}

	if err := r.applyClaudeOutput(out, sessionID, opts.Force); err != nil {
		return err
	}
	if opts.TurnIndex >= 0 {
		return r.store.MarkReflectTurn(ctx, sessionID, opts.TurnIndex)
	}
	return nil
}

type claudeAction struct {
	Action    string `json:"action"`
	SkillName string `json:"skill_name"`
	Content   string `json:"content"`
}

func (r *Runner) applyClaudeOutput(raw, sessionID string, force bool) error {
	var action claudeAction
	if err := json.Unmarshal([]byte(raw), &action); err != nil {
		// claude json output may wrap result
		var wrapped struct {
			Result string `json:"result"`
		}
		if err2 := json.Unmarshal([]byte(raw), &wrapped); err2 == nil && wrapped.Result != "" {
			if err3 := json.Unmarshal([]byte(wrapped.Result), &action); err3 != nil {
				return fmt.Errorf("parse claude output: %w", err)
			}
		} else {
			return fmt.Errorf("parse claude output: %w", err)
		}
	}

	if action.Action == "skip" || action.SkillName == "" || action.Content == "" {
		return nil
	}
	if err := r.writer.Apply(action.SkillName, action.Content, force); err != nil {
		return err
	}
	return r.store.SaveSkillVersion(context.Background(), action.SkillName, action.Content, sessionID)
}

// SetClaudeRunner replaces claude runner (for tests).
func (r *Runner) SetClaudeRunner(c ClaudeRunner) {
	r.claude = c
}
