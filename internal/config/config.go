package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

const (
	DefaultThreshold    = 15
	DefaultMaxSkillSize = 15360
	DefaultSkillsDir    = ".claude/skills/agent_created"
	DefaultHistoryDir   = ".claude/evolution/history"
	DefaultDBPath       = ".claude/evolution/traces.db"
)

// Config holds evolution plugin settings.
type Config struct {
	ProjectDir          string
	PluginRoot          string
	ToolCallThreshold   int  `json:"tool_call_threshold"`
	SkillsDir           string `json:"skills_dir"`
	HistoryDir          string `json:"history_dir"`
	DBPath              string `json:"db_path"`
	MaxSkillSizeBytes   int  `json:"max_skill_size_bytes"`
	ReflectOnSessionEnd bool `json:"reflect_on_session_end"`
}

// Load reads config for the given project directory.
func Load(projectDir string) (*Config, error) {
	cfg := &Config{
		ProjectDir:          projectDir,
		ToolCallThreshold:   envInt("EVOLUTION_THRESHOLD", DefaultThreshold),
		SkillsDir:           envStr("EVOLUTION_SKILLS_DIR", DefaultSkillsDir),
		HistoryDir:          DefaultHistoryDir,
		DBPath:              envStr("EVOLUTION_DB_PATH", DefaultDBPath),
		MaxSkillSizeBytes:   DefaultMaxSkillSize,
		ReflectOnSessionEnd: true,
	}

	if root := os.Getenv("CLAUDE_PLUGIN_ROOT"); root != "" {
		cfg.PluginRoot = root
	}

	settingsPath := filepath.Join(projectDir, ".claude", "evolution", "config.json")
	if data, err := os.ReadFile(settingsPath); err == nil {
		_ = json.Unmarshal(data, cfg)
	}

	cfg.SkillsDir = abs(projectDir, cfg.SkillsDir)
	cfg.HistoryDir = abs(projectDir, cfg.HistoryDir)
	cfg.DBPath = abs(projectDir, cfg.DBPath)
	return cfg, nil
}

func abs(base, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return fallback
}

// EnsureDirs creates evolution directories if missing.
func (c *Config) EnsureDirs() error {
	for _, dir := range []string{
		filepath.Dir(c.DBPath),
		c.SkillsDir,
		c.HistoryDir,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}
