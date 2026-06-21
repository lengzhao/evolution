package skill

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var frontmatterRe = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n`)

// Writer manages evolved skill files under .claude/skills/ with snapshots.
type Writer struct {
	SkillsDir                string
	HistoryDir               string
	MaxBytes                 int
	AllowOverwriteUserSkills bool
}

// Apply writes skill content to skills/<name>/SKILL.md after snapshot.
// force allows overwriting a user-authored skill for this call (CLI --force).
func (w *Writer) Apply(name, content string, force bool) error {
	if err := w.validate(name, content); err != nil {
		return err
	}
	skillPath := filepath.Join(w.SkillsDir, name, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skillPath), 0o755); err != nil {
		return err
	}
	if data, err := os.ReadFile(skillPath); err == nil {
		if !isEvolvedSkill(string(data)) && !force && !w.AllowOverwriteUserSkills {
			return fmt.Errorf("refusing to overwrite user-authored skill %s (use --force or set allow_overwrite_user_skills in config)", name)
		}
		if err := w.snapshot(name, string(data)); err != nil {
			return err
		}
	}
	content = ensureFrontmatter(name, content)
	return os.WriteFile(skillPath, []byte(content), 0o644)
}

func (w *Writer) validate(name, content string) error {
	if strings.Contains(name, "..") || strings.Contains(name, "/") {
		return fmt.Errorf("invalid skill name: %s", name)
	}
	if len(content) > w.MaxBytes {
		return fmt.Errorf("skill exceeds max size %d bytes", w.MaxBytes)
	}
	if !frontmatterRe.MatchString(content) {
		return fmt.Errorf("skill missing YAML frontmatter")
	}
	return nil
}

func (w *Writer) snapshot(name, content string) error {
	dir := filepath.Join(w.HistoryDir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ts := time.Now().UTC().Format("20060102T150405Z")
	path := filepath.Join(dir, ts+".md")
	return os.WriteFile(path, []byte(content), 0o644)
}

// Snapshot saves current skill content to history without modifying the skill.
func (w *Writer) Snapshot(name string) error {
	content, err := w.ReadSkill(name)
	if err != nil {
		return err
	}
	return w.snapshot(name, content)
}

// Rollback restores the latest history snapshot for a skill.
func (w *Writer) Rollback(name string) error {
	dir := filepath.Join(w.HistoryDir, name)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("no history for skill %s: %w", name, err)
	}
	if len(entries) == 0 {
		return fmt.Errorf("no snapshots for skill %s", name)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	latest := names[0]
	data, err := os.ReadFile(filepath.Join(dir, latest))
	if err != nil {
		return err
	}
	skillPath := filepath.Join(w.SkillsDir, name, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skillPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(skillPath, data, 0o644)
}

// List returns evolution-managed skill names (frontmatter contains evolution_version).
func (w *Writer) List() ([]string, error) {
	entries, err := os.ReadDir(w.SkillsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		content, err := w.ReadSkill(e.Name())
		if err != nil || !isEvolvedSkill(content) {
			continue
		}
		names = append(names, e.Name())
	}
	return names, nil
}

func isEvolvedSkill(content string) bool {
	return strings.Contains(content, "evolution_version:")
}

func ensureFrontmatter(name, content string) string {
	if frontmatterRe.MatchString(content) {
		if !isEvolvedSkill(content) {
			// Patch existing frontmatter to mark as evolution-managed.
			sub := frontmatterRe.FindStringSubmatch(content)
			if len(sub) >= 2 {
				body := content[len(sub[0]):]
				patched := sub[1] + "evolution_version: 1\n"
				return fmt.Sprintf("---\n%s---\n%s", patched, body)
			}
		}
		return content
	}
	meta := map[string]any{
		"name":              name,
		"description":       fmt.Sprintf("Auto-evolved skill: %s", name),
		"evolution_version": 1,
		"created_at":        time.Now().UTC().Format(time.RFC3339),
	}
	b, _ := yaml.Marshal(meta)
	return fmt.Sprintf("---\n%s---\n%s", string(b), content)
}

// ReadSkill reads current skill content if exists.
func (w *Writer) ReadSkill(name string) (string, error) {
	data, err := os.ReadFile(filepath.Join(w.SkillsDir, name, "SKILL.md"))
	if err != nil {
		return "", err
	}
	return string(data), nil
}
