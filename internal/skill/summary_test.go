package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListSummaries(t *testing.T) {
	dir := t.TempDir()
	skillsDir := filepath.Join(dir, "skills")
	if err := os.MkdirAll(filepath.Join(skillsDir, "deploy"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: deploy\ndescription: Deploy the app to staging and production safely\nevolution_version: 1\n---\n# Deploy\n"
	if err := os.WriteFile(filepath.Join(skillsDir, "deploy", "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	w := &Writer{SkillsDir: skillsDir}
	summaries, err := w.ListSummaries()
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected 1 summary, got %d", len(summaries))
	}
	if summaries[0].Name != "deploy" {
		t.Fatalf("name = %q, want deploy", summaries[0].Name)
	}
	if summaries[0].Description == "" {
		t.Fatal("expected non-empty description")
	}
}

func TestExtractDescriptionTruncates(t *testing.T) {
	longDesc := strings.Repeat("x", 200)
	content := "---\ndescription: " + longDesc + "\nevolution_version: 1\n---\nbody"
	desc := extractDescription(content, 50)
	if len(desc) != 53 {
		t.Fatalf("desc len = %d, want 53", len(desc))
	}
	if !strings.HasSuffix(desc, "...") {
		t.Fatal("expected truncated suffix")
	}
}
