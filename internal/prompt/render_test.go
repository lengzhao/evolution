package prompt

import (
	"strings"
	"testing"

	"github.com/lengzhao/evolution/internal/skill"
	"github.com/lengzhao/evolution/internal/store"
)

func TestBuildTaskGroups(t *testing.T) {
	traces := []store.Trace{
		{ID: 1, TurnIndex: 0, UserPrompt: "task A", ToolName: "Read"},
		{ID: 2, TurnIndex: 0, UserPrompt: "task A", ToolName: "Bash"},
		{ID: 3, TurnIndex: 1, UserPrompt: "task B", ToolName: "Write"},
	}

	groups := BuildTaskGroups(traces)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(groups))
	}
	if groups[0].UserPrompt != "task A" || len(groups[0].Traces) != 2 {
		t.Fatalf("unexpected first group: %+v", groups[0])
	}
	if groups[1].UserPrompt != "task B" || len(groups[1].Traces) != 1 {
		t.Fatalf("unexpected second group: %+v", groups[1])
	}
}

func TestNewReflectDataHasUserTaskContext(t *testing.T) {
	withPrompt, err := NewReflectData([]store.Trace{
		{TurnIndex: 0, UserPrompt: "do something", ToolName: "Read"},
	}, nil, 15, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !withPrompt.HasUserTaskContext {
		t.Fatal("expected HasUserTaskContext true")
	}
	if withPrompt.TracesJSON != "" {
		t.Fatal("expected empty TracesJSON when includeRawTraces false")
	}

	without, err := NewReflectData([]store.Trace{
		{ToolName: "Read"},
	}, nil, 15, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if without.HasUserTaskContext {
		t.Fatal("expected HasUserTaskContext false")
	}

	orphanTurn, err := NewReflectData([]store.Trace{
		{TurnIndex: 0, UserPrompt: "", ToolName: "Read"},
	}, nil, 15, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if orphanTurn.HasUserTaskContext {
		t.Fatal("expected HasUserTaskContext false for orphan turn_index=0 without prompt")
	}

	raw, err := NewReflectData([]store.Trace{
		{TurnIndex: 0, UserPrompt: "x", ToolName: "Read"},
	}, nil, 15, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if raw.TracesJSON == "" {
		t.Fatal("expected TracesJSON when includeRawTraces true")
	}

	skills := []skill.Summary{{Name: "deploy", Description: "Deploy safely"}}
	withSkills, err := NewReflectData([]store.Trace{
		{TurnIndex: 0, UserPrompt: "x", ToolName: "Read"},
	}, skills, 15, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if withSkills.SkillsJSON == "" || !strings.Contains(withSkills.SkillsJSON, "deploy") {
		t.Fatalf("unexpected SkillsJSON: %q", withSkills.SkillsJSON)
	}
}
