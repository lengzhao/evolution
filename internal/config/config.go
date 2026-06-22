package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	DefaultThreshold         = 15
	DefaultMaxSkillSize      = 15360
	DefaultMaxUserPromptSize = 4096
	DefaultSkillsDir         = ".claude/skills"
	DefaultHistoryDir        = ".claude/evolution/history"
	DefaultDBPath            = ".claude/evolution/traces.db"
	DefaultLogPath           = ".claude/evolution/evolution.log"

	ReflectTriggerTurn      = "turn"
	ReflectTriggerToolCount = "tool_count"
)

// Config holds evolution plugin settings.
type Config struct {
	ProjectDir          string `json:"-"`
	PluginRoot          string `json:"-"`
	LogPath             string `json:"log_path"`
	ToolCallThreshold    int    `json:"tool_call_threshold"`
	ReflectTriggerMode   string `json:"reflect_trigger_mode"`
	MinToolsPerTurn      int    `json:"min_tools_per_turn"`
	SkillsDir           string `json:"skills_dir"`
	HistoryDir          string `json:"history_dir"`
	DBPath              string `json:"db_path"`
	MaxSkillSizeBytes        int  `json:"max_skill_size_bytes"`
	MaxUserPromptBytes       int  `json:"max_user_prompt_bytes"`
	ReflectOnSessionEnd      bool `json:"reflect_on_session_end"`
	AllowOverwriteUserSkills bool `json:"allow_overwrite_user_skills"`
	CaptureUserPrompts       bool `json:"capture_user_prompts"`
}

// Load reads config for the given project directory.
// Merge order: hardcoded defaults → plugin settings.json → project config.json → env vars.
func Load(projectDir string) (*Config, error) {
	cfg := defaultConfig(projectDir)

	if root := os.Getenv("CLAUDE_PLUGIN_ROOT"); root != "" {
		cfg.PluginRoot = root
		mergePluginSettings(cfg, root)
	}

	projectPath := filepath.Join(projectDir, ".claude", "evolution", "config.json")
	if data, err := os.ReadFile(projectPath); err == nil {
		_ = json.Unmarshal(data, cfg)
	}

	cfg.applyEnvOverrides()
	cfg.resolvePaths(projectDir)
	return cfg, nil
}

func defaultConfig(projectDir string) *Config {
	return &Config{
		ProjectDir:          projectDir,
		ToolCallThreshold:  DefaultThreshold,
		ReflectTriggerMode: ReflectTriggerTurn,
		MinToolsPerTurn:    0,
		SkillsDir:           DefaultSkillsDir,
		HistoryDir:          DefaultHistoryDir,
		DBPath:              DefaultDBPath,
		LogPath:             DefaultLogPath,
		MaxSkillSizeBytes:   DefaultMaxSkillSize,
		MaxUserPromptBytes:  DefaultMaxUserPromptSize,
		ReflectOnSessionEnd: true,
		CaptureUserPrompts:  true,
	}
}

func mergePluginSettings(cfg *Config, pluginRoot string) {
	data, err := os.ReadFile(filepath.Join(pluginRoot, "settings.json"))
	if err != nil {
		return
	}
	var raw struct {
		Evolution json.RawMessage `json:"evolution"`
	}
	if err := json.Unmarshal(data, &raw); err != nil || len(raw.Evolution) == 0 {
		return
	}
	var partial Config
	if err := json.Unmarshal(raw.Evolution, &partial); err != nil {
		return
	}
	mergeConfig(cfg, &partial)

	var keys map[string]any
	if err := json.Unmarshal(raw.Evolution, &keys); err == nil {
		if _, ok := keys["reflect_on_session_end"]; ok {
			cfg.ReflectOnSessionEnd = partial.ReflectOnSessionEnd
		}
		if _, ok := keys["allow_overwrite_user_skills"]; ok {
			cfg.AllowOverwriteUserSkills = partial.AllowOverwriteUserSkills
		}
		if _, ok := keys["capture_user_prompts"]; ok {
			cfg.CaptureUserPrompts = partial.CaptureUserPrompts
		}
		if _, ok := keys["reflect_trigger_mode"]; ok {
			cfg.ReflectTriggerMode = partial.ReflectTriggerMode
		}
	}
}

// EffectiveMinToolsPerTurn returns the minimum tool traces required before reflecting a turn.
func (c *Config) EffectiveMinToolsPerTurn() int {
	if c.MinToolsPerTurn > 0 {
		return c.MinToolsPerTurn
	}
	return c.ToolCallThreshold
}

func mergeConfig(dst, src *Config) {
	if src.ToolCallThreshold > 0 {
		dst.ToolCallThreshold = src.ToolCallThreshold
	}
	if src.ReflectTriggerMode != "" {
		dst.ReflectTriggerMode = src.ReflectTriggerMode
	}
	if src.MinToolsPerTurn > 0 {
		dst.MinToolsPerTurn = src.MinToolsPerTurn
	}
	if src.SkillsDir != "" {
		dst.SkillsDir = src.SkillsDir
	}
	if src.HistoryDir != "" {
		dst.HistoryDir = src.HistoryDir
	}
	if src.DBPath != "" {
		dst.DBPath = src.DBPath
	}
	if src.LogPath != "" {
		dst.LogPath = src.LogPath
	}
	if src.MaxSkillSizeBytes > 0 {
		dst.MaxSkillSizeBytes = src.MaxSkillSizeBytes
	}
	if src.MaxUserPromptBytes > 0 {
		dst.MaxUserPromptBytes = src.MaxUserPromptBytes
	}
}

func (c *Config) applyEnvOverrides() {
	if v := os.Getenv("EVOLUTION_THRESHOLD"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.ToolCallThreshold = n
		}
	}
	if v := os.Getenv("EVOLUTION_SKILLS_DIR"); v != "" {
		c.SkillsDir = v
	}
	if v := os.Getenv("EVOLUTION_DB_PATH"); v != "" {
		c.DBPath = v
	}
	if v := os.Getenv("EVOLUTION_CAPTURE_PROMPTS"); v != "" {
		c.CaptureUserPrompts = v == "1" || strings.EqualFold(v, "true")
	}
	if v := os.Getenv("EVOLUTION_REFLECT_TRIGGER"); v != "" {
		c.ReflectTriggerMode = v
	}
}

func (c *Config) resolvePaths(projectDir string) {
	c.SkillsDir = abs(projectDir, c.SkillsDir)
	c.HistoryDir = abs(projectDir, c.HistoryDir)
	c.DBPath = abs(projectDir, c.DBPath)
	c.LogPath = abs(projectDir, c.LogPath)
}

// EvolutionDir returns the project evolution data directory.
func (c *Config) EvolutionDir() string {
	return filepath.Dir(c.DBPath)
}

func abs(base, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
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
