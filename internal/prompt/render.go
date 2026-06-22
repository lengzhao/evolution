package prompt

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/lengzhao/evolution/internal/skill"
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

// TaskGroup groups tool traces under one user prompt turn.
type TaskGroup struct {
	TurnIndex  int           `json:"turn_index"`
	UserPrompt string        `json:"user_prompt"`
	Traces     []traceForJSON `json:"traces"`
}

type traceForJSON struct {
	ToolName      string `json:"tool_name"`
	InputSummary  string `json:"input_summary"`
	OutputSummary string `json:"output_summary"`
	Success       bool   `json:"success"`
}

// ReflectData is template data for reflect prompts.
type ReflectData struct {
	Traces             []store.Trace
	TracesJSON         string
	TasksJSON          string
	HasUserTaskContext bool
	IncludeRawTraces   bool
	SessionSummary     string
	SkillsJSON         string
	SkillNames         []string
	Threshold          int
}

// NewReflectData builds template data from traces and skill summaries.
// includeRawTraces adds the verbose TracesJSON block (dry-run / debug only).
func NewReflectData(traces []store.Trace, skills []skill.Summary, threshold int, sessionSummary string, includeRawTraces bool) (ReflectData, error) {
	tasks := BuildTaskGroups(traces)
	tasksJSON, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return ReflectData{}, err
	}

	skillsJSON, err := json.MarshalIndent(skills, "", "  ")
	if err != nil {
		return ReflectData{}, err
	}

	names := make([]string, 0, len(skills))
	for _, sk := range skills {
		names = append(names, sk.Name)
	}

	data := ReflectData{
		Traces:             traces,
		TasksJSON:          string(tasksJSON),
		HasUserTaskContext: hasUserTaskContext(traces),
		IncludeRawTraces:   includeRawTraces,
		SessionSummary:     sessionSummary,
		SkillsJSON:         string(skillsJSON),
		SkillNames:         names,
		Threshold:          threshold,
	}

	if includeRawTraces {
		tracesJSON, err := json.MarshalIndent(traces, "", "  ")
		if err != nil {
			return ReflectData{}, err
		}
		data.TracesJSON = string(tracesJSON)
	}
	return data, nil
}

func hasUserTaskContext(traces []store.Trace) bool {
	for _, tr := range traces {
		if tr.TurnIndex >= 0 && tr.UserPrompt != "" {
			return true
		}
	}
	return false
}

// BuildTaskGroups groups traces by turn_index in chronological order.
func BuildTaskGroups(traces []store.Trace) []TaskGroup {
	if len(traces) == 0 {
		return nil
	}

	ordered := make([]store.Trace, len(traces))
	copy(ordered, traces)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].ID < ordered[j].ID
	})

	type key struct {
		turnIndex  int
		userPrompt string
	}
	groups := make([]TaskGroup, 0)
	index := make(map[key]int)

	for _, tr := range ordered {
		k := key{turnIndex: tr.TurnIndex, userPrompt: tr.UserPrompt}
		idx, ok := index[k]
		if !ok {
			groups = append(groups, TaskGroup{
				TurnIndex:  tr.TurnIndex,
				UserPrompt: tr.UserPrompt,
				Traces:     nil,
			})
			idx = len(groups) - 1
			index[k] = idx
		}
		groups[idx].Traces = append(groups[idx].Traces, traceForJSON{
			ToolName:      tr.ToolName,
			InputSummary:  tr.InputSummary,
			OutputSummary: tr.OutputSummary,
			Success:       tr.Success,
		})
	}
	return groups
}
