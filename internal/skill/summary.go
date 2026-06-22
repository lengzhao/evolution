package skill

import (
	"strings"

	"gopkg.in/yaml.v3"
)

const defaultDescriptionMax = 120

// Summary is a compact skill index entry for reflect prompts.
type Summary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ListSummaries returns evolution-managed skills with description snippets.
func (w *Writer) ListSummaries() ([]Summary, error) {
	names, err := w.List()
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0, len(names))
	for _, name := range names {
		content, err := w.ReadSkill(name)
		if err != nil {
			continue
		}
		out = append(out, Summary{
			Name:        name,
			Description: extractDescription(content, defaultDescriptionMax),
		})
	}
	return out, nil
}

func extractDescription(content string, maxLen int) string {
	if !frontmatterRe.MatchString(content) {
		return truncate(strings.TrimSpace(content), maxLen)
	}
	sub := frontmatterRe.FindStringSubmatch(content)
	if len(sub) < 2 {
		return ""
	}
	var meta struct {
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(sub[1]), &meta); err != nil {
		return ""
	}
	desc := strings.TrimSpace(meta.Description)
	if desc == "" {
		return ""
	}
	return truncate(desc, maxLen)
}

func truncate(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
