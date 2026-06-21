package skill

import (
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

	if err := w.Apply("my-skill", content); err != nil {
		t.Fatal(err)
	}
	updated := "---\ndescription: test v2\n---\nDo the thing better.\n"
	if err := w.Apply("my-skill", updated); err != nil {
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

func TestValidateRejectsOversized(t *testing.T) {
	w := &Writer{MaxBytes: 10}
	err := w.Apply("x", "---\nd: x\n---\n"+strings.Repeat("a", 20))
	if err == nil {
		t.Fatal("expected size error")
	}
}
