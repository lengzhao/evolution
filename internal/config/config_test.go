package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ToolCallThreshold != DefaultThreshold {
		t.Fatalf("threshold = %d, want %d", cfg.ToolCallThreshold, DefaultThreshold)
	}
	wantDB := filepath.Join(dir, DefaultDBPath)
	if cfg.DBPath != wantDB {
		t.Fatalf("db = %q, want %q", cfg.DBPath, wantDB)
	}
	if !cfg.ReflectOnSessionEnd {
		t.Fatal("expected reflect_on_session_end default true")
	}
	if cfg.ReflectTriggerMode != ReflectTriggerTurn {
		t.Fatalf("reflect trigger mode = %q, want %q", cfg.ReflectTriggerMode, ReflectTriggerTurn)
	}
}

func TestLoadPluginSettings(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := t.TempDir()

	settings := `{"evolution":{"tool_call_threshold": 7, "reflect_on_session_end": false}}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CLAUDE_PLUGIN_ROOT", pluginRoot)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ToolCallThreshold != 7 {
		t.Fatalf("threshold = %d, want 7", cfg.ToolCallThreshold)
	}
	if cfg.ReflectOnSessionEnd {
		t.Fatal("expected reflect_on_session_end false from plugin settings")
	}
}

func TestLoadEnvOverridesPlugin(t *testing.T) {
	dir := t.TempDir()
	pluginRoot := t.TempDir()
	settings := `{"evolution":{"tool_call_threshold": 7}}`
	if err := os.WriteFile(filepath.Join(pluginRoot, "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CLAUDE_PLUGIN_ROOT", pluginRoot)
	t.Setenv("EVOLUTION_THRESHOLD", "42")
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ToolCallThreshold != 42 {
		t.Fatalf("threshold = %d, want 42 from env", cfg.ToolCallThreshold)
	}
}

func TestEnsureDirs(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfg.SkillsDir); err != nil {
		t.Fatalf("skills dir missing: %v", err)
	}
}
