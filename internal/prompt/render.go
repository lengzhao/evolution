package prompt

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/lengzhao/evolution/internal/store"
)

// Renderer loads and renders prompt templates.
type Renderer struct {
	PluginRoot string
}

// Render executes a template with data.
func (r *Renderer) Render(name string, data any) (string, error) {
	path := r.templatePath(name)
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("template %s: %w", name, err)
	}
	tmpl, err := template.New(name).Parse(string(content))
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (r *Renderer) templatePath(name string) string {
	if strings.HasSuffix(name, ".md") {
		name = strings.TrimSuffix(name, ".md")
	}
	if r.PluginRoot != "" {
		return filepath.Join(r.PluginRoot, "prompts", name+".md")
	}
	return filepath.Join("evolution-plugin", "prompts", name+".md")
}

// ReflectData is template data for incremental reflect.
type ReflectData struct {
	Traces      []store.Trace
	TracesJSON  string
	SkillNames  []string
	Threshold   int
}

// NewReflectData builds template data from traces and skill names.
func NewReflectData(traces []store.Trace, skillNames []string, threshold int) (ReflectData, error) {
	b, err := json.MarshalIndent(traces, "", "  ")
	if err != nil {
		return ReflectData{}, err
	}
	return ReflectData{
		Traces:     traces,
		TracesJSON: string(b),
		SkillNames: skillNames,
		Threshold:  threshold,
	}, nil
}
