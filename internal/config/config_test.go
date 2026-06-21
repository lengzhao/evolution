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
