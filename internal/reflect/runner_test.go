package reflect

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lengzhao/evolution/internal/config"
	"github.com/lengzhao/evolution/internal/store"
)

type stubClaude struct {
	out string
}

func (s stubClaude) Run(ctx context.Context, prompt string) (string, error) {
	return s.out, nil
}

func TestReflectThresholdCheck(t *testing.T) {
	dir := t.TempDir()
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.PluginRoot = "../../evolution-plugin"
	cfg.ToolCallThreshold = 15
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	s, err := store.Open(context.Background(), cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 14; i++ {
		if err := s.IngestTrace(context.Background(), store.Trace{SessionID: "s1", ToolName: "Read"}); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	runner, err := NewRunner(cfg)
	if err != nil {
		t.Fatal(err)
	}
	runner.SetClaudeRunner(stubClaude{out: `{"action":"skip"}`})
	if err := runner.Run(context.Background(), Options{Mode: "incremental", CheckThreshold: true}); err != nil {
		t.Fatal(err)
	}

	s2, _ := store.Open(context.Background(), cfg.DBPath)
	_ = s2.IngestTrace(context.Background(), store.Trace{SessionID: "s1", ToolName: "Read"})
	s2.Close()

	action, _ := json.Marshal(map[string]string{
		"action":     "create",
		"skill_name": "deploy",
		"content":    "---\ndescription: d\n---\nsteps\n",
	})
	runner2, err := NewRunner(cfg)
	if err != nil {
		t.Fatal(err)
	}
	runner2.SetClaudeRunner(stubClaude{out: string(action)})
	if err := runner2.Run(context.Background(), Options{Mode: "incremental", CheckThreshold: true}); err != nil {
		t.Fatal(err)
	}
}
