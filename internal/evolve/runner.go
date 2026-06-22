package evolve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/guard"
	"github.com/lengzhao/evolution/internal/log"
	"github.com/lengzhao/evolution/internal/prompt"
	"github.com/lengzhao/evolution/internal/reflect"
	"github.com/lengzhao/evolution/internal/skill"
	"github.com/lengzhao/evolution/internal/store"
)

// Options controls offline evolution.
type Options struct {
	SkillName  string
	Iterations int
	DryRun     bool
	Force      bool
}

// Runner runs multi-iteration skill evolution.
type Runner struct {
	cfg      *config.Config
	store    *store.Store
	writer   *skill.Writer
	renderer *prompt.Renderer
	claude   reflect.ClaudeRunner
}

// NewRunner creates an evolve runner.
func NewRunner(cfg *config.Config) (*Runner, error) {
	s, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		return nil, err
	}
	return &Runner{
		cfg:      cfg,
		store:    s,
		writer: &skill.Writer{
			SkillsDir:                cfg.SkillsDir,
			HistoryDir:               cfg.HistoryDir,
			MaxBytes:                 cfg.MaxSkillSizeBytes,
			AllowOverwriteUserSkills: cfg.AllowOverwriteUserSkills,
		},
		renderer: &prompt.Renderer{PluginRoot: cfg.PluginRoot},
		claude:   reflect.ExecClaude{},
	}, nil
}

// Run executes offline evolution iterations.
func (r *Runner) Run(ctx context.Context, opts Options) error {
	defer r.store.Close()

	if !opts.DryRun {
		release, err := guard.Acquire(r.cfg.EvolutionDir())
		if errors.Is(err, guard.ErrBusy) {
			log.Append(r.cfg.LogPath, "INFO", "evolve skipped: evolution already running")
			return fmt.Errorf("evolution already running")
		}
		if err != nil {
			return err
		}
		defer release()
	}

	current, err := r.writer.ReadSkill(opts.SkillName)
	if err != nil {
		current = fmt.Sprintf("---\ndescription: %s\n---\n", opts.SkillName)
	}

	traces, err := r.store.RecentTraces(ctx, "", r.cfg.ToolCallThreshold*2)
	if err != nil {
		return err
	}

	best := current
	for i := 0; i < opts.Iterations; i++ {
		data := map[string]any{
			"SkillName":   opts.SkillName,
			"Content":     best,
			"Iteration":   i + 1,
			"TracesJSON":  mustJSON(traces),
			"TasksJSON":   mustJSON(prompt.BuildTaskGroups(traces)),
		}
		rendered, err := r.renderer.Render("evolve-skill", data)
		if err != nil {
			return err
		}
		if opts.DryRun {
			fmt.Println(rendered)
			continue
		}
		out, err := r.claude.Run(ctx, rendered)
		if err != nil {
			return err
		}
		candidate, err := parseAction(out)
		if err != nil {
			return err
		}
		if candidate != "" {
			best = candidate
		}
	}

	if opts.DryRun {
		return nil
	}
	return r.writer.Apply(opts.SkillName, best, opts.Force)
}

func mustJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

func parseAction(raw string) (string, error) {
	var action struct {
		Content string `json:"content"`
		Result  string `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &action); err != nil {
		return "", err
	}
	if action.Content != "" {
		return action.Content, nil
	}
	var inner struct {
		Content string `json:"content"`
	}
	if action.Result != "" {
		_ = json.Unmarshal([]byte(action.Result), &inner)
		return inner.Content, nil
	}
	return "", nil
}
