package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyCreatesSnapshot(t *testing.T) {
	dir := t.TempDir()
	w := &Writer{
		SkillsDir:  dir + "/skills",
		HistoryDir: dir + "/history",
		MaxBytes:   15360,
	}
	content := "---\ndescription: test\n---\nDo the thing.\n"

	if err := w.Apply("my-skill", content, false); err != nil {
		t.Fatal(err)
	}
	updated := "---\ndescription: test v2\n---\nDo the thing better.\n"
	if err := w.Apply("my-skill", updated, false); err != nil {
		t.Fatal(err)
	}

	read, err := w.ReadSkill("my-skill")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read, "v2") {
		t.Fatalf("expected updated content, got %q", read)
	}

	if err := w.Rollback("my-skill"); err != nil {
		t.Fatal(err)
	}
	read, err = w.ReadSkill("my-skill")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read, "Do the thing.\n") || strings.Contains(read, "v2") {
		t.Fatalf("rollback failed, got %q", read)
	}
}

func TestApplyRejectsUserSkill(t *testing.T) {
	dir := t.TempDir()
	w := &Writer{
		SkillsDir:  dir + "/skills",
		HistoryDir: dir + "/history",
		MaxBytes:   15360,
	}
	userSkill := "---\ndescription: user skill\n---\nUser content.\n"
	skillPath := dir + "/skills/my-skill/SKILL.md"
	if err := os.MkdirAll(dir+"/skills/my-skill", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skillPath, []byte(userSkill), 0o644); err != nil {
		t.Fatal(err)
	}

	patch := "---\ndescription: patched\n---\nEvolved content.\n"
	if err := w.Apply("my-skill", patch, false); err == nil {
		t.Fatal("expected error overwriting user skill")
	}
}

func TestApplyForceOverwritesUserSkill(t *testing.T) {
	dir := t.TempDir()
	w := &Writer{
		SkillsDir:  dir + "/skills",
		HistoryDir: dir + "/history",
		MaxBytes:   15360,
	}
	userSkill := "---\ndescription: user skill\n---\nUser content.\n"
	skillPath := dir + "/skills/my-skill/SKILL.md"
	if err := os.MkdirAll(dir+"/skills/my-skill", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skillPath, []byte(userSkill), 0o644); err != nil {
		t.Fatal(err)
	}

	patch := "---\ndescription: patched\nevolution_version: 1\n---\nEvolved content.\n"
	if err := w.Apply("my-skill", patch, true); err != nil {
		t.Fatal(err)
	}
	read, err := w.ReadSkill("my-skill")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read, "Evolved content") {
		t.Fatalf("expected forced overwrite, got %q", read)
	}
}

func TestListOnlyEvolvedSkills(t *testing.T) {
	dir := t.TempDir()
	skillsDir := dir + "/skills"
	w := &Writer{SkillsDir: skillsDir, HistoryDir: dir + "/history", MaxBytes: 15360}

	for _, spec := range []struct {
		name, content string
	}{
		{"user-skill", "---\ndescription: user\n---\nUser.\n"},
		{"evolved-skill", "---\ndescription: evolved\nevolution_version: 1\n---\nEvolved.\n"},
	} {
		p := filepath.Join(skillsDir, spec.name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "SKILL.md"), []byte(spec.content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	names, err := w.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "evolved-skill" {
		t.Fatalf("List() = %v, want [evolved-skill]", names)
	}
}

func TestValidateRejectsOversized(t *testing.T) {
	w := &Writer{MaxBytes: 10}
	err := w.Apply("x", "---\nd: x\n---\n"+strings.Repeat("a", 20), false)
	if err == nil {
		t.Fatal("expected size error")
	}
}
